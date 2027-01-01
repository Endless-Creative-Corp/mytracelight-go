package rasp

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

type captured struct {
	mu     sync.Mutex
	events []*mytracelight.Event
}

func (c *captured) all() []*mytracelight.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*mytracelight.Event(nil), c.events...)
}

func testHub(t *testing.T) (*mytracelight.Hub, *captured) {
	t.Helper()
	c := &captured{}
	client, err := mytracelight.NewClient(mytracelight.ClientOptions{
		Dsn:       "http://public@example.com/1",
		Transport: &mytracelight.MockTransport{},
		BeforeSend: func(e *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			c.mu.Lock()
			c.events = append(c.events, e)
			c.mu.Unlock()
			return e
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return mytracelight.NewHub(client, mytracelight.NewScope()), c
}

func serve(h http.Handler, method, target, ct, body string, hdr map[string]string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func echo() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	})
}

func TestMiddlewareMonitorReports(t *testing.T) {
	hub, cap := testHub(t)
	a := New(Config{Hub: hub})
	w := serve(a.Handler(echo()), "POST", "/search?q=1%27%20UNION%20SELECT%20password%20FROM%20users--", "application/json", `{"comment":"hello"}`,
		map[string]string{"User-Agent": "sqlmap/1.7", "Authorization": "Bearer ${jndi:ldap://x/a}"})
	if w.Code != 200 || w.Body.String() != `{"comment":"hello"}` {
		t.Fatalf("monitor must pass the request and keep the body: %d %q", w.Code, w.Body.String())
	}
	evs := cap.all()
	rulesSeen := map[string]*mytracelight.Event{}
	for _, e := range evs {
		rulesSeen[e.Tags["rasp.rule"]] = e
	}
	e := rulesSeen["sqli.union_select"]
	if e == nil || rulesSeen["scanner.user_agent"] == nil {
		t.Fatalf("events: %v", rulesSeen)
	}
	if _, ok := rulesSeen["jndi.lookup"]; ok {
		t.Error("credential headers must not be inspected")
	}
	rc := e.Contexts["rasp"]
	if e.Tags["mytracelight.rasp"] != "1" || rc["blocked"] != false || rc["location"] != "query" || rc["param"] != "q" ||
		rc["route"] != "/search" || rc["method"] != "POST" || rc["severity"] != "high" || rc["user_agent"] != "sqlmap/1.7" {
		t.Errorf("event shape: tags=%v rasp=%v", e.Tags, rc)
	}
	if e.User.IPAddress != "192.0.2.1" || e.Transaction != "POST /search" || e.Level != mytracelight.LevelWarning {
		t.Errorf("event fields: %+v %q", e.User, e.Transaction)
	}
}

func TestMiddlewareBlock(t *testing.T) {
	hub, cap := testHub(t)
	a := New(Config{Hub: hub, Mode: ModeBlock, Categories: map[Category]Mode{CategoryScanner: ModeMonitor}})
	called := false
	h := a.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	w := serve(h, "POST", "/comments", "application/x-www-form-urlencoded", "text=%3Cscript%3Ealert(1)%3C%2Fscript%3E", nil)
	if w.Code != 403 || called {
		t.Fatalf("want 403, got %d (handler called %v)", w.Code, called)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["request_id"] == "" || w.Header().Get(RequestIDHeader) != body["request_id"] {
		t.Fatalf("block body: %s %v", w.Body.String(), err)
	}
	evs := cap.all()
	if len(evs) != 1 || string(evs[0].EventID) != body["request_id"] || evs[0].Contexts["rasp"]["blocked"] != true {
		t.Fatalf("blocked event must carry the request id: %+v", evs)
	}

	// Scanner in monitor mode: reported, not blocked.
	called = false
	w = serve(h, "GET", "/", "", "", map[string]string{"User-Agent": "Nikto/2.5"})
	if w.Code != 200 || !called {
		t.Fatalf("scanner is monitor-only: %d", w.Code)
	}

	// Benign traffic.
	called = false
	w = serve(h, "POST", "/users?page=2", "application/json", `{"name":"Conan O'Brien","bio":"I like SQL; see https://example.com"}`, map[string]string{"Cookie": "session=abc123; theme=dark"})
	if w.Code != 200 || !called {
		t.Fatalf("benign request blocked: %d %s", w.Code, w.Body.String())
	}
}

func TestMiddlewareSinkContext(t *testing.T) {
	a := New(Config{Mode: ModeBlock, Categories: map[Category]Mode{CategorySQLi: ModeMonitor}})
	var sinkErr error
	h := a.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.Update(Config{Mode: ModeBlock}) // inspection already passed in monitor mode
		sinkErr = CheckSQL(r.Context(), "SELECT * FROM t WHERE name = '"+r.URL.Query().Get("name")+"'")
		if WriteBlocked(w, sinkErr) {
			return
		}
	}))
	w := serve(h, "GET", "/t?name=x%27%20or%20%27a%27%3D%27a", "", "", nil)
	if _, ok := IsBlocked(sinkErr); !ok || w.Code != 403 {
		t.Fatalf("sink must see the request inputs: %v %d", sinkErr, w.Code)
	}
}

func TestRateLimitedReporting(t *testing.T) {
	hub, cap := testHub(t)
	var detections int
	a := New(Config{Hub: hub, ReportBurst: 3, ReportsPerMinute: 1, DedupeWindow: time.Hour, OnDetection: func(context.Context, Detection) { detections++ }})
	h := a.Handler(echo())
	for i := 0; i < 20; i++ {
		serve(h, "GET", "/a?x=%3Cscript%3E", "", "", nil)
	}
	for i := 0; i < 5; i++ {
		serve(h, "GET", "/b?x=%3Cscript%3E", "", "", nil)
	}
	if detections != 25 {
		t.Errorf("every detection is seen by OnDetection: %d", detections)
	}
	if n := len(cap.all()); n != 2 {
		t.Errorf("dedupe per rule/route: want 2 events, got %d", n)
	}
	l := &limiter{}
	l.init(Config{ReportBurst: 2, ReportsPerMinute: 60, DedupeWindow: time.Second})
	now := time.Now()
	ok1, _ := l.allow("a", now, false)
	ok2, _ := l.allow("a", now, false)
	ok3, _ := l.allow("b", now, false)
	ok4, _ := l.allow("c", now, false)
	ok5, sup := l.allow("a", now.Add(2*time.Second), false)
	if !ok1 || ok2 || !ok3 || ok4 || !ok5 || sup != 1 {
		t.Errorf("limiter: %v %v %v %v %v suppressed=%d", ok1, ok2, ok3, ok4, ok5, sup)
	}
}

func TestBodyLimit(t *testing.T) {
	a := New(Config{Mode: ModeBlock, MaxBodyBytes: 16})
	payload := strings.Repeat("a", 32) + "<script>alert(1)</script>"
	w := serve(a.Handler(echo()), "POST", "/", "text/plain", payload, nil)
	if w.Code != 200 || w.Body.String() != payload {
		t.Fatalf("payload beyond the inspected prefix passes, body intact: %d", w.Code)
	}
	w = serve(a.Handler(echo()), "POST", "/", "application/octet-stream", "<script>alert(1)</script>", nil)
	if w.Code != 200 {
		t.Fatal("binary bodies are not inspected")
	}
}

func multipartBody(t *testing.T, fields map[string]string, fileField, fileName, fileContent string) (string, string) {
	t.Helper()
	var b strings.Builder
	mw := multipart.NewWriter(&b)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileField != "" {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="`+fileField+`"; filename="`+fileName+`"`)
		h.Set("Content-Type", "application/octet-stream")
		fw, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(fw, fileContent)
	}
	_ = mw.Close()
	return mw.FormDataContentType(), b.String()
}

func TestMultipartBody(t *testing.T) {
	var got []Detection
	a := New(Config{Mode: ModeBlock, Categories: map[Category]Mode{CategoryPathTraversal: ModeMonitor},
		OnDetection: func(_ context.Context, d Detection) { got = append(got, d) }})
	var form map[string][]string
	var fileName string
	h := a.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("handler must still read the whole body: %v", err)
			return
		}
		form = r.MultipartForm.Value
		if fh := r.MultipartForm.File["upload"]; len(fh) == 1 {
			fileName = fh[0].Filename
		}
	}))

	ct, body := multipartBody(t, map[string]string{"title": "hello"}, "upload", "../../etc/passwd", "<script>alert(1)</script> ' UNION SELECT password FROM users--")
	w := serve(h, "POST", "/upload", ct, body, nil)
	if w.Code != 200 || form["title"][0] != "hello" || fileName != "passwd" {
		t.Fatalf("file contents are not inspected and the body is replayed: %d %v %q", w.Code, form, fileName)
	}
	if len(got) != 1 || got[0].Category != CategoryPathTraversal || got[0].Location != LocationForm || got[0].Param != "upload.filename" {
		t.Fatalf("file name must be inspected: %+v", got)
	}

	got = nil
	ct, body = multipartBody(t, map[string]string{"comment": "<script>alert(1)</script>"}, "", "", "")
	w = serve(h, "POST", "/upload", ct, body, nil)
	if w.Code != 403 || len(got) != 1 || got[0].Param != "comment" || got[0].Location != LocationForm {
		t.Fatalf("field values must be inspected: %d %+v", w.Code, got)
	}
}

func TestMultipartBodyLimit(t *testing.T) {
	a := New(Config{Mode: ModeBlock, MaxBodyBytes: 512})
	ct, body := multipartBody(t, map[string]string{"a": "ok"}, "upload", "x.bin", strings.Repeat("A", 4096))
	ct2, body2 := multipartBody(t, nil, "upload", "x.bin", strings.Repeat("A", 4096)+"<script>alert(1)</script>")
	for _, c := range [][2]string{{ct, body}, {ct2, body2}} {
		if w := serve(a.Handler(echo()), "POST", "/", c[0], c[1], nil); w.Code != 200 || w.Body.String() != c[1] {
			t.Fatalf("large multipart body: %d", w.Code)
		}
	}
	// A field cut by the limit is still inspected up to the limit.
	ct, body = multipartBody(t, map[string]string{"q": "<script>alert(1)</script>" + strings.Repeat("A", 4096)}, "", "", "")
	if w := serve(a.Handler(echo()), "POST", "/", ct, body, nil); w.Code != 403 {
		t.Fatalf("truncated field: %d", w.Code)
	}
}

// TestSinkAfterRelease: a goroutine started by the handler calls a sink after the request was released and
// its pooled Request reused by another request; the sink must still see the first request's inputs.
func TestSinkAfterRelease(t *testing.T) {
	a := New(Config{Mode: ModeBlock, Categories: map[Category]Mode{CategorySQLi: ModeMonitor}})
	var (
		mu   sync.Mutex
		ctxs []context.Context
	)
	h := a.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ctxs = append(ctxs, r.Context())
		mu.Unlock()
	}))
	serve(h, "GET", "/first?name=x%27%20or%20%27a%27%3D%27a", "", "", map[string]string{"User-Agent": "agent-one"})
	for i := 0; i < 50; i++ {
		serve(h, "GET", "/other?id=2&note=hello%20there%20friend", "", "", map[string]string{"User-Agent": "agent-two"})
	}
	a.Update(Config{Mode: ModeBlock})

	errc := make(chan error, 1)
	go func() { errc <- CheckSQL(ctxs[0], "SELECT * FROM t WHERE name = 'x' or 'a'='a'") }()
	d, ok := IsBlocked(<-errc)
	if !ok || d.Param != "name" || d.Location != LocationQuery || d.Route != "/first" || d.Method != "GET" || d.UserAgent != "agent-one" {
		t.Fatalf("sink after release must see the request's own inputs: %+v", d)
	}
	if err := CheckSQL(ctxs[1], "SELECT * FROM t WHERE id = 2 AND note = 'hello there friend'"); err != nil {
		t.Fatalf("other request: %v", err)
	}
}

func TestReportedTagOnTransaction(t *testing.T) {
	hub, _ := testHub(t)
	var sinks int
	// Request-level SQLi rules off, so the SQL case is only caught by the sink.
	a := New(Config{Hub: hub, DisabledRules: []string{"sqli.union_select", "sqli.tautology", "sqli.stacked_query", "sqli.time_based", "sqli.schema_probe", "sqli.comment_terminator"},
		OnDetection: func(_ context.Context, d Detection) {
			if d.Sink != "" {
				sinks++
			}
		}})
	h := a.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_ = CheckSQL(r.Context(), "SELECT * FROM t WHERE id = "+r.URL.Query().Get("id"))
	}))
	run := func(target string) map[string]string {
		ctx := mytracelight.SetHubOnContext(context.Background(), hub)
		tx := mytracelight.StartTransaction(ctx, "GET /t")
		req := httptest.NewRequest("GET", target, nil).WithContext(tx.Context())
		h.ServeHTTP(httptest.NewRecorder(), req)
		tx.Finish()
		return tx.Tags
	}
	if tags := run("/t?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E"); tags[ReportedTag] != "1" {
		t.Errorf("request detection must mark the transaction: %v", tags)
	}
	if tags := run("/t?id=1%20OR%201%3D1"); tags[ReportedTag] != "1" || sinks != 1 {
		t.Errorf("sink detection must mark the transaction: %v (sink detections %d)", tags, sinks)
	}
	if tags := run("/t?id=42&q=blue%20shirt"); tags[ReportedTag] != "" {
		t.Errorf("benign request must not be marked: %v", tags)
	}
}
