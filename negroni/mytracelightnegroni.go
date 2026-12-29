package mytracelightnegroni

import (
	"context"
	"net/http"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/httputils"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/traceutils"
	"github.com/urfave/negroni/v3"
)

// The identifier of the Negroni SDK.
const sdkIdentifier = "mytracelight.go.negroni"

type handler struct {
	repanic         bool
	waitForDelivery bool
	timeout         time.Duration
}

type Options struct {
	// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to true,
	// as negroni.Classic includes it's own Recovery middleware that handles http responses.
	Repanic bool
	// WaitForDelivery configures whether you want to block the request before moving forward with the response.
	// Because Negroni's default Recovery handler doesn't restart the application,
	// it's safe to either skip this option or set it to false.
	WaitForDelivery bool
	// Timeout for the event delivery requests.
	Timeout time.Duration
}

// New returns a handler struct which satisfies Negroni's middleware interface
// It can be used with New(), Use() or With() methods.
func New(options Options) negroni.Handler {
	if options.Timeout == 0 {
		options.Timeout = mytracelight.DefaultFlushTimeout
	}

	return &handler{
		repanic:         options.Repanic,
		timeout:         options.Timeout,
		waitForDelivery: options.WaitForDelivery,
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	hub := mytracelight.GetHubFromContext(r.Context())
	if hub == nil {
		hub = mytracelight.CurrentHub().Clone()
	}

	if client := hub.Client(); client != nil {
		client.SetSDKIdentifier(sdkIdentifier)
	}

	options := []mytracelight.SpanOption{
		mytracelight.ContinueTrace(hub, r.Header.Get(mytracelight.MyTraceLightTraceHeader), r.Header.Get(mytracelight.MyTraceLightBaggageHeader)),
		mytracelight.WithOpName("http.server"),
		mytracelight.WithTransactionSource(mytracelight.SourceURL),
		mytracelight.WithSpanOrigin(mytracelight.SpanOriginNegroni),
	}

	transaction := mytracelight.StartTransaction(
		mytracelight.SetHubOnContext(r.Context(), hub),
		traceutils.GetHTTPSpanName(r),
		options...,
	)

	transaction.SetData("http.request.method", r.Method)
	rw := httputils.NewWrapResponseWriter(w, r.ProtoMajor)

	defer func() {
		status := rw.Status()
		transaction.Status = mytracelight.HTTPtoSpanStatus(status)
		transaction.SetData("http.response.status_code", status)
		transaction.Finish()
	}()

	hub.Scope().SetRequest(r)
	r = r.WithContext(transaction.Context())
	defer h.recoverWithMyTraceLight(hub, r)

	next(rw, r.WithContext(r.Context()))
}

func (h *handler) recoverWithMyTraceLight(hub *mytracelight.Hub, r *http.Request) {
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

// PanicHandlerFunc can be used for Negroni's default Recovery middleware option called PanicHandlerFunc,
// which let you "plug-in" to its own handler.
func PanicHandlerFunc(info *negroni.PanicInformation) {
	hub := mytracelight.CurrentHub().Clone()
	hub.WithScope(func(scope *mytracelight.Scope) {
		scope.SetRequest(info.Request)
		hub.RecoverWithContext(
			context.WithValue(context.Background(), mytracelight.RequestContextKey, info.Request),
			info.RecoveredPanic,
		)
	})
}
