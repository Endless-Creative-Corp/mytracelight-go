package mytracelightecho_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightecho "github.com/Endless-Creative-Corp/mytracelight-go/echo"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/labstack/echo/v5"
)

func TestIntegration(t *testing.T) {
	largePayload := strings.Repeat("Large", 3*1024) // 15 KB

	tests := []struct {
		RequestPath string
		RoutePath   string
		Method      string
		WantStatus  int
		Body        string
		ContentType string
		Handler     echo.HandlerFunc

		WantEvent       *mytracelight.Event
		WantTransaction *mytracelight.Event
	}{
		{
			RequestPath: "/panic/1",
			RoutePath:   "/panic/:id",
			Method:      "GET",
			WantStatus:  200,
			Handler: func(_ *echo.Context) error {
				panic("test")
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelFatal,
				Message: "test",
				Request: &mytracelight.Request{
					URL:    "/panic/1",
					Method: "GET",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /panic/:id",
				Request: &mytracelight.Request{
					URL:    "/panic/1",
					Method: "GET",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "route"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodGet,
							"http.response.status_code": http.StatusOK,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusOK,
					}.Map(),
				},
			},
		},
		{
			RequestPath: "/404/1",
			RoutePath:   "",
			Method:      "GET",
			WantStatus:  404,
			Handler:     nil,
			WantEvent:   nil,
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /404/1",
				Request: &mytracelight.Request{
					URL:    "/404/1",
					Method: "GET",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodGet,
							"http.response.status_code": http.StatusNotFound,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusNotFound,
					}.Map(),
				}},
		},
		{
			RequestPath: "/post",
			RoutePath:   "/post",
			Method:      "POST",
			WantStatus:  200,
			Body:        `{"safe":"value"}`,
			ContentType: "application/json",
			Handler: func(c *echo.Context) error {
				hub := mytracelightecho.GetHubFromContext(c)
				body, err := io.ReadAll(c.Request().Body)
				if err != nil {
					t.Error(err)
				}
				hub.CaptureMessage("post: " + string(body))
				return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: `post: {"safe":"value"}`,
				Request: &mytracelight.Request{
					URL:    "/post",
					Method: "POST",
					Data:   `{"safe":"value"}`,
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"Content-Length":  "16",
						"Content-Type":    "application/json",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post",
				Request: &mytracelight.Request{
					URL:    "/post",
					Method: "POST",
					Data:   `{"safe":"value"}`,
					Headers: map[string]string{
						"Content-Length":  "16",
						"Content-Type":    "application/json",
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "route"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodPost,
							"http.response.status_code": http.StatusOK,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusOK,
					}.Map(),
				}},
		},
		{
			RequestPath: "/get",
			RoutePath:   "/get",
			Method:      "GET",
			WantStatus:  200,
			Handler: func(c *echo.Context) error {
				hub := mytracelightecho.GetHubFromContext(c)
				hub.CaptureMessage("get")
				return c.JSON(http.StatusOK, map[string]string{"status": "get"})
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "get",
				Request: &mytracelight.Request{
					URL:    "/get",
					Method: "GET",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /get",
				Request: &mytracelight.Request{
					URL:    "/get",
					Method: "GET",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "route"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodGet,
							"http.response.status_code": http.StatusOK,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusOK,
					}.Map(),
				}},
		},
		{
			RequestPath: "/post/large",
			RoutePath:   "/post/large",
			Method:      "POST",
			WantStatus:  200,
			Body:        largePayload,
			Handler: func(c *echo.Context) error {
				hub := mytracelightecho.GetHubFromContext(c)
				body, err := io.ReadAll(c.Request().Body)
				if err != nil {
					t.Error(err)
				}
				hub.CaptureMessage(fmt.Sprintf("post: %d KB", len(body)/1024))
				return nil
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "post: 15 KB",
				Request: &mytracelight.Request{
					URL:    "/post/large",
					Method: "POST",
					// Actual request body omitted because too large.
					Data: "",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"Content-Length":  "15360",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post/large",
				Request: &mytracelight.Request{
					URL:    "/post/large",
					Method: "POST",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"Content-Length":  strconv.Itoa(len(largePayload)),
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "route"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodPost,
							"http.response.status_code": http.StatusOK,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusOK,
					}.Map(),
				}},
		},
		{
			RequestPath: "/post/body-ignored",
			RoutePath:   "/post/body-ignored",
			Method:      "POST",
			WantStatus:  200,
			Body:        "client sends, server ignores, SDK doesn't read",
			Handler: func(c *echo.Context) error {
				hub := mytracelightecho.GetHubFromContext(c)
				hub.CaptureMessage("body ignored")
				return nil
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "body ignored",
				Request: &mytracelight.Request{
					URL:    "/post/body-ignored",
					Method: "POST",
					// Actual request body omitted because not read.
					Data: "",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"Content-Length":  "46",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post/body-ignored",
				Request: &mytracelight.Request{
					URL:    "/post/body-ignored",
					Method: "POST",
					// Actual request body omitted because not read.
					Data: "",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"Content-Length":  strconv.Itoa(len("client sends, server ignores, SDK doesn't read")),
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "route"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodPost,
							"http.response.status_code": http.StatusOK,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusOK,
					}.Map(),
				}},
		},
		{
			RequestPath: "/badreq",
			RoutePath:   "/badreq",
			Method:      "GET",
			WantStatus:  400,
			Handler: func(c *echo.Context) error {
				return c.JSON(http.StatusBadRequest, map[string]string{"status": "bad_request"})
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /badreq",
				Request: &mytracelight.Request{
					URL:    "/badreq",
					Method: "GET",
					Headers: map[string]string{
						"Accept-Encoding": "gzip",
						"User-Agent":      "Go-http-client/1.1",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "route"},
				Contexts: map[string]mytracelight.Context{
					"trace": mytracelight.TraceContext{
						Data: map[string]interface{}{
							"http.request.method":       http.MethodGet,
							"http.response.status_code": http.StatusBadRequest,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusInvalidArgument,
					}.Map(),
				}},
			WantEvent: nil,
		},
	}

	eventsCh := make(chan *mytracelight.Event, len(tests))
	transactionsCh := make(chan *mytracelight.Event, len(tests))

	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:          true,
		TracesSampleRate:       1.0,
		DataCollection:         &mytracelight.DataCollection{},
		TraceIgnoreStatusCodes: make([][]int, 0), // don't ignore any status codes
		BeforeSend: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			eventsCh <- event
			return event
		},
		BeforeSendTransaction: func(tx *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			transactionsCh <- tx
			return tx
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	router := echo.New()
	router.Use(mytracelightecho.New(mytracelightecho.Options{}))

	for _, tt := range tests {
		if tt.Handler == nil {
			continue // no route to register (e.g. 404 case: path /404/1 must not exist)
		}
		switch tt.Method {
		case http.MethodGet:
			router.GET(tt.RoutePath, tt.Handler)
		case http.MethodPost:
			router.POST(tt.RoutePath, tt.Handler)
		}
	}

	srv := httptest.NewServer(router)
	defer srv.Close()

	c := srv.Client()
	c.Timeout = time.Second

	var want []*mytracelight.Event
	var wantTrans []*mytracelight.Event
	var wantCodes []mytracelight.SpanStatus

	for _, tt := range tests {
		if tt.WantEvent != nil && tt.WantEvent.Request != nil {
			wantRequest := tt.WantEvent.Request
			wantRequest.URL = srv.URL + wantRequest.URL
			wantRequest.Headers["Host"] = srv.Listener.Addr().String()
			want = append(want, tt.WantEvent)
		}

		wantTransaction := tt.WantTransaction.Request
		wantTransaction.URL = srv.URL + wantTransaction.URL
		wantTransaction.Headers["Host"] = srv.Listener.Addr().String()
		wantTrans = append(wantTrans, tt.WantTransaction)
		wantCodes = append(wantCodes, mytracelight.HTTPtoSpanStatus(tt.WantStatus))

		req, err := http.NewRequest(tt.Method, srv.URL+tt.RequestPath, strings.NewReader(tt.Body))
		if err != nil {
			t.Fatal(err)
		}
		if tt.ContentType != "" {
			req.Header.Set("Content-Type", tt.ContentType)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != tt.WantStatus {
			t.Errorf("Status code = %d expected: %d", res.StatusCode, tt.WantStatus)
		}
		err = res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	if ok := mytracelight.Flush(testutils.FlushTimeout()); !ok {
		t.Fatal("mytracelight.Flush timed out")
	}
	close(eventsCh)
	var got []*mytracelight.Event
	for e := range eventsCh {
		got = append(got, e)
	}
	opts := cmp.Options{
		cmpopts.IgnoreFields(
			mytracelight.Event{},
			"Contexts", "EventID", "Platform", "Modules",
			"Release", "Sdk", "ServerName", "Tags", "Timestamp",
			"sdkMetaData",
			"serializedTags",
			"serializedContexts", "serializedBreadcrumbs",
			"serializedException", "serializedUser", "serializationSafe",
		),
		cmpopts.IgnoreFields(
			mytracelight.Request{},
			"Env",
		),
	}
	if diff := cmp.Diff(want, got, opts); diff != "" {
		t.Fatalf("Events mismatch (-want +got):\n%s", diff)
	}

	close(transactionsCh)
	var gott []*mytracelight.Event
	var statusCodes []mytracelight.SpanStatus
	for e := range transactionsCh {
		gott = append(gott, e)
		statusCodes = append(statusCodes, e.Contexts["trace"]["status"].(mytracelight.SpanStatus))
	}

	optstrans := cmp.Options{
		cmpopts.IgnoreFields(
			mytracelight.Event{},
			"EventID", "Platform", "Modules",
			"Release", "Sdk", "ServerName", "Timestamp",
			"sdkMetaData", "StartTime", "Spans",
			"serializedTags",
			"serializedContexts", "serializedBreadcrumbs",
			"serializedException", "serializedUser", "serializationSafe",
		),
		cmpopts.IgnoreFields(
			mytracelight.Request{},
			"Env",
		),
		cmpopts.IgnoreMapEntries(func(k string, _ any) bool {
			ignoredCtxEntries := []string{"span_id", "trace_id", "device", "os", "runtime"}
			for _, e := range ignoredCtxEntries {
				if k == e {
					return true
				}
			}
			return false
		}),
	}
	if diff := cmp.Diff(wantTrans, gott, optstrans); diff != "" {
		t.Fatalf("Transaction mismatch (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(wantCodes, statusCodes, cmp.Options{}); diff != "" {
		t.Fatalf("Transaction status codes mismatch (-want +got):\n%s", diff)
	}
}

func TestSetHubOnContext(t *testing.T) {
	err := mytracelight.Init(mytracelight.ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}

	hub := mytracelight.CurrentHub().Clone()
	router := echo.New()
	router.GET("/set-hub", func(c *echo.Context) error {
		mytracelightecho.SetHubOnContext(c, hub)
		retrievedHub := mytracelightecho.GetHubFromContext(c)
		if retrievedHub == nil {
			t.Error("expecting hub to be set on context")
		}
		if retrievedHub != hub {
			t.Error("expecting retrieved hub to be the same as the set hub")
		}
		return c.NoContent(http.StatusOK)
	})

	srv := httptest.NewServer(router)
	defer srv.Close()

	c := srv.Client()
	c.Timeout = time.Second

	req, err := http.NewRequest("GET", srv.URL+"/set-hub", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		t.Errorf("Status code = %d expected: %d", res.StatusCode, 200)
	}
	err = res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetSpanFromContext(t *testing.T) {
	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	})
	if err != nil {
		t.Fatal(err)
	}

	router := echo.New()
	router.GET("/no-span", func(c *echo.Context) error {
		span := mytracelightecho.GetSpanFromContext(c)
		if span != nil {
			t.Error("expecting span to be nil")
		}
		return c.NoContent(http.StatusOK)
	})
	router.GET("/with-span", func(c *echo.Context) error {
		span := mytracelightecho.GetSpanFromContext(c)
		if span == nil {
			t.Error("expecting span to not be nil")
		}
		if requestSpan := mytracelight.SpanFromContext(c.Request().Context()); requestSpan != span {
			t.Error("expecting request context to contain the middleware span")
		}
		return c.NoContent(http.StatusOK)
	}, mytracelightecho.New(mytracelightecho.Options{}))

	srv := httptest.NewServer(router)
	defer srv.Close()

	c := srv.Client()

	tests := []struct {
		RequestPath string
	}{
		{
			RequestPath: "/no-span",
		},
		{
			RequestPath: "/with-span",
		},
	}
	c.Timeout = time.Second

	for _, tt := range tests {
		req, err := http.NewRequest("GET", srv.URL+tt.RequestPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 {
			t.Errorf("Status code = %d expected: %d", res.StatusCode, 200)
		}
		err = res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}

		if ok := mytracelight.Flush(testutils.FlushTimeout()); !ok {
			t.Fatal("mytracelight.Flush timed out")
		}
	}
}

func TestUnwrapResponseError(t *testing.T) {
	ch := make(chan *mytracelight.Event, 1)
	if err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		BeforeSendTransaction: func(e *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			ch <- e
			return e
		},
	}); err != nil {
		t.Fatal(err)
	}

	router := echo.New()
	router.Use(mytracelightecho.New(mytracelightecho.Options{}))
	// ResponseWriter that does not implement Unwrap(), so echo.UnwrapResponse() returns an error.
	router.GET("/unwrap-err", func(c *echo.Context) error {
		c.SetResponse(&struct{ http.ResponseWriter }{c.Response()})
		return c.JSON(http.StatusOK, "ok")
	})

	srv := httptest.NewServer(router)
	defer srv.Close()

	res, err := srv.Client().Get(srv.URL + "/unwrap-err")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", res.StatusCode)
	}

	if !mytracelight.Flush(testutils.FlushTimeout()) {
		t.Fatal("Flush timed out")
	}
	tx := <-ch

	data := tx.Contexts["trace"]["data"].(map[string]any)
	if _, ok := data["http.response.status_code"]; ok {
		t.Errorf("when UnwrapResponse fails, expected no http.response.status_code to be set")
	}
}
