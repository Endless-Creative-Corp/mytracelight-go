package mytracelightfiber_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cache"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfiber "github.com/Endless-Creative-Corp/mytracelight-go/fiber"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func wantFiberTransaction(requestURL, method, body string, status int) *mytracelight.Event {
	headers := map[string]string{
		"Host":       "example.com",
		"User-Agent": "fiber",
	}
	if body != "" || method == http.MethodPost {
		headers["Content-Length"] = fmt.Sprintf("%d", len(body))
	}
	if strings.HasPrefix(body, "{") {
		headers["Content-Type"] = "application/json"
	}

	return &mytracelight.Event{
		Level:       mytracelight.LevelInfo,
		Type:        "transaction",
		Transaction: fmt.Sprintf("%s %s", method, requestURL),
		Request: &mytracelight.Request{
			URL:     "http://example.com" + requestURL,
			Method:  method,
			Data:    body,
			Headers: headers,
		},
		TransactionInfo: &mytracelight.TransactionInfo{Source: "url"},
		Contexts: map[string]mytracelight.Context{
			"trace": mytracelight.TraceContext{
				Data: map[string]interface{}{
					"http.request.method":       method,
					"http.response.status_code": status,
				},
				Op:     "http.server",
				Status: mytracelight.HTTPtoSpanStatus(status),
			}.Map(),
		},
	}
}

func TestIntegration(t *testing.T) {
	largePayload := strings.Repeat("Large", 3*1024) // 15 KB
	mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{Timeout: 3 * time.Second, WaitForDelivery: true})
	exception := errors.New("unknown error")

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, e error) error {
			hub := mytracelightfiber.GetHubFromContext(c)
			hub.CaptureException(e)
			return nil
		},
	})

	app.Use(mytracelightHandler)

	app.Get("/panic", func(_ *fiber.Ctx) error {
		panic("test")
	})
	app.Post("/post", func(c *fiber.Ctx) error {
		hub := mytracelightfiber.GetHubFromContext(c)
		hub.CaptureMessage("post: " + string(c.Body()))
		return nil
	})

	app.Get("/get", func(c *fiber.Ctx) error {
		hub := mytracelightfiber.GetHubFromContext(c)
		hub.CaptureMessage("get")
		return nil
	})

	app.Get("/get/:id", func(c *fiber.Ctx) error {
		hub := mytracelightfiber.GetHubFromContext(c)
		hub.CaptureMessage(fmt.Sprintf("get: %s", c.Params("id")))
		return nil
	})

	app.Post("/post/large", func(c *fiber.Ctx) error {
		hub := mytracelightfiber.GetHubFromContext(c)
		hub.CaptureMessage(fmt.Sprintf("post: %d KB", len(c.Body())/1024))
		return nil
	})
	app.Post("/post/body-ignored", func(c *fiber.Ctx) error {
		hub := mytracelightfiber.GetHubFromContext(c)
		hub.CaptureMessage("body ignored")
		return nil
	})
	app.Post("/post/error-handler", func(_ *fiber.Ctx) error {
		return exception
	})

	tests := []struct {
		Path            string
		Method          string
		Body            string
		ContentType     string
		WantStatus      int
		WantEvent       *mytracelight.Event
		WantTransaction *mytracelight.Event
	}{
		{
			Path:       "/panic",
			Method:     "GET",
			WantStatus: 200,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelFatal,
				Message: "test",
				Request: &mytracelight.Request{
					URL:    "http://example.com/panic",
					Method: "GET",
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fiber",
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
						"User-Agent": "fiber",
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
			WantStatus:  200,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: `post: {"safe":"value"}`,
				Request: &mytracelight.Request{
					URL:    "http://example.com/post",
					Method: "POST",
					Data:   `{"safe":"value"}`,
					Headers: map[string]string{
						"Content-Length": "16",
						"Content-Type":   "application/json",
						"Host":           "example.com",
						"User-Agent":     "fiber",
					},
				},
			},
			WantTransaction: wantFiberTransaction("/post", http.MethodPost, `{"safe":"value"}`, http.StatusOK),
		},
		{
			Path:       "/get",
			Method:     "GET",
			WantStatus: 200,

			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "get",
				Request: &mytracelight.Request{
					URL:    "http://example.com/get",
					Method: "GET",
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fiber",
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
						"User-Agent": "fiber",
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
			Path:       "/get/123",
			Method:     "GET",
			WantStatus: 200,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "get: 123",
				Request: &mytracelight.Request{
					URL:    "http://example.com/get/123",
					Method: "GET",
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fiber",
					},
				},
			},
			WantTransaction: &mytracelight.Event{
				Level:       mytracelight.LevelInfo,
				Type:        "transaction",
				Transaction: "GET /get/123",
				Request: &mytracelight.Request{
					URL:    "http://example.com/get/123",
					Method: http.MethodGet,
					Headers: map[string]string{
						"Host":       "example.com",
						"User-Agent": "fiber",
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
			Method:     "POST",
			WantStatus: 200,
			Body:       largePayload,
			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "post: 15 KB",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/large",
					Method: "POST",
					// Actual request body omitted because too large.
					Data: "",
					Headers: map[string]string{
						"Content-Length": "15360",
						"Host":           "example.com",
						"User-Agent":     "fiber",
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
						"Content-Length": "15360",
						"Host":           "example.com",
						"User-Agent":     "fiber",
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
			WantStatus:  200,
			Method:      "POST",
			Body:        `{"safe":"body ignored"}`,
			ContentType: "application/json",

			WantEvent: &mytracelight.Event{
				Level:   mytracelight.LevelInfo,
				Message: "body ignored",
				Request: &mytracelight.Request{
					URL:    "http://example.com/post/body-ignored",
					Method: "POST",
					Data:   `{"safe":"body ignored"}`,
					Headers: map[string]string{
						"Content-Length": "23",
						"Content-Type":   "application/json",
						"Host":           "example.com",
						"User-Agent":     "fiber",
					},
				},
			},
			WantTransaction: wantFiberTransaction("/post/body-ignored", http.MethodPost, `{"safe":"body ignored"}`, http.StatusOK),
		},
		{
			Path:       "/post/error-handler",
			Method:     "POST",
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
						"User-Agent":     "fiber",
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
						"User-Agent":     "fiber",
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

	var wantEvents []*mytracelight.Event
	var wantTransactions []*mytracelight.Event
	var wantCodes []mytracelight.SpanStatus
	for _, tt := range tests {
		wantEvents = append(wantEvents, tt.WantEvent)
		wantTransactions = append(wantTransactions, tt.WantTransaction)
		wantCodes = append(wantCodes, mytracelight.HTTPtoSpanStatus(tt.WantStatus))
		req, err := http.NewRequest(tt.Method, "http://example.com"+tt.Path, strings.NewReader(tt.Body))
		if err != nil {
			t.Fatal(err)
		}
		if tt.ContentType != "" {
			req.Header.Set("Content-Type", tt.ContentType)
		}
		req.Header.Set("User-Agent", "fiber")
		resp, err := app.Test(req)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("Request %q failed: %s", tt.Path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Status code = %d", resp.StatusCode)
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

	opt := cmp.Options{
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
		cmpopts.IgnoreFields(
			mytracelight.Exception{},
			"Stacktrace",
		),
	}
	if diff := cmp.Diff(wantEvents, gotEvents, opt); diff != "" {
		t.Fatalf("Events mismatch (-want +got):\n%s", diff)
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
}

func TestTransactionNameWithCacheHit(t *testing.T) {
	transactions := make(chan *mytracelight.Event, 2)
	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		BeforeSendTransaction: func(tx *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			transactions <- tx
			return tx
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Use(mytracelightfiber.New(mytracelightfiber.Options{}))
	app.Use(cache.New(cache.Config{Expiration: 30 * time.Second}))
	app.Get("/items", func(c *fiber.Ctx) error {
		c.Response().Header.Set(fiber.HeaderCacheControl, "public")
		return c.SendString("ok")
	})

	for range 2 {
		req, err := http.NewRequest(http.MethodGet, "http://example.com/items", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	for i := range 2 {
		tx := <-transactions
		if tx.Transaction != "GET /items" {
			t.Errorf("Transaction %d name = %q, want %q", i, tx.Transaction, "GET /items")
		}
	}
}

func TestHandlers(t *testing.T) {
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
			// Create a new Fiber app
			app := fiber.New()

			if tc.useMyTraceLight {
				mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{Timeout: 3 * time.Second, WaitForDelivery: true})
				app.Use(mytracelightHandler)
			}

			handler := func(ctx *fiber.Ctx) error {
				span := mytracelightfiber.GetSpanFromContext(ctx)
				if tc.useMyTraceLight && span == nil {
					t.Error("expecting span not to be nil")
				}
				if !tc.useMyTraceLight && span != nil {
					t.Error("expecting span to be nil")
				}
				return nil
			}

			app.Get("/hello", handler)
			req, err := http.NewRequest(http.MethodGet, "http://example.com/hello", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("User-Agent", "fiber")

			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("Request failed: %s", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("Expected status code %d, got %d", http.StatusOK, resp.StatusCode)
			}
		})
	}
}

func TestSetHubOnContext(t *testing.T) {
	app := fiber.New()
	hub := mytracelight.NewHub(mytracelight.CurrentHub().Client(), mytracelight.NewScope())

	app.Get("/test", func(c *fiber.Ctx) error {
		mytracelightfiber.SetHubOnContext(c, hub)
		retrievedHub := mytracelightfiber.GetHubFromContext(c)
		if retrievedHub == nil {
			t.Fatal("expected hub to be set on context, but got nil")
		}
		if !reflect.DeepEqual(hub, retrievedHub) {
			t.Fatalf("expected hub to be %v, but got %v", hub, retrievedHub)
		}
		return nil
	})

	req, err := http.NewRequest(http.MethodGet, "http://example.com/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "fiber")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Request failed: %s", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Expected status code %d, got %d", http.StatusOK, resp.StatusCode)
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

	app := fiber.New()
	app.Use(mytracelightfiber.New(mytracelightfiber.Options{Timeout: 3 * time.Second, WaitForDelivery: true}))

	app.Get("/*", func(c *fiber.Ctx) error {
		return c.SendString("OK")
	})

	req := &http.Request{
		Method: "GET",
		URL:    &url.URL{Scheme: "http", Host: "localhost", Path: "/%zz"},
		Header: make(http.Header),
		Host:   "localhost",
	}
	req.Header.Set("User-Agent", "fiber")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200, got %d", resp.StatusCode)
	}
}
