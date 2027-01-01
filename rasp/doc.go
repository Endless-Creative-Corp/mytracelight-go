// Package rasp is MyTraceLight's runtime application self-protection for Go services.
//
// It works at two levels:
//
//   - Request inspection (a WAF inside the process): the middlewares decode and inspect the path, query,
//     selected headers, cookies, and form/JSON/text bodies (bounded by Config.MaxBodyBytes) for SQL injection,
//     XSS, path traversal, command injection, SSRF targets, Log4Shell lookups, template injection, XXE and
//     scanner user agents. Values are URL-, HTML- and unicode-unescaped before matching.
//   - Sinks (higher precision): the request's inputs are kept in its context and checked where they are used.
//     CheckSQL (or the WrapDriver/WrapConnector database/sql wrapper) flags an input that changes the token
//     structure of a statement; Command/CheckCommand an input that reaches a shell with metacharacters
//     (cmd.exe rules for cmd and batch files on Windows), names the binary or injects an option;
//     Open/CheckPath a path leaving its base directory; Transport an outbound
//     request to an internal or metadata address whose host came from the request (or every one, with
//     SSRFAlways). The resolved address is checked at dial time when Transport wraps nil or an
//     *http.Transport (its DialContext/DialTLSContext are wrapped); a custom RoundTripper of another type
//     only gets the URL check (IP literals and local names), so DNS names resolving inside pass. Wrap the
//     innermost *http.Transport, or use WrapDialer on its net.Dialer, to keep the dial-time check.
//
// Each category runs in ModeOff, ModeMonitor (report only, the default) or ModeBlock (403 JSON with a
// request id, or ErrBlocked from the sink helpers). Allowlist entries exempt routes, client addresses,
// parameters, categories or rules. Detections are reported through the MyTraceLight hub as events tagged
// mytracelight.rasp=1 with a "rasp" context (rule, category, severity, blocked, location, param, redacted
// sample, route, client ip, user agent, trace/span id); the server's AppSec module stores them as security
// events. The request's transaction also gets the tag mytracelight.rasp.reported=1 (ReportedTag) so the
// server's WAF scanner can skip requests RASP already reported. Reporting is rate limited (Config.ReportsPerMinute, DedupeWindow); detection and blocking are not.
// Decoys (Config.Decoys, or set on the server) are paths and credentials that no legitimate client uses; any use is
// reported as decoy.path or decoy.credential. Only their hashes are kept, and a report never contains the credential.
//
// With Config.Remote the agent polls the project's RASP settings from the server every 60s and falls back to
// the local configuration when the server is unreachable.
//
// # Fiber
//
//	mytracelight.Init(mytracelight.ClientOptions{Dsn: dsn, EnableTracing: true, TracesSampleRate: 0.2})
//	rasp.Init(rasp.Config{
//		Mode:       rasp.ModeMonitor,
//		Categories: map[rasp.Category]rasp.Mode{rasp.CategorySQLi: rasp.ModeBlock, rasp.CategoryCmdInjection: rasp.ModeBlock},
//		Allowlist:  []rasp.AllowRule{{Route: "/api/posts*", Param: "json:body", Categories: []rasp.Category{rasp.CategorySQLi, rasp.CategoryXSS}}},
//		Remote:     &rasp.RemoteConfig{Org: "endless", Project: "orders-api"},
//	})
//	app := fiber.New()
//	app.Use(mytracelightfiber.New(mytracelightfiber.Options{}))
//	app.Use(mytracelightfiber.RASP(nil)) // after the MyTraceLight middleware
//
//	db := sql.OpenDB(rasp.WrapConnector(connector))
//	app.Get("/orders", func(c *fiber.Ctx) error {
//		rows, err := db.QueryContext(c.UserContext(), "SELECT id FROM orders WHERE ref = '"+c.Query("ref")+"'")
//		if err != nil {
//			return err // a blocked statement becomes a 403 response
//		}
//		defer rows.Close()
//		// ...
//	})
//
// Sinks need the request context: pass c.UserContext() (Fiber) or r.Context() (net/http) to QueryContext,
// rasp.Command, rasp.Open and outbound requests made with rasp.Transport.
//
// # net/http
//
//	handler := mytracelighthttp.New(mytracelighthttp.Options{}).Handle(rasp.Middleware(mux))
//	client := &http.Client{Transport: rasp.Transport(nil)}
//	f, err := rasp.Open(r.Context(), "/srv/uploads", r.URL.Query().Get("name"))
//	if rasp.WriteBlocked(w, err) { return }
package rasp
