package mytracelightfiber

import (
	"bytes"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/utils"
	"github.com/valyala/fasthttp"

	"github.com/Endless-Creative-Corp/mytracelight-go/rasp"
)

// RASP returns the runtime application self-protection middleware (see package rasp) for agent, or for
// rasp.Default() when agent is nil. Register it after New so detections carry the request's hub and trace:
//
//	app.Use(mytracelightfiber.New(mytracelightfiber.Options{}))
//	app.Use(mytracelightfiber.RASP(nil))
//
// Route parameters ("/users/:id") are inspected one by one under their names; the middleware matches the
// request against the app's routes itself because it runs before Fiber has matched the final route.
//
// Blocked requests get the agent's block status (403) with a JSON body holding the request id. Handlers
// pass c.UserContext() to the sink helpers (database/sql wrapper, rasp.Command, rasp.Open, rasp.Transport);
// a handler error matching rasp.ErrBlocked is turned into the same block response.
func RASP(agent *rasp.Agent) fiber.Handler {
	routes := &routeParams{}
	return func(c *fiber.Ctx) error {
		a := agent
		if a == nil {
			a = rasp.Default()
		}
		req := c.Request()
		path, query, _ := strings.Cut(utils.UnsafeString(req.RequestURI()), "?")

		var ip netip.Addr
		if h := a.ClientIPHeader(); h != "" {
			ip = rasp.ParseClientIP("", c.Get(h))
		}
		if !ip.IsValid() {
			if addr, ok := netip.AddrFromSlice(c.Context().RemoteIP()); ok {
				ip = addr.Unmap()
			}
		}

		r := a.Begin(c.Method(), path, ip)
		if r == nil {
			return c.Next()
		}
		defer r.Release()
		if !plainPath(path) {
			routes.inspect(c.App(), r, c.Method(), path)
		}
		r.InspectPath(path)
		r.InspectQuery(query)
		req.Header.VisitAll(func(k, v []byte) { //nolint:staticcheck // VisitAll is kept for older fasthttp versions supported by fiber v2.
			key := utils.UnsafeString(k)
			if strings.EqualFold(key, fiber.HeaderCookie) {
				r.InspectCookies(utils.UnsafeString(v))
				return
			}
			r.InspectHeader(key, utils.UnsafeString(v))
		})
		if ct := utils.UnsafeString(req.Header.ContentType()); rasp.InspectsBody(ct) && a.MaxBodyBytes() >= 0 {
			if req.IsBodyStream() {
				inspectStream(r, req, ct, a.MaxBodyBytes())
			} else if body := req.Body(); len(body) > 0 {
				r.InspectBody(ct, body)
			}
		}

		ctx := c.UserContext()
		if d := r.Evaluate(ctx); d != nil {
			return sendBlocked(c, a, d.EventID)
		}
		c.SetUserContext(r.Context(ctx))
		err := c.Next()
		c.SetUserContext(ctx)
		if d, ok := rasp.IsBlocked(err); ok {
			return sendBlocked(c, a, d.EventID)
		}
		return err
	}
}

func sendBlocked(c *fiber.Ctx, a *rasp.Agent, id string) error {
	c.Set(rasp.RequestIDHeader, id)
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Status(a.BlockStatus()).Send(rasp.BlockResponse(id))
}

// inspectStream inspects the first max bytes of a streamed body (StreamRequestBody) and puts them back in
// front of the rest of the stream, so large uploads are not read into memory.
func inspectStream(r *rasp.Request, req *fasthttp.Request, ct string, max int) {
	stream := req.BodyStream()
	if stream == nil {
		return
	}
	if cl := req.Header.ContentLength(); cl >= 0 && cl < max {
		max = cl
	}
	prefix := make([]byte, max)
	n, err := io.ReadFull(stream, prefix)
	prefix = prefix[:n]
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		req.SetBodyStream(bytes.NewReader(prefix), n)
	} else {
		req.SetBodyStream(io.MultiReader(bytes.NewReader(prefix), stream), req.Header.ContentLength())
	}
	r.InspectBody(ct, prefix)
}

func plainPath(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '/') {
			return false
		}
	}
	return true
}

// routeParams matches request paths against the app's routes to name their parameters. Only requests whose
// path has non-plain characters get here, so the regular expressions stay off the common path.
type routeParams struct {
	table atomic.Pointer[routeTable]
	mu    sync.Mutex
}

type routeTable struct {
	app      *fiber.App
	handlers uint32
	byMethod map[string][]paramRoute
}

type paramRoute struct {
	re     *regexp.Regexp // nil: the route has no parameters (or a pattern we do not parse)
	params []string
}

func (p *routeParams) inspect(app *fiber.App, r *rasp.Request, method, path string) {
	t := p.table.Load()
	if t == nil || t.app != app || t.handlers != app.HandlersCount() {
		t = p.build(app)
	}
	for _, rt := range t.byMethod[method] {
		if rt.re == nil {
			continue
		}
		m := rt.re.FindStringSubmatchIndex(path)
		if m == nil {
			continue
		}
		for i, name := range rt.params {
			if s, e := m[2*i+2], m[2*i+3]; s >= 0 {
				r.InspectParam(name, path[s:e])
			}
		}
		return
	}
}

func (p *routeParams) build(app *fiber.App) *routeTable {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t := p.table.Load(); t != nil && t.app == app && t.handlers == app.HandlersCount() {
		return t
	}
	cfg := app.Config()
	t := &routeTable{app: app, handlers: app.HandlersCount(), byMethod: map[string][]paramRoute{}}
	methods := cfg.RequestMethods
	if len(methods) == 0 {
		methods = fiber.DefaultMethods
	}
	for i, routes := range app.Stack() {
		if i >= len(methods) {
			break
		}
		var list []paramRoute
		for _, rt := range routes {
			if len(rt.Params) == 0 {
				continue
			}
			list = append(list, paramRoute{re: compileRoute(rt.Path, len(rt.Params), cfg.CaseSensitive, cfg.StrictRouting), params: rt.Params})
		}
		if len(list) > 0 {
			t.byMethod[methods[i]] = list
		}
	}
	p.table.Store(t)
	return t
}

// compileRoute turns a Fiber route pattern into a regular expression with one group per parameter:
// ":name" (up to the next '/' or the following literal), ":name?" (optional), "*" and "+" (greedy), with
// constraints ("<int>") ignored. It returns nil when the group count does not match the route's parameters.
func compileRoute(pattern string, nParams int, caseSensitive, strict bool) *regexp.Regexp {
	var b strings.Builder
	if !caseSensitive {
		b.WriteString("(?i)")
	}
	b.WriteString("^")
	groups := 0
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch {
		case c == '\\' && i+1 < len(pattern):
			i++
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		case c == ':':
			j := i + 1
			for j < len(pattern) && strings.IndexByte("?:\\/-.<", pattern[j]) < 0 {
				j++
			}
			if j < len(pattern) && pattern[j] == '<' {
				for j < len(pattern) && pattern[j] != '>' {
					j++
				}
				j++
			}
			groups++
			if j < len(pattern) && pattern[j] == '?' {
				if s := b.String(); strings.HasSuffix(s, "/") {
					b.Reset()
					b.WriteString(s[:len(s)-1])
					b.WriteString("(?:/([^/]*))?")
				} else {
					b.WriteString("([^/]*?)")
				}
				j++
			} else {
				b.WriteString("([^/]+?)")
			}
			i = j - 1
		case c == '*':
			groups++
			b.WriteString("(.*)")
		case c == '+':
			groups++
			b.WriteString("(.+)")
		default:
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		}
	}
	if !strict {
		b.WriteString("/?")
	}
	b.WriteString("$")
	if groups != nParams {
		return nil
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}
