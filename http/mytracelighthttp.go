// Package mytracelighthttp provides MyTraceLight integration for servers based on the
// net/http package.
package mytracelighthttp

import (
	"context"
	"net/http"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/httputils"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/traceutils"
)

// The identifier of the HTTP SDK.
const sdkIdentifier = "mytracelight.go.http"

// A Handler is an HTTP middleware factory that provides integration with
// MyTraceLight.
type Handler struct {
	repanic         bool
	waitForDelivery bool
	timeout         time.Duration
}

// Options configure a Handler.
type Options struct {
	// Repanic configures whether to panic again after recovering from a panic.
	// Use this option if you have other panic handlers or want the default
	// behavior from Go's http package, as documented in
	// https://golang.org/pkg/net/http/#Handler.
	Repanic bool
	// WaitForDelivery indicates, in case of a panic, whether to block the
	// current goroutine and wait until the panic event has been reported to
	// MyTraceLight before repanicking or resuming normal execution.
	//
	// This option is normally not needed. Unless you need different behaviors
	// for different HTTP handlers, configure the SDK to use the
	// HTTPSyncTransport instead.
	//
	// Waiting (or using HTTPSyncTransport) is useful when the web server runs
	// in an environment that interrupts execution at the end of a request flow,
	// like modern serverless platforms.
	WaitForDelivery bool
	// Timeout for the delivery of panic events. Defaults to 2s. Only relevant
	// when WaitForDelivery is true.
	//
	// If the timeout is reached, the current goroutine is no longer blocked
	// waiting, but the delivery is not canceled.
	Timeout time.Duration
}

// New returns a new Handler. Use the Handle and HandleFunc methods to wrap
// existing HTTP handlers.
func New(options Options) *Handler {
	if options.Timeout == 0 {
		options.Timeout = mytracelight.DefaultFlushTimeout
	}

	return &Handler{
		repanic:         options.Repanic,
		timeout:         options.Timeout,
		waitForDelivery: options.WaitForDelivery,
	}
}

// Handle works as a middleware that wraps an existing http.Handler. A wrapped
// handler will recover from and report panics to MyTraceLight, and provide access to
// a request-specific hub to report messages and errors.
func (h *Handler) Handle(handler http.Handler) http.Handler {
	return h.handle(handler)
}

// HandleFunc is like Handle, but with a handler function parameter for cases
// where that is convenient. In particular, use it to wrap a handler function
// literal.
//
//	http.Handle(pattern, h.HandleFunc(func (w http.ResponseWriter, r *http.Request) {
//	    // handler code here
//	}))
func (h *Handler) HandleFunc(handler http.HandlerFunc) http.HandlerFunc {
	return h.handle(handler)
}

func (h *Handler) handle(handler http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		hub := mytracelight.GetHubFromContext(r.Context())
		if hub == nil {
			hub = mytracelight.CurrentHub().Clone()
			ctx = mytracelight.SetHubOnContext(ctx, hub)
		}

		if client := hub.Client(); client != nil {
			client.SetSDKIdentifier(sdkIdentifier)
		}

		options := []mytracelight.SpanOption{
			mytracelight.ContinueTrace(hub, r.Header.Get(mytracelight.MyTraceLightTraceHeader), r.Header.Get(mytracelight.MyTraceLightBaggageHeader)),
			mytracelight.WithOpName("http.server"),
			mytracelight.WithTransactionSource(mytracelight.SourceURL),
			mytracelight.WithSpanOrigin(mytracelight.SpanOriginStdLib),
		}

		transaction := mytracelight.StartTransaction(ctx,
			traceutils.GetHTTPSpanName(r),
			options...,
		)
		transaction.SetData("http.request.method", r.Method)

		rw := httputils.NewWrapResponseWriter(w, r.ProtoMajor)

		defer func() {
			// r.Pattern is populated by ServeMux after routing, so we
			// read it here in the defer after the handler has run.
			if r.Pattern != "" {
				transaction.Name = traceutils.GetHTTPSpanName(r)
				transaction.Source = mytracelight.SourceRoute
			}
			status := rw.Status()
			transaction.Status = mytracelight.HTTPtoSpanStatus(status)
			transaction.SetData("http.response.status_code", status)
			transaction.Finish()
		}()

		hub.Scope().SetRequest(r)
		r = r.WithContext(transaction.Context())
		defer h.recoverWithMyTraceLight(hub, r)

		handler.ServeHTTP(rw, r)
	}
}

func (h *Handler) recoverWithMyTraceLight(hub *mytracelight.Hub, r *http.Request) {
	if err := recover(); err != nil {
		eventID := hub.RecoverWithContext(
			context.WithValue(r.Context(), mytracelight.RequestContextKey, r),
			err,
		)
		if eventID != nil && h.waitForDelivery {
			hub.Flush(h.timeout)
		}
		if h.repanic {
			panic(err)
		}
	}
}
