package rasp

import (
	"bytes"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/netip"
	"slices"
	"strings"
	"sync"
)

// input is a request value kept for sink checks: offsets into Request.arena.
type input struct {
	loc                Location
	nameOff, nameEnd   uint32
	valueOff, valueEnd uint32
}

type hit struct {
	rule   int
	loc    Location
	param  string
	sample string
	// decoyKey is set for decoy hits, see Agent.handle.
	decoyKey string
}

// Request carries one HTTP request through inspection and holds its inputs (taint) for the sink checks.
// Integrations obtain it from Agent.Begin, feed it the request parts, call Evaluate, attach it to the
// handler's context with Context and Release it when the handler has returned. Requests are pooled; Context
// copies the inputs, so sinks called with that context after Release (e.g. from a goroutine the handler
// started) still check them.
type Request struct {
	agent  *Agent
	st     *state
	method string
	route  string
	ip     netip.Addr
	ua     string

	arena  []byte
	inputs []input
	hits   []hit
	seen   [numRules]bool
	norm   normBuf

	blocked     *Detection
	decoyChecks int
}

var requestPool = sync.Pool{New: func() any { return new(Request) }}

type ctxKey struct{}

// reqCtx is the context handed to the application. It is not pooled (goroutines may hold it after the
// request) and owns a read-only copy of the request's inputs.
type reqCtx struct {
	context.Context
	snap Request
}

func (c *reqCtx) Value(k any) any {
	if _, ok := k.(ctxKey); ok {
		return c
	}
	return c.Context.Value(k)
}

// requestFrom returns the agent and the request inputs attached to ctx.
func requestFrom(ctx context.Context) (*Agent, *Request) {
	if ctx == nil {
		return nil, nil
	}
	c, _ := ctx.Value(ctxKey{}).(*reqCtx)
	if c == nil {
		return nil, nil
	}
	return c.snap.agent, &c.snap
}

// Begin starts the inspection of a request. It returns nil when every category is off or an allowlist entry
// exempts the request. method and path must stay valid until Release.
func (a *Agent) Begin(method, path string, ip netip.Addr) *Request {
	st := a.st.Load()
	if st.allOff || st.skipRequest(method, path, ip) {
		return nil
	}
	r := requestPool.Get().(*Request)
	r.agent, r.st, r.method, r.route, r.ip = a, st, method, path, ip
	r.checkDecoyPath()
	return r
}

// Release returns the request to the pool.
func (r *Request) Release() {
	if r == nil {
		return
	}
	if cap(r.arena) > 1<<20 {
		r.arena = nil
	}
	r.arena = r.arena[:0]
	r.inputs = r.inputs[:0]
	r.hits = r.hits[:0]
	r.seen = [numRules]bool{}
	r.blocked = nil
	r.decoyChecks = 0
	r.agent, r.st, r.method, r.route, r.ua = nil, nil, "", "", ""
	requestPool.Put(r)
}

// Context returns parent with a copy of the request's inputs (inspected so far) attached, for the sink
// checks. The copy stays valid after Release.
func (r *Request) Context(parent context.Context) context.Context {
	if r == nil {
		return parent
	}
	c := &reqCtx{Context: parent}
	s := &c.snap
	s.agent, s.st, s.ip = r.agent, r.st, r.ip
	// method and route may point into the server's reusable buffers (fasthttp): copy them with the arena.
	n := len(r.arena)
	buf := make([]byte, 0, n+len(r.method)+len(r.route))
	buf = append(buf, r.arena...)
	buf = append(buf, r.method...)
	buf = append(buf, r.route...)
	s.arena = buf
	s.method = b2s(buf[n : n+len(r.method)])
	s.route = b2s(buf[n+len(r.method):])
	s.inputs = slices.Clone(r.inputs)
	if r.ua != "" {
		for i := range s.inputs {
			if s.inputs[i].loc == LocationHeader && s.inputName(i) == "user-agent" {
				s.ua = s.inputValue(i)
				break
			}
		}
	}
	return c
}

// Blocked returns the detection that blocked the request, if any.
func (r *Request) Blocked() *Detection {
	if r == nil {
		return nil
	}
	return r.blocked
}

func (r *Request) str(off, end uint32) string { return b2s(r.arena[off:end]) }

func (r *Request) inputValue(i int) string { return r.str(r.inputs[i].valueOff, r.inputs[i].valueEnd) }
func (r *Request) inputName(i int) string  { return r.str(r.inputs[i].nameOff, r.inputs[i].nameEnd) }

// keep appends name and value to the arena and records them as an input. The value is decoded when decode is
// set (plus: '+' is a space).
func (r *Request) keep(loc Location, name, value string, decode, plus bool) int {
	no := uint32(len(r.arena))
	r.arena = append(r.arena, name...)
	ne := uint32(len(r.arena))
	if decode && needsDecode(value, plus) {
		r.arena = appendDecoded(r.arena, value, plus)
	} else {
		r.arena = append(r.arena, value...)
	}
	r.inputs = append(r.inputs, input{loc: loc, nameOff: no, nameEnd: ne, valueOff: ne, valueEnd: uint32(len(r.arena))})
	return len(r.inputs) - 1
}

// fieldKind selects the rules applied to a value.
type fieldKind uint8

const (
	kindInput fieldKind = iota
	kindHeader
	kindUserAgent
)

func (r *Request) applies(rule *ruleDef, kind fieldKind) bool {
	switch rule.scope {
	case scopeInput:
		return kind == kindInput
	case scopeAnyHeader:
		return true
	case scopeUserAgent:
		return kind == kindUserAgent
	}
	return false
}

// scan runs the rules on one input value (already URL-decoded once by the caller when it applies).
func (r *Request) scan(loc Location, name, value string, kind fieldKind) {
	if value == "" || len(r.hits) >= 8 {
		return
	}
	st := r.st
	forms := [2]string{r.norm.run(value), r.norm.withComments()}
	for i := range rules {
		rule := &rules[i]
		if rule.scope == scopeSink || r.seen[i] || !r.applies(rule, kind) || st.mode(i) == ModeOff {
			continue
		}
		text, s, e := r.match(i, forms[0])
		if s < 0 && forms[1] != "" {
			text, s, e = r.match(i, forms[1])
		}
		if s < 0 {
			continue
		}
		if st.allowed(i, loc, name, r.method, r.route, r.ip, false) {
			continue
		}
		r.seen[i] = true
		r.hits = append(r.hits, hit{rule: i, loc: loc, param: strings.Clone(name), sample: sample(text, s, e)})
	}
}

// match runs a rule on normalized text and returns the match and the text it refers to.
func (r *Request) match(rule int, t string) (text string, s, e int) {
	if rule != rJNDI {
		s, e = rules[rule].det(t)
		return t, s, e
	}
	if !strings.Contains(t, "${") {
		return t, -1, -1
	}
	text, r.norm.c, r.norm.d = resolveLookups(t, r.norm.c, r.norm.d)
	s = strings.Index(text, "${jndi:")
	return text, s, s + 7
}

// field inspects a decoded value and keeps it as taint when it can matter to a sink.
func (r *Request) field(loc Location, name, value string, kind fieldKind) {
	if value == "" || isPlain(value) {
		return
	}
	r.scan(loc, name, value, kind)
}

// value keeps and inspects a decoded value.
func (r *Request) value(loc Location, name, value string) {
	isDecoy := r.isDecoyValue(loc, name, value)
	if isPlain(value) {
		return
	}
	idx := r.keep(loc, name, value, false, false)
	if !isDecoy {
		r.field(loc, r.inputName(idx), r.inputValue(idx), kindInput)
	}
}

// InspectPath inspects the raw (still percent-encoded) request path and keeps its segments as taint.
func (r *Request) InspectPath(raw string) {
	if r == nil || isPlainPath(raw) {
		return
	}
	rest := strings.TrimPrefix(raw, "/")
	for rest != "" {
		var seg string
		seg, rest, _ = strings.Cut(rest, "/")
		if seg != "" && !isPlain(seg) {
			r.keep(LocationPath, "path", seg, true, false)
		}
	}
	r.field(LocationPath, "path", raw, kindInput)
}

// InspectParam inspects a named route parameter (raw, still percent-encoded), e.g. "id" of "/users/:id".
// Call it before InspectPath so detections in the parameter carry its name.
func (r *Request) InspectParam(name, raw string) {
	if r == nil || raw == "" || isPlain(raw) {
		return
	}
	idx := r.keep(LocationPath, name, raw, true, false)
	r.field(LocationPath, r.inputName(idx), r.inputValue(idx), kindInput)
}

func isPlainPath(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '/') {
			return false
		}
	}
	return true
}

// InspectQuery inspects a raw query string (without '?').
func (r *Request) InspectQuery(raw string) {
	if r == nil {
		return
	}
	r.inspectPairs(LocationQuery, raw)
}

func (r *Request) inspectPairs(loc Location, raw string) {
	for raw != "" {
		var pair string
		pair, raw, _ = strings.Cut(raw, "&")
		k, v, _ := strings.Cut(pair, "=")
		kPlain, vPlain := isPlain(k), isPlain(v)
		isDecoy := len(v) >= minDecoyValue && r.checksDecoyValues() &&
			r.isDecoyValue(loc, string(appendDecoded(nil, k, true)), string(appendDecoded(nil, v, true)))
		if kPlain && vPlain {
			continue
		}
		no := uint32(len(r.arena))
		r.arena = appendDecoded(r.arena, k, true)
		ne := uint32(len(r.arena))
		if !vPlain {
			r.arena = appendDecoded(r.arena, v, true)
			r.inputs = append(r.inputs, input{loc: loc, nameOff: no, nameEnd: ne, valueOff: ne, valueEnd: uint32(len(r.arena))})
			if !isDecoy {
				r.field(loc, r.str(no, ne), r.str(ne, uint32(len(r.arena))), kindInput)
			}
		}
		if !kPlain {
			// Payloads in parameter names (`?<script>=1`).
			name := r.str(no, ne)
			r.scan(loc, name, name, kindInput)
		}
	}
}

// InspectHeader inspects one header. Credentials are skipped; User-Agent is checked for scanners.
func (r *Request) InspectHeader(name, value string) {
	if r == nil || value == "" {
		return
	}
	for _, c := range credentialHeaders {
		if strings.EqualFold(name, c) {
			r.checkDecoyCredentials(name, value)
			return
		}
	}
	if strings.EqualFold(name, "user-agent") {
		idx := r.keep(LocationHeader, "user-agent", value, false, false)
		r.ua = r.inputValue(idx)
		r.scan(LocationHeader, "user-agent", value, kindUserAgent)
		return
	}
	for _, h := range r.st.inspectHeaders {
		if strings.EqualFold(name, h) {
			if !isPlain(value) {
				idx := r.keep(LocationHeader, h, value, false, false)
				r.scan(LocationHeader, h, r.inputValue(idx), kindInput)
			}
			return
		}
	}
	// Other headers: only the payloads that target the server itself (Log4Shell, Shellshock).
	if strings.Contains(value, "${") || strings.Contains(value, "()") {
		r.scan(LocationHeader, strings.ToLower(name), value, kindHeader)
	}
}

// InspectCookies inspects a raw Cookie header.
func (r *Request) InspectCookies(header string) {
	if r == nil {
		return
	}
	for header != "" {
		var c string
		c, header, _ = strings.Cut(header, ";")
		k, v, _ := strings.Cut(strings.TrimSpace(c), "=")
		r.value(LocationCookie, k, v)
	}
}

// InspectBody inspects a request body according to its content type, up to Config.MaxBodyBytes. Multipart
// form fields and file names are inspected (file contents are not); binary bodies are skipped.
func (r *Request) InspectBody(contentType string, body []byte) {
	if r == nil || len(body) == 0 || r.st.maxBody < 0 {
		return
	}
	if len(body) > r.st.maxBody {
		body = body[:r.st.maxBody]
	}
	ct := contentType
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	ct = strings.TrimSpace(ct)
	switch {
	case hasPrefixFold(ct, "application/json"), hasSuffixFold(ct, "+json"), ct == "" && looksJSON(body):
		r.inspectJSON(body)
	case hasPrefixFold(ct, "application/x-www-form-urlencoded"):
		r.inspectPairs(LocationForm, b2s(body))
	case hasPrefixFold(ct, "multipart/form-data"):
		r.inspectMultipart(contentType, body)
	case hasPrefixFold(ct, "text/"), hasSuffixFold(ct, "/xml"), hasSuffixFold(ct, "+xml"), hasPrefixFold(ct, "application/graphql"):
		s := b2s(body)
		if isPlain(s) {
			return
		}
		idx := r.keep(LocationBody, "body", s, false, false)
		r.field(LocationBody, "body", r.inputValue(idx), kindInput)
	}
}

// inspectMultipart inspects the field values and file names of a (possibly truncated) multipart body. A part
// cut by the size limit ends the inspection.
func (r *Request) inspectMultipart(contentType string, body []byte) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || params["boundary"] == "" {
		return
	}
	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		p, err := mr.NextRawPart()
		if err != nil {
			return
		}
		// Part.FileName applies filepath.Base, which would hide traversal in the name: read the raw parameter.
		_, dp, err := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
		if err != nil {
			continue
		}
		name := dp["name"]
		if fn, ok := dp["filename"]; ok {
			r.value(LocationForm, name+".filename", fn)
			continue
		}
		v, err := io.ReadAll(p)
		r.value(LocationForm, name, b2s(v))
		if err != nil {
			return
		}
	}
}

func hasSuffixFold(s, suffix string) bool {
	return len(s) >= len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

func looksJSON(b []byte) bool {
	for _, c := range b {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		case '{', '[':
			return true
		}
		return false
	}
	return false
}

// Evaluate reports the detections of the inspection and returns the one that blocks the request, if any.
// ctx should carry the request's hub and span (the MyTraceLight middleware's context).
func (r *Request) Evaluate(ctx context.Context) *Detection {
	if r == nil || len(r.hits) == 0 {
		return nil
	}
	for _, h := range r.hits {
		d := r.agent.newDetection(r, h.rule, h.loc, h.param, h.sample, "")
		r.agent.handle(ctx, &d, h.decoyKey)
		if d.Blocked && r.blocked == nil {
			r.blocked = &d
		}
	}
	return r.blocked
}

// RequestID is the id of the event of the blocking detection (also returned to the client).
func (r *Request) RequestID() string {
	if r == nil || r.blocked == nil {
		return ""
	}
	return r.blocked.EventID
}
