package mytracelightiris_test

import (
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	mytracelightiris "github.com/Endless-Creative-Corp/mytracelight-go/iris"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/httptest"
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
		Handler     iris.Handler

		WantEvent       *mytracelight.Event
		WantTransaction *mytracelight.Event
	}{
		{
			RequestPath: "/panic/1",
			RoutePath:   "/panic/{id}",
			Method:      "GET",
			WantStatus:  200,
			Handler: func(_ iris.Context) {
				panic("test")
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /panic/{id}",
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
		},
		// FIXME: Iris does not accept nil handler, therefore this 404 test case will be invalid.
		// {
		// 	RequestPath: "/404/1",
		// 	RoutePath:   "",
		// 	Method:      "GET",
		// 	WantStatus:  404,
		// 	Handler:     nil,
		// 	WantTransaction: &mytracelight.Event{
		// 		Level:       mytracelight.LevelInfo,
		// 		Type:        "transaction",
		// 		Transaction: "GET /404/1",
		// 		Request: &mytracelight.Request{
		// 			URL:    "/404/1",
		// 			Method: "GET",
		// 			Headers: map[string]string{
		// 				"Accept-Encoding": "gzip",
		// 				"User-Agent":      "Go-http-client/1.1",
		// 			},
		// 		},
		// 		TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
		// 		Extra:           map[string]interface{}{"http.request.method": string("GET")},
		// 	},
		// 	WantEvent: nil,
		// },
		{
			RequestPath: "/post",
			RoutePath:   "/post",
			Method:      "POST",
			WantStatus:  200,
			Body:        `{"safe":"value"}`,
			ContentType: "application/json",
			Handler: func(ctx iris.Context) {
				hub := mytracelightiris.GetHubFromContext(ctx)
				body, err := io.ReadAll(ctx.Request().Body)
				if err != nil {
					t.Error(err)
				}
				hub.CaptureMessage("post: " + string(body))
				ctx.StatusCode(http.StatusOK)
				_ = ctx.JSON(map[string]any{"status": "ok"})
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
				},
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
		},
		{
			RequestPath: "/get",
			RoutePath:   "/get",
			Method:      "GET",
			WantStatus:  200,
			Handler: func(ctx iris.Context) {
				hub := mytracelightiris.GetHubFromContext(ctx)
				hub.CaptureMessage("get")
				ctx.StatusCode(http.StatusOK)
				_ = ctx.JSON(map[string]any{"status": "get"})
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
				},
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
		},
		{
			RequestPath: "/post/large",
			RoutePath:   "/post/large",
			Method:      "POST",
			WantStatus:  200,
			Body:        largePayload,
			Handler: func(ctx iris.Context) {
				hub := mytracelightiris.GetHubFromContext(ctx)
				body, err := io.ReadAll(ctx.Request().Body)
				if err != nil {
					t.Error(err)
				}
				hub.CaptureMessage(fmt.Sprintf("post: %d KB", len(body)/1024))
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
				},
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
		},
		{
			RequestPath: "/post/body-ignored",
			RoutePath:   "/post/body-ignored",
			Method:      "POST",
			WantStatus:  200,
			Body:        "client sends, server ignores, SDK doesn't read",
			Handler: func(ctx iris.Context) {
				hub := mytracelightiris.GetHubFromContext(ctx)
				hub.CaptureMessage("body ignored")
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
				},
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
		},
		{
			RequestPath: "/badreq",
			RoutePath:   "/badreq",
			Method:      "GET",
			WantStatus:  400,
			Handler: func(ctx iris.Context) {
				ctx.StatusCode(http.StatusBadRequest)
				_ = ctx.JSON(map[string]any{"status": "bad_request"})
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
				},
			},
			WantEvent: nil,
		},
	}

	eventsCh := make(chan *mytracelight.Event, len(tests))
	transactionsCh := make(chan *mytracelight.Event, len(tests))
	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		DataCollection:   &mytracelight.DataCollection{},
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

	router := iris.New()
	router.Use(mytracelightiris.New(mytracelightiris.Options{}))

	for _, tt := range tests {
		if tt.Handler == nil {
			t.Logf("Handler is nil for %s %s", tt.Method, tt.RequestPath)
			continue
		}

		router.Handle(tt.Method, tt.RoutePath, tt.Handler)
	}

	srv := httptest.New(t, router, httptest.URL("http://example.com"))

	var want []*mytracelight.Event
	var wanttrans []*mytracelight.Event
	var wantCodes []mytracelight.SpanStatus
	for _, tt := range tests {
		if tt.WantEvent != nil && tt.WantEvent.Request != nil {
			wantRequest := tt.WantEvent.Request
			wantRequest.URL = "http://example.com" + wantRequest.URL
			wantRequest.Headers["Host"] = "example.com"
			want = append(want, tt.WantEvent)
		}
		wantTransaction := tt.WantTransaction.Request
		wantTransaction.URL = "http://example.com" + wantTransaction.URL
		wantTransaction.Headers["Host"] = "example.com"
		wanttrans = append(wanttrans, tt.WantTransaction)
		wantCodes = append(wantCodes, mytracelight.HTTPtoSpanStatus(tt.WantStatus))

		reqHeaders := map[string]string{
			"Accept-Encoding": "gzip",
			"User-Agent":      "Go-http-client/1.1",
		}

		if len(tt.Body) > 0 {
			reqHeaders["Content-Length"] = strconv.Itoa(len(tt.Body))
		}
		if tt.ContentType != "" {
			reqHeaders["Content-Type"] = tt.ContentType
		}

		res := srv.Request(tt.Method, tt.RequestPath).
			WithBytes([]byte(tt.Body)).
			WithHeaders(reqHeaders).
			Expect()

		res.Status(tt.WantStatus)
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
	if diff := cmp.Diff(wanttrans, gott, optstrans); diff != "" {
		t.Fatalf("Transaction mismatch (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(wantCodes, statusCodes, cmp.Options{}); diff != "" {
		t.Fatalf("Transaction status codes mismatch (-want +got):\n%s", diff)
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

	router := iris.New()
	router.Get("/no-span", func(ctx iris.Context) {
		span := mytracelightiris.GetSpanFromContext(ctx)
		if span != nil {
			t.Error("expecting span to be nil")
		}

		ctx.StatusCode(http.StatusOK)
	})
	router.Use(mytracelightiris.New(mytracelightiris.Options{}))
	router.Get("/with-span", func(ctx iris.Context) {
		span := mytracelightiris.GetSpanFromContext(ctx)
		if span == nil {
			t.Error("expecting span to be not nil")
		}

		ctx.StatusCode(http.StatusOK)
	})

	tests := []struct{ RequestPath string }{
		{RequestPath: "/no-span"},
		{RequestPath: "/with-span"},
	}

	srv := httptest.New(t, router)

	for _, tt := range tests {
		res := srv.Request(http.MethodGet, tt.RequestPath).Expect()

		res.Status(http.StatusOK)

		if ok := mytracelight.Flush(testutils.FlushTimeout()); !ok {
			t.Fatal("mytracelight.Flush timed out")
		}
	}
}

func TestSetHubOnContext(t *testing.T) {
	app := iris.New()

	app.Get("/with-hub", func(ctx iris.Context) {
		hub := mytracelight.CurrentHub().Clone()
		mytracelightiris.SetHubOnContext(ctx, hub)

		newHub := mytracelightiris.GetHubFromContext(ctx)
		if newHub == nil {
			t.Error("expecting hub to be not nil")
		}

		if !reflect.DeepEqual(hub, newHub) {
			t.Error("expecting hub to be the same")
		}

		ctx.StatusCode(http.StatusOK)
	})

	srv := httptest.New(t, app)

	res := srv.Request(http.MethodGet, "/with-hub").Expect()

	res.Status(http.StatusOK)
}
