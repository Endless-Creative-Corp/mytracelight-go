package mytracelightfiber_test

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfiber "github.com/Endless-Creative-Corp/mytracelight-go/fiber"
	"github.com/Endless-Creative-Corp/mytracelight-go/rasp"
)

func raspApp(t *testing.T, cfg rasp.Config) (*fiber.App, func() []*mytracelight.Event) {
	t.Helper()
	var mu sync.Mutex
	var events []*mytracelight.Event
	if err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn:              "http://public@example.com/1",
		EnableTracing:    true,
		TracesSampleRate: 1,
		Transport:        &mytracelight.MockTransport{},
		BeforeSend: func(e *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			mu.Lock()
			events = append(events, e)
			mu.Unlock()
			return e
		},
	}); err != nil {
		t.Fatal(err)
	}
	agent := rasp.New(cfg)
	app := fiber.New()
	app.Use(mytracelightfiber.New(mytracelightfiber.Options{}))
	app.Use(mytracelightfiber.RASP(agent))
	app.Post("/comments", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/orders", func(c *fiber.Ctx) error {
		q := "SELECT id FROM orders WHERE ref = '" + c.Query("ref") + "'"
		if err := rasp.CheckSQL(c.UserContext(), q); err != nil {
			return err
		}
		return c.SendString("orders")
	})
	return app, func() []*mytracelight.Event {
		mu.Lock()
		defer mu.Unlock()
		return append([]*mytracelight.Event(nil), events...)
	}
}

func do(t *testing.T, app *fiber.App, method, target, ct, body string, hdr map[string]string) (int, string, string) {
	t.Helper()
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
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header.Get(rasp.RequestIDHeader)
}

func TestRASPMonitor(t *testing.T) {
	app, events := raspApp(t, rasp.Config{})
	code, body, _ := do(t, app, "POST", "/comments?x=1", "application/json", `{"text":"<img src=x onerror=alert(1)>"}`, map[string]string{"User-Agent": "Mozilla/5.0"})
	if code != 200 || body != "ok" {
		t.Fatalf("monitor passes: %d %s", code, body)
	}
	evs := events()
	if len(evs) != 1 {
		t.Fatalf("want 1 event, got %d", len(evs))
	}
	e := evs[0]
	rc := e.Contexts["rasp"]
	if e.Tags["rasp.rule"] != "xss.event_handler" || rc["location"] != "json" || rc["param"] != "text" || rc["blocked"] != false {
		t.Errorf("event: %v %v", e.Tags, rc)
	}
	if tr, ok := e.Contexts["trace"]; !ok || tr["trace_id"] == "" || rc["trace_id"] == nil {
		t.Errorf("event must carry the request trace: %v", e.Contexts["trace"])
	}
}

func TestRASPBlock(t *testing.T) {
	app, events := raspApp(t, rasp.Config{Mode: rasp.ModeBlock})
	code, body, id := do(t, app, "POST", "/comments", "application/x-www-form-urlencoded", "text=%3Cscript%3Ealert(1)%3C/script%3E", nil)
	var out map[string]string
	_ = json.Unmarshal([]byte(body), &out)
	if code != 403 || out["request_id"] == "" || out["request_id"] != id {
		t.Fatalf("block: %d %s %s", code, body, id)
	}
	if evs := events(); len(evs) != 1 || string(evs[0].EventID) != id {
		t.Fatalf("event id must match the request id")
	}

	code, _, _ = do(t, app, "POST", "/comments?page=2", "application/json", `{"name":"O'Brien","text":"See https://example.com; thanks!"}`, map[string]string{"Cookie": "sid=abc; theme=dark"})
	if code != 200 {
		t.Fatalf("benign request blocked: %d", code)
	}
}

func TestRASPSinkBlockedByHandlerError(t *testing.T) {
	// Request inspection only monitors SQL injection; the SQL sink check blocks.
	app, _ := raspApp(t, rasp.Config{Mode: rasp.ModeBlock, Categories: map[rasp.Category]rasp.Mode{rasp.CategorySQLi: rasp.ModeBlock}, DisabledRules: []string{"sqli.tautology"}})
	code, body, id := do(t, app, "GET", "/orders?ref=x%27%20OR%20%27a%27%3D%27a", "", "", nil)
	if code != 403 || id == "" || !strings.Contains(body, id) {
		t.Fatalf("sink block: %d %s", code, body)
	}
	code, body, _ = do(t, app, "GET", "/orders?ref=INV-2026-001", "", "", nil)
	if code != 200 || body != "orders" {
		t.Fatalf("legit: %d %s", code, body)
	}
}

func multipartBody(t *testing.T, field, value, fileName, fileContent string) (string, string) {
	t.Helper()
	var b strings.Builder
	mw := multipart.NewWriter(&b)
	if field != "" {
		_ = mw.WriteField(field, value)
	}
	fw, err := mw.CreateFormFile("upload", fileName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(fw, fileContent)
	_ = mw.Close()
	return mw.FormDataContentType(), b.String()
}

func TestRASPMultipart(t *testing.T) {
	for _, stream := range []bool{false, true} {
		var got []rasp.Detection
		agent := rasp.New(rasp.Config{Mode: rasp.ModeBlock, MaxBodyBytes: 1024, OnDetection: func(_ context.Context, d rasp.Detection) { got = append(got, d) }})
		app := fiber.New(fiber.Config{StreamRequestBody: stream})
		app.Use(mytracelightfiber.RASP(agent))
		app.Post("/upload", func(c *fiber.Ctx) error {
			fh, err := c.FormFile("upload")
			if err != nil {
				return err
			}
			return c.SendString(c.FormValue("title") + ":" + strconv.FormatInt(fh.Size, 10))
		})

		big := strings.Repeat("A", 8192) + "<script>alert(1)</script>"
		ct, body := multipartBody(t, "title", "hello", "report.pdf", big)
		code, out, _ := do(t, app, "POST", "/upload", ct, body, nil)
		if code != 200 || out != "hello:"+strconv.Itoa(len(big)) || len(got) != 0 {
			t.Fatalf("stream=%v: file contents are not inspected and the body stays intact: %d %q %+v", stream, code, out, got)
		}

		ct, body = multipartBody(t, "title", "1' UNION SELECT password FROM users--", "a.txt", "x")
		if code, _, _ = do(t, app, "POST", "/upload", ct, body, nil); code != 403 || len(got) != 1 || got[0].Param != "title" {
			t.Fatalf("stream=%v: field value: %d %+v", stream, code, got)
		}

		got = nil
		ct, body = multipartBody(t, "", "", "<svg onload=alert(1)>.png", "x")
		if code, _, _ = do(t, app, "POST", "/upload", ct, body, nil); code != 403 || len(got) != 1 || got[0].Param != "upload.filename" {
			t.Fatalf("stream=%v: file name: %d %+v", stream, code, got)
		}
	}
}

func TestRASPRouteParams(t *testing.T) {
	var got []rasp.Detection
	agent := rasp.New(rasp.Config{OnDetection: func(_ context.Context, d rasp.Detection) { got = append(got, d) }})
	app := fiber.New()
	app.Use(mytracelightfiber.RASP(agent))
	ok := func(c *fiber.Ctx) error { return c.SendString("ok") }
	app.Get("/users/:id", ok)
	app.Get("/flights/:from-:to", ok)
	app.Get("/items/:id<int>/tags/:tag?", ok)
	app.Get("/files/*", ok)
	app.Post("/users/:name", ok)

	cases := []struct {
		method, target, param string
		cat                   rasp.Category
	}{
		{"GET", "/users/1%27%20UNION%20SELECT%20password%20FROM%20users--", "id", rasp.CategorySQLi},
		{"GET", "/flights/LAX-%3Cimg%20src=x%20onerror=alert(1)%3E", "to", rasp.CategoryXSS},
		{"GET", "/items/1/tags/%3Cimg%20src=x%20onerror=alert(1)%3E", "tag", rasp.CategoryXSS},
		{"GET", "/files/docs/%3Cimg%20src=x%20onerror=alert(1)%3E", "*1", rasp.CategoryXSS},
		{"POST", "/USERS/%3Cimg%20src=x%20onerror=alert(1)%3E/", "name", rasp.CategoryXSS},
		{"GET", "/nowhere/%3Cimg%20src=x%20onerror=alert(1)%3E", "path", rasp.CategoryXSS},
	}
	for _, tc := range cases {
		got = nil
		do(t, app, tc.method, tc.target, "", "", nil)
		if len(got) == 0 || got[0].Location != rasp.LocationPath || got[0].Param != tc.param || got[0].Category != tc.cat {
			t.Errorf("%s %s: want path:%s %s, got %+v", tc.method, tc.target, tc.param, tc.cat, got)
		}
	}

	// Routes added after the first request are picked up.
	app.Get("/late/:slug", ok)
	got = nil
	do(t, app, "GET", "/late/%3Cimg%20src=x%20onerror=alert(1)%3E", "", "", nil)
	if len(got) == 0 || got[0].Param != "slug" {
		t.Errorf("late route: %+v", got)
	}
}

func TestRASPSinkAfterHandlerReturns(t *testing.T) {
	agent := rasp.New(rasp.Config{Mode: rasp.ModeBlock, Categories: map[rasp.Category]rasp.Mode{rasp.CategorySQLi: rasp.ModeMonitor}})
	app := fiber.New()
	app.Use(mytracelightfiber.RASP(agent))
	ctxs := make(chan context.Context, 8)
	app.Get("/*", func(c *fiber.Ctx) error {
		ctxs <- c.UserContext()
		return nil
	})
	do(t, app, "GET", "/first?name=x%27%20or%20%27a%27%3D%27a", "", "", nil)
	first := <-ctxs
	do(t, app, "GET", "/second?note=hello%20there%20friend", "", "", nil)
	<-ctxs
	agent.Update(rasp.Config{Mode: rasp.ModeBlock})
	d, ok := rasp.IsBlocked(rasp.CheckSQL(first, "SELECT * FROM t WHERE name = 'x' or 'a'='a'"))
	if !ok || d.Param != "name" || d.Route != "/first" || d.Method != "GET" {
		t.Fatalf("sink after the handler returned: %+v", d)
	}
}

func TestRASPReportedTagOnTransaction(t *testing.T) {
	var mu sync.Mutex
	txs := map[string]map[string]string{}
	if err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn:              "http://public@example.com/1",
		EnableTracing:    true,
		TracesSampleRate: 1,
		Transport:        &mytracelight.MockTransport{},
		BeforeSendTransaction: func(e *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			mu.Lock()
			txs[e.Request.URL] = e.Tags
			mu.Unlock()
			return e
		},
	}); err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	app.Use(mytracelightfiber.New(mytracelightfiber.Options{}))
	app.Use(mytracelightfiber.RASP(rasp.New(rasp.Config{})))
	app.Get("/*", func(c *fiber.Ctx) error { return c.SendString("ok") })
	do(t, app, "GET", "/attack?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E", "", "", nil)
	do(t, app, "GET", "/benign?q=blue%20shirt", "", "", nil)
	mytracelight.Flush(time.Second)
	mu.Lock()
	defer mu.Unlock()
	var attack, benign map[string]string
	seen := 0
	for u, tags := range txs {
		switch {
		case strings.Contains(u, "/attack"):
			attack = tags
			seen++
		case strings.Contains(u, "/benign"):
			benign = tags
			seen++
		}
	}
	if seen != 2 || attack[rasp.ReportedTag] != "1" || benign[rasp.ReportedTag] != "" {
		t.Fatalf("transaction marker: attack=%v benign=%v (all %v)", attack, benign, txs)
	}
}
