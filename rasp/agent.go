package rasp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

// Detection is one rule hit.
type Detection struct {
	Rule     string
	Category Category
	Severity string
	Score    uint8
	// Location and Param name the input ("query", "q"); for sink detections, the tainted input that reached
	// the sink (empty when none did, e.g. a path escaping its base directory).
	Location Location
	Param    string
	// Sample is a redacted snippet of the payload.
	Sample string
	// Sink is "sql", "exec", "file" or "http" for sink detections, empty for request inspection.
	Sink      string
	Mode      Mode
	Blocked   bool
	Method    string
	Route     string
	ClientIP  string
	UserAgent string
	// EventID is the id of the reported event, also returned to blocked clients as request_id.
	EventID string
}

// ErrBlocked is matched (errors.Is) by the errors sink helpers return when they block a call.
var ErrBlocked = errors.New("rasp: blocked by application security policy")

// BlockedError is returned by sink helpers in block mode.
type BlockedError struct {
	Detection Detection
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("rasp: %s blocked by rule %s (request_id %s)", e.Detection.Sink, e.Detection.Rule, e.Detection.EventID)
}

func (e *BlockedError) Is(target error) bool { return target == ErrBlocked }

// IsBlocked reports whether err comes from a blocked sink call and returns its detection.
func IsBlocked(err error) (*Detection, bool) {
	var b *BlockedError
	if errors.As(err, &b) {
		return &b.Detection, true
	}
	return nil, false
}

// Agent holds the effective configuration and reports detections.
type Agent struct {
	st      atomic.Pointer[state]
	mu      sync.Mutex // guards local and remote
	local   Config
	remote  *remoteDoc
	limiter limiter
	hub     *mytracelight.Hub
	onDet   func(context.Context, Detection)
	stop    chan struct{}
	stopped sync.Once
	wg      sync.WaitGroup
}

// New creates an Agent. When cfg.Remote is set it starts polling the server; call Close to stop.
func New(cfg Config) *Agent {
	cfg.hashDecoys()
	a := &Agent{local: cfg, hub: cfg.Hub, onDet: cfg.OnDetection, stop: make(chan struct{})}
	a.limiter.init(cfg)
	a.st.Store(compile(&cfg))
	if cfg.Remote != nil {
		a.startRemote(*cfg.Remote)
	}
	return a
}

// Close stops remote config polling.
func (a *Agent) Close() {
	a.stopped.Do(func() { close(a.stop) })
	a.wg.Wait()
}

// Update replaces the local configuration (remote overrides still apply).
func (a *Agent) Update(cfg Config) {
	cfg.hashDecoys()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.local = cfg
	a.hub, a.onDet = cfg.Hub, cfg.OnDetection
	a.limiter.init(cfg)
	a.applyLocked()
}

func (a *Agent) applyLocked() {
	eff := a.local
	if a.remote != nil {
		eff = a.remote.merge(a.local)
	}
	a.st.Store(compile(&eff))
}

// BlockStatus is the HTTP status of blocked requests.
func (a *Agent) BlockStatus() int { return a.st.Load().blockStatus }

// MaxBodyBytes is the body inspection limit (negative: bodies are not inspected).
func (a *Agent) MaxBodyBytes() int { return a.st.Load().maxBody }

// ClientIPHeader is the configured client address header, if any.
func (a *Agent) ClientIPHeader() string { return a.st.Load().clientIPHeader }

var defaultAgent atomic.Pointer[Agent]

// Init creates the default Agent used by the package-level helpers and middlewares without an explicit
// Agent. A previous default Agent is closed.
func Init(cfg Config) *Agent {
	a := New(cfg)
	if old := defaultAgent.Swap(a); old != nil {
		old.Close()
	}
	return a
}

// Default returns the default Agent, creating one with the zero Config (monitor everything) if needed.
func Default() *Agent {
	if a := defaultAgent.Load(); a != nil {
		return a
	}
	defaultAgent.CompareAndSwap(nil, New(Config{}))
	return defaultAgent.Load()
}

func agentFor(ctx context.Context) (*Agent, *Request) {
	a, r := requestFrom(ctx)
	if a == nil {
		a = Default()
	}
	return a, r
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (a *Agent) newDetection(r *Request, rule int, loc Location, param, smp, sink string) Detection {
	rd := &rules[rule]
	d := Detection{Rule: rd.ID, Category: rd.Category, Severity: rd.Severity, Score: rd.Score, Location: loc, Param: param, Sample: smp, Sink: sink}
	if r != nil {
		d.Method, d.Route, d.UserAgent = clone(r.method), clone(r.route), clone(r.ua)
		if r.ip.IsValid() {
			d.ClientIP = r.ip.Unmap().String()
		}
	}
	return d
}

func clone(s string) string {
	if s == "" {
		return ""
	}
	return string([]byte(s))
}

// ReportedTag is set to "1" on the transaction of a request in which RASP made a detection, so the server's
// WAF scanner, which inspects transactions, can skip requests RASP already reported.
const ReportedTag = "mytracelight.rasp.reported"

// handle applies the mode, then reports the detection. decoyKey is set for decoy hits: it replaces the
// deduplication key, and the report does not count against the rate limit.
func (a *Agent) handle(ctx context.Context, d *Detection, decoyKey string) {
	st := a.st.Load()
	idx := ruleIndex(d.Rule)
	d.Mode = st.mode(idx)
	d.Blocked = d.Mode == ModeBlock
	d.EventID = newID()
	// Marked even when the event itself is rate limited: an earlier event already covers the attack.
	if ctx != nil {
		if tx := mytracelight.TransactionFromContext(ctx); tx != nil {
			tx.SetTag(ReportedTag, "1")
		}
	}
	if a.onDet != nil {
		a.onDet(ctx, *d)
	}
	key := decoyKey
	if key == "" {
		key = d.Rule + "|" + d.Route + "|" + d.Param
	}
	if ok, suppressed := a.limiter.allow(key, time.Now(), decoyKey != ""); ok {
		a.send(ctx, d, suppressed)
	}
}

func ruleIndex(id string) int {
	for i := range rules {
		if rules[i].ID == id {
			return i
		}
	}
	return 0
}

// taint names a request input that reached a sink.
type taint struct {
	loc   Location
	param string
}

// sinkCheck handles a sink detection unless the rule is off or every taint is allowlisted (no taints: the value did
// not come from the request). It reports whether it handled one, and returns the BlockedError to return to the
// caller in block mode. Callers must go on with the other inputs when nothing was handled.
func (a *Agent) sinkCheck(ctx context.Context, r *Request, rule int, taints []taint, smp, sink string) (bool, error) {
	st := a.st.Load()
	if st.mode(rule) == ModeOff {
		return false, nil
	}
	var method, route string
	var ip netip.Addr
	if r != nil {
		method, route, ip = r.method, r.route, r.ip
	}
	if len(taints) == 0 {
		taints = []taint{{}}
	}
	for _, t := range taints {
		if st.allowed(rule, t.loc, t.param, method, route, ip, true) {
			continue
		}
		d := a.newDetection(r, rule, t.loc, clone(t.param), smp, sink)
		a.handle(ctx, &d, "")
		if d.Blocked {
			return true, &BlockedError{Detection: d}
		}
		return true, nil
	}
	return false, nil
}

func (a *Agent) send(ctx context.Context, d *Detection, suppressed int) {
	hub := a.hub
	if hub == nil {
		hub = mytracelight.GetHubFromContext(ctx)
	}
	if hub == nil {
		hub = mytracelight.CurrentHub()
	}
	if hub == nil || hub.Client() == nil {
		return
	}
	action := "detected"
	if d.Blocked {
		action = "blocked"
	}
	ev := mytracelight.NewEvent()
	ev.EventID = mytracelight.EventID(d.EventID)
	ev.Level = mytracelight.LevelWarning
	ev.Logger = "mytracelight.rasp"
	where := d.Sink
	if where == "" {
		where = string(d.Location)
	}
	ev.Message = fmt.Sprintf("RASP %s %s in %s", action, d.Rule, where)
	if d.Route != "" {
		ev.Transaction = d.Method + " " + d.Route
		ev.Request = &mytracelight.Request{Method: d.Method, URL: d.Route}
	}
	ev.Fingerprint = []string{"mytracelight-rasp", d.Rule, d.Route}
	ev.Tags = map[string]string{
		"mytracelight.rasp": "1",
		"rasp.rule":         d.Rule,
		"rasp.category":     string(d.Category),
		"rasp.blocked":      strconv.FormatBool(d.Blocked),
	}
	if d.Sink != "" {
		ev.Tags["rasp.sink"] = d.Sink
	}
	ev.User.IPAddress = d.ClientIP
	rc := mytracelight.Context{
		"rule":       d.Rule,
		"category":   string(d.Category),
		"severity":   d.Severity,
		"score":      d.Score,
		"blocked":    d.Blocked,
		"mode":       d.Mode.String(),
		"location":   string(d.Location),
		"param":      d.Param,
		"sample":     d.Sample,
		"sink":       d.Sink,
		"route":      d.Route,
		"method":     d.Method,
		"client_ip":  d.ClientIP,
		"user_agent": d.UserAgent,
		"suppressed": suppressed,
	}
	ev.Contexts["rasp"] = rc
	if span := mytracelight.SpanFromContext(ctx); span != nil {
		ev.Contexts["trace"] = mytracelight.Context{"trace_id": span.TraceID.String(), "span_id": span.SpanID.String()}
		rc["trace_id"], rc["span_id"] = span.TraceID.String(), span.SpanID.String()
	}
	hub.CaptureEvent(ev)
}

// limiter bounds the events sent: one per key in the dedupe window, and a token bucket overall.
type limiter struct {
	mu     sync.Mutex
	rate   float64 // tokens per second
	burst  float64
	tokens float64
	last   time.Time
	window time.Duration
	seen   map[string]*dedupe
}

type dedupe struct {
	until      time.Time
	suppressed int
}

func (l *limiter) init(cfg Config) {
	l.mu.Lock()
	defer l.mu.Unlock()
	perMin := cfg.ReportsPerMinute
	if perMin == 0 {
		perMin = 60
	}
	l.burst = float64(cfg.ReportBurst)
	if l.burst == 0 {
		l.burst = 20
	}
	l.rate = float64(perMin) / 60
	l.tokens = l.burst
	l.window = cfg.DedupeWindow
	if l.window == 0 {
		l.window = 30 * time.Second
	}
	l.seen = make(map[string]*dedupe)
}

// allow reports whether an event may be sent and how many were suppressed before it. With unlimited, only the
// dedupe window applies.
func (l *limiter) allow(key string, now time.Time, unlimited bool) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rate < 0 {
		return true, 0
	}
	if !l.last.IsZero() {
		l.tokens = min(l.burst, l.tokens+now.Sub(l.last).Seconds()*l.rate)
	}
	l.last = now
	e := l.seen[key]
	if e == nil {
		if len(l.seen) >= 4096 {
			for k, v := range l.seen {
				if now.After(v.until) {
					delete(l.seen, k)
				}
			}
			if len(l.seen) >= 16384 {
				clear(l.seen)
			}
		}
		e = &dedupe{}
		l.seen[key] = e
	}
	if now.Before(e.until) || (!unlimited && l.tokens < 1) {
		e.suppressed++
		return false, 0
	}
	if !unlimited {
		l.tokens--
	}
	s := e.suppressed
	e.until, e.suppressed = now.Add(l.window), 0
	return true, s
}
