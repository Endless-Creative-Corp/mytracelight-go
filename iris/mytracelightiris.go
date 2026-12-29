package mytracelightiris

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/kataras/iris/v12"
)

// The identifier of the Iris SDK.
const (
	// sdkIdentifier is the identifier of the Iris SDK.
	sdkIdentifier = "mytracelight.go.iris"

	// valuesKey is used as a key to store the MyTraceLight Hub instance on the iris.Context.
	valuesKey = "mytracelight"

	// transactionKey is used as a key to store the MyTraceLight transaction on the iris.Context.
	transactionKey = "mytracelight_transaction"
)

type handler struct {
	repanic         bool
	waitForDelivery bool
	timeout         time.Duration
}

type Options struct {
	// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to true,
	// as iris.Default includes it's own Recovery middleware what handles http responses.
	Repanic bool
	// WaitForDelivery configures whether you want to block the request before moving forward with the response.
	// Because Iris's default Recovery handler doesn't restart the application,
	// it's safe to either skip this option or set it to false.
	WaitForDelivery bool
	// Timeout for the event delivery requests.
	Timeout time.Duration
}

// New returns a function that satisfies iris.Handler interface
// It can be used with Use() method.
func New(options Options) iris.Handler {
	if options.Timeout == 0 {
		options.Timeout = mytracelight.DefaultFlushTimeout
	}

	return (&handler{
		repanic:         options.Repanic,
		timeout:         options.Timeout,
		waitForDelivery: options.WaitForDelivery,
	}).handle
}

func (h *handler) handle(ctx iris.Context) {
	hub := mytracelight.GetHubFromContext(ctx.Request().Context())
	if hub == nil {
		hub = mytracelight.CurrentHub().Clone()
	}

	if client := hub.Client(); client != nil {
		client.SetSDKIdentifier(sdkIdentifier)
	}

	r := ctx.Request()

	options := []mytracelight.SpanOption{
		mytracelight.ContinueTrace(hub, r.Header.Get(mytracelight.MyTraceLightTraceHeader), r.Header.Get(mytracelight.MyTraceLightBaggageHeader)),
		mytracelight.WithOpName("http.server"),
		mytracelight.WithTransactionSource(mytracelight.SourceRoute),
		mytracelight.WithSpanOrigin(mytracelight.SpanOriginIris),
	}

	currentRoute := ctx.GetCurrentRoute()

	transaction := mytracelight.StartTransaction(
		mytracelight.SetHubOnContext(ctx, hub),
		fmt.Sprintf("%s %s", currentRoute.Method(), currentRoute.Path()),
		options...,
	)

	defer func() {
		transaction.SetData("http.response.status_code", ctx.GetStatusCode())
		transaction.Status = mytracelight.HTTPtoSpanStatus(ctx.GetStatusCode())
		transaction.Finish()
	}()

	transaction.SetData("http.request.method", r.Method)

	hub.Scope().SetRequest(r)
	ctx.Values().Set(valuesKey, hub)
	ctx.Values().Set(transactionKey, transaction)
	defer h.recoverWithMyTraceLight(hub, r)
	ctx.Next()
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

// GetHubFromContext retrieves attached *mytracelight.Hub instance from iris.Context.
func GetHubFromContext(ctx iris.Context) *mytracelight.Hub {
	if hub, ok := ctx.Values().Get(valuesKey).(*mytracelight.Hub); ok {
		return hub
	}
	return nil
}

// SetHubOnContext attaches a *mytracelight.Hub instance to iris.Context.
func SetHubOnContext(ctx iris.Context, hub *mytracelight.Hub) {
	ctx.Values().Set(valuesKey, hub)
}

// GetSpanFromContext retrieves attached *mytracelight.Span instance from iris.Context.
// If there is no transaction on iris.Context, it will return nil.
func GetSpanFromContext(ctx iris.Context) *mytracelight.Span {
	if span, ok := ctx.Values().Get(transactionKey).(*mytracelight.Span); ok {
		return span
	}

	return nil
}
