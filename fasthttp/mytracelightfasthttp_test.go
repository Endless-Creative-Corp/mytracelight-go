package mytracelightfasthttp_test

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfasthttp "github.com/Endless-Creative-Corp/mytracelight-go/fasthttp"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttputil"
)

func TestIntegration(t *testing.T) {
	largePayload := strings.Repeat("Large", 3*1024) // 15 KB

	exception := errors.New("unknown error")

	tests := []struct {
		Path            string
		Method          string
		Body            string
		ContentType     string
		WantStatus      int
		Handler         fasthttp.RequestHandler
		WantEvent       *mytracelight.Event
		WantTransaction *mytracelight.Event
	}{
		{
			Path: "/panic",
			Handler: func(*fasthttp.RequestCtx) {
				panic("test")
			},
			WantStatus: 200,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelFatal,
				Message: "test",
				Request: &mytracelight.Request{
					URL:    "http://example.com/panic",
					Method: http.MethodGet,
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fasthttp",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /panic",
				Request: &mytracelight.Request{
					URL:    "http://example.com/panic",
					Method: http.MethodGet,
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fasthttp",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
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
			Path:        "/post",
			Method:      http.MethodPost,
			WantStatus:  200,
			Body:        `{"safe":"value"}`,
			ContentType: "application/json",
			Handler: func(ctx *fasthttp.RequestCtx) {
				hub := mytracelightfasthttp.GetHubFromContext(ctx)
				hub.CaptureMessage("post: " + string(ctx.Request.Body()))
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: `post: {"safe":"value"}`,
				Request: &mytracelight.Request{
					URL:    "http://example.com/post",
					Method: http.MethodPost,
					Data:   `{"safe":"value"}`,
					Headers: map[string]string{
						"Content-Type": "application/json",
						"Host":         "example.com",
						"User-Agent":   "fasthttp",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post",
					Method: http.MethodPost,
					Data:   `{"safe":"value"}`,
					Headers: map[string]string{
						"Content-Type": "application/json",
						"Host":         "example.com",
						"User-Agent":   "fasthttp",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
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
		},
		{
			Path: "/get",
			Handler: func(ctx *fasthttp.RequestCtx) {
				hub := mytracelightfasthttp.GetHubFromContext(ctx)
				hub.CaptureMessage(http.MethodGet)
			},
			WantStatus: 200,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: http.MethodGet,
				Request: &mytracelight.Request{
					URL:    "http://example.com/get",
					Method: http.MethodGet,
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fasthttp",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /get",
				Request: &mytracelight.Request{
					URL:    "http://example.com/get",
					Method: http.MethodGet,
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fasthttp",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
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
			Path:       "/post/large",
			Method:     http.MethodPost,
			Body:       largePayload,
			WantStatus: 200,
			Handler: func(ctx *fasthttp.RequestCtx) {
				hub := mytracelightfasthttp.GetHubFromContext(ctx)
				hub.CaptureMessage(fmt.Sprintf("post: %d KB", len(ctx.Request.Body())/1024))
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "post: 15 KB",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/large",
					Method: http.MethodPost,
					// Actual request body omitted because too large.
					Data: "",
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fasthttp",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post/large",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/large",
					Method: http.MethodPost,
					Data:   "",
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fasthttp",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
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
		},
		{
			Path:        "/post/body-ignored",
			Method:      http.MethodPost,
			Body:        `{"safe":"body ignored"}`,
			ContentType: "application/json",
			WantStatus:  200,
			Handler: func(ctx *fasthttp.RequestCtx) {
				hub := mytracelightfasthttp.GetHubFromContext(ctx)
				hub.CaptureMessage("body ignored")
			},
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "body ignored",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/body-ignored",
					Method: http.MethodPost,
					// Actual request body included because fasthttp always
					// reads full request body.
					Data: `{"safe":"body ignored"}`,
					Headers: map[string]string{
						"Content-Type": "application/json",
						"Host":         "example.com",
						"User-Agent":   "fasthttp",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post/body-ignored",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/body-ignored",
					Method: http.MethodPost,
					Data:   `{"safe":"body ignored"}`,
					Headers: map[string]string{
						"Content-Type": "application/json",
						"Host":         "example.com",
						"User-Agent":   "fasthttp",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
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
		},
		{
			Path:   "/post/error-handler",
			Method: "POST",
			Handler: func(ctx *fasthttp.RequestCtx) {
				hub := mytracelightfasthttp.GetHubFromContext(ctx)
				hub.CaptureException(exception)
			},
			WantStatus: 200,
			WantEvent: &mytracelight.Event{
				Level: mytracelight.LevelError,
				Exception: []mytracelight.Exception{
					{
						Value: exception.Error(),
						Type:  reflect.TypeOf(exception).String(),
					},
				},
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/error-handler",
					Method: "POST",
					Headers: map[string]string{
						"Content-Length": "0",
						"Host":           "example.com",
						"User-Agent":     "fasthttp",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "POST /post/error-handler",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/error-handler",
					Method: http.MethodPost,
					Headers: map[string]string{
						"Host":           "example.com",
						"User-Agent":     "fasthttp",
						"Content-Length": "0",
					},
				},
				TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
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

	mytracelightHandler := mytracelightfasthttp.New(mytracelightfasthttp.Options{})
	ln := fasthttputil.NewInmemoryListener()
	handler := func(ctx *fasthttp.RequestCtx) {
		for _, tt := range tests {
			if string(ctx.Path()) == tt.Path {
				tt.Handler(ctx)
				return
			}
		}
		t.Errorf("Unhandled request: %#v", ctx)
	}
	done := make(chan struct{})
	go func() {
		if err := fasthttp.Serve(ln, mytracelightHandler.Handle(handler)); err != nil {
			t.Errorf("error in Serve: %s", err)
		}
		close(done)
	}()

	c := &fasthttp.Client{
		Dial: func(_ string) (net.Conn, error) {
			return ln.Dial()
		},
		ReadTimeout:  time.Second,
		WriteTimeout: time.Second,
	}

	var wantEvents []*mytracelight.Event
	var wantTransactions []*mytracelight.Event
	var wantCodes []mytracelight.SpanStatus
	for _, tt := range tests {
		wantEvents = append(wantEvents, tt.WantEvent)
		wantTransactions = append(wantTransactions, tt.WantTransaction)
		wantCodes = append(wantCodes, mytracelight.HTTPtoSpanStatus(tt.WantStatus))
		req, res := fasthttp.AcquireRequest(), fasthttp.AcquireResponse()
		req.SetHost("example.com")
		req.URI().SetPath(tt.Path)
		req.Header.SetMethod(tt.Method)
		req.SetBodyString(tt.Body)
		if tt.ContentType != "" {
			req.Header.SetContentType(tt.ContentType)
		}
		if err := c.Do(req, res); err != nil {
			t.Fatalf("Request %q failed: %s", tt.Path, err)
		}
		if res.StatusCode() != http.StatusOK {
			t.Errorf("Status code = %d", res.StatusCode())
		}
	}

	if ok := mytracelight.Flush(testutils.FlushTimeout()); !ok {
		t.Fatal("mytracelight.Flush timed out")
	}

	close(eventsCh)
	var gotEvents []*mytracelight.Event
	for e := range eventsCh {
		gotEvents = append(gotEvents, e)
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
			mytracelight.Exception{},
			"Stacktrace",
		),
		cmpopts.IgnoreMapEntries(func(k string, _ string) bool {
			// fasthttp changed Content-Length behavior in
			// https://github.com/valyala/fasthttp/commit/097fa05a697fc638624a14ab294f1336da9c29b0.
			// fasthttp changed Content-Type behavior in
			// https://github.com/valyala/fasthttp/commit/ffa0cabed8199819e372ebd2c739998914150ff2.
			// Since the specific values of those headers are not
			// important from the perspective of mytracelight-go, we
			// ignore them.
			return k == "Content-Length" || k == "Content-Type"
		}),
	}
	if diff := cmp.Diff(wantEvents, gotEvents, opts); diff != "" {
		t.Fatalf("Events mismatch (-want +gotEvents):\n%s", diff)
	}

	close(transactionsCh)
	var gotTransactions []*mytracelight.Event
	var gotCodes []mytracelight.SpanStatus

	for e := range transactionsCh {
		gotTransactions = append(gotTransactions, e)
		gotCodes = append(gotCodes, e.Contexts["trace"]["status"].(mytracelight.SpanStatus))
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
		cmpopts.IgnoreFields(
			mytracelight.Exception{},
			"Stacktrace",
		),
		cmpopts.IgnoreMapEntries(func(k string, _ string) bool {
			// fasthttp changed Content-Length behavior in
			// https://github.com/valyala/fasthttp/commit/097fa05a697fc638624a14ab294f1336da9c29b0.
			// fasthttp changed Content-Type behavior in
			// https://github.com/valyala/fasthttp/commit/ffa0cabed8199819e372ebd2c739998914150ff2.
			// Since the specific values of those headers are not
			// important from the perspective of mytracelight-go, we
			// ignore them.
			return k == "Content-Length" || k == "Content-Type"
		}),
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
	if diff := cmp.Diff(wantTransactions, gotTransactions, optstrans); diff != "" {
		t.Fatalf("Transactions mismatch (-want +gotEvents):\n%s", diff)
	}

	if diff := cmp.Diff(wantCodes, gotCodes, cmp.Options{}); diff != "" {
		t.Fatalf("Transaction status codes mismatch (-want +got):\n%s", diff)
	}

	ln.Close()
	<-done
}

func TestGetTransactionFromContext(t *testing.T) {
	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := map[string]struct {
		useMyTraceLight bool
	}{
		"With Transaction":    {useMyTraceLight: true},
		"Without Transaction": {useMyTraceLight: false},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ln := fasthttputil.NewInmemoryListener()
			defer ln.Close()

			handler := func(ctx *fasthttp.RequestCtx) {
				span := mytracelightfasthttp.GetSpanFromContext(ctx)
				if tc.useMyTraceLight && span == nil {
					t.Error("expecting span not to be nil")
				}
				if !tc.useMyTraceLight && span != nil {
					t.Error("expecting span to be nil")
				}
				ctx.SetStatusCode(200)
			}

			var finalHandler fasthttp.RequestHandler
			if tc.useMyTraceLight {
				mytracelightHandler := mytracelightfasthttp.New(mytracelightfasthttp.Options{})
				finalHandler = mytracelightHandler.Handle(handler)
			} else {
				finalHandler = handler
			}

			done := make(chan struct{})
			go func() {
				if err := fasthttp.Serve(ln, finalHandler); err != nil {
					t.Errorf("error in Serve: %s", err)
				}
				close(done)
			}()

			c := &fasthttp.Client{
				Dial: func(_ string) (net.Conn, error) {
					return ln.Dial()
				},
				ReadTimeout:  time.Second,
				WriteTimeout: time.Second,
			}

			req, res := fasthttp.AcquireRequest(), fasthttp.AcquireResponse()
			req.SetHost("example.com")
			req.URI().SetPath("/")
			req.Header.SetMethod(http.MethodGet)

			if err := c.Do(req, res); err != nil {
				t.Fatalf("Request failed: %s", err)
			}
			if res.StatusCode() != http.StatusOK {
				t.Errorf("Status code = %d", res.StatusCode())
			}

			// Cleanup
			fasthttp.ReleaseRequest(req)
			fasthttp.ReleaseResponse(res)

			ln.Close()
			<-done
		})
	}
}

func TestSetHubOnContext(t *testing.T) {
	hub := mytracelight.NewHub(mytracelight.CurrentHub().Client(), mytracelight.NewScope())
	ctx := &fasthttp.RequestCtx{}

	mytracelightfasthttp.SetHubOnContext(ctx, hub)

	retrievedHub := mytracelightfasthttp.GetHubFromContext(ctx)
	if retrievedHub == nil {
		t.Fatal("expected hub to be set on context, but got nil")
	}

	if !reflect.DeepEqual(hub, retrievedHub) {
		t.Fatalf("expected hub to be %v, but got %v", hub, retrievedHub)
	}
}

// TestMalformedURLNoPanic verifies that malformed URLs don't cause panics
// when tracing is enabled.
func TestMalformedURLNoPanic(t *testing.T) {
	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	})
	if err != nil {
		t.Fatal(err)
	}

	mytracelightHandler := mytracelightfasthttp.New(mytracelightfasthttp.Options{})

	handler := mytracelightHandler.Handle(func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(fasthttp.StatusOK)
		ctx.SetBodyString("OK")
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.SetRequestURI("http://localhost/%zz")
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetHost("localhost")
	ctx.Request.Header.Set("User-Agent", "fasthttp")

	handler(ctx)

	// Should complete successfully without panic
	if ctx.Response.StatusCode() != fasthttp.StatusOK {
		t.Errorf("Expected 200, got %d", ctx.Response.StatusCode())
	}
}
