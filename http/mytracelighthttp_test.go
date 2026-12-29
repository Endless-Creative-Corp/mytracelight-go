package mytracelighthttp_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelighthttp "github.com/Endless-Creative-Corp/mytracelight-go/http"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestIntegration(t *testing.T) {
	largePayload := strings.Repeat("Large", 3*1024) // 15 KB

	tests := []struct {
		Path        string
		Method      string
		Body        string
		ContentType string
		Handler     http.Handler

		WantStatus      int
		WantEvent       *mytracelight.Event
		WantTransaction *mytracelight.Event
	}{
		{
			Path: "/panic",
			Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				panic("test")
			}),

			WantStatus: http.StatusOK,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelFatal,
				Message: "test",
				Request: &mytracelight.Request{
					URL:    "/panic",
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
				Transaction: "GET /panic",
				Request: &mytracelight.Request{
					URL:    "/panic",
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
			Method:      "POST",
			Body:        `{"safe":"value"}`,
			ContentType: "application/json",
			Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				hub := mytracelight.GetHubFromContext(r.Context())
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				hub.CaptureMessage("post: " + string(body))
			}),

			WantStatus: http.StatusOK,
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
				Transaction: "POST /post",
				Type:        "transaction",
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
			Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				hub := mytracelight.GetHubFromContext(r.Context())
				hub.CaptureMessage("get")
			}),

			WantStatus: http.StatusOK,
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
				Transaction: "GET /get",
				Type:        "transaction",
				Request: &mytracelight.Request{
					URL:    "/get",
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
							"http.response.status_code": http.StatusOK,
						},
						Op:     "http.server",
						Status: mytracelight.SpanStatusOK,
					}.Map(),
				},
			},
		},
		{
			Path:   "/post/large",
			Method: "POST",
			Body:   largePayload,
			Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				hub := mytracelight.GetHubFromContext(r.Context())
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				hub.CaptureMessage(fmt.Sprintf("post: %d KB", len(body)/1024))
			}),

			WantStatus: http.StatusOK,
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
				Transaction: "POST /post/large",
				Type:        "transaction",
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
			Path:   "/post/body-ignored",
			Method: "POST",
			Body:   "client sends, server ignores, SDK doesn't read",
			Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				hub := mytracelight.GetHubFromContext(r.Context())
				hub.CaptureMessage("body ignored")
			}),

			WantStatus: http.StatusOK,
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
				Transaction: "POST /post/body-ignored",
				Type:        "transaction",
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
				}},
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

	mytracelightHandler := mytracelighthttp.New(mytracelighthttp.Options{})
	handler := func(w http.ResponseWriter, r *http.Request) {
		for _, tt := range tests {
			if r.URL.Path == tt.Path {
				tt.Handler.ServeHTTP(w, r)
				return
			}
		}
		t.Errorf("Unhandled request: %#v", r)
	}
	srv := httptest.NewServer(mytracelightHandler.HandleFunc(handler))
	defer srv.Close()

	c := srv.Client()
	c.Timeout = time.Second

	var want []*mytracelight.Event
	var wantTrans []*mytracelight.Event
	var wantCodes []mytracelight.SpanStatus

	for _, tt := range tests {
		wantRequest := tt.WantEvent.Request
		wantRequest.URL = srv.URL + wantRequest.URL
		wantRequest.Headers["Host"] = srv.Listener.Addr().String()
		want = append(want, tt.WantEvent)

		wantTransaction := tt.WantTransaction.Request
		wantTransaction.URL = srv.URL + wantTransaction.URL
		wantTransaction.Headers["Host"] = srv.Listener.Addr().String()
		wantTrans = append(wantTrans, tt.WantTransaction)
		wantCodes = append(wantCodes, mytracelight.HTTPtoSpanStatus(tt.WantStatus))

		req, err := http.NewRequest(tt.Method, srv.URL+tt.Path, strings.NewReader(tt.Body))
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
		if res.StatusCode != http.StatusOK {
			t.Errorf("Status code = %d", res.StatusCode)
		}
		res.Body.Close()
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
		),
		cmpopts.IgnoreFields(mytracelight.Event{}, "sdkMetaData", "serializedTags", "serializedContexts", "serializedBreadcrumbs", "serializedException", "serializedUser", "serializationSafe"),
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
			"StartTime", "Spans",
		),
		cmpopts.IgnoreFields(mytracelight.Event{}, "sdkMetaData", "serializedTags", "serializedContexts", "serializedBreadcrumbs", "serializedException", "serializedUser", "serializationSafe"),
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
