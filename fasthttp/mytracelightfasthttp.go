package mytracelightfasthttp

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/debuglog"
	"github.com/valyala/fasthttp"
)

const (
	// sdkIdentifier is the identifier of the FastHTTP SDK.
	sdkIdentifier = "mytracelight.go.fasthttp"

	// valuesKey is used as a key to store the MyTraceLight Hub instance on the  fasthttp.RequestCtx.
	valuesKey = "mytracelight"

	// transactionKey is used as a key to store the MyTraceLight transaction on the fasthttp.RequestCtx.
	transactionKey = "mytracelight_transaction"
)

type Handler struct {
	repanic         bool
	waitForDelivery bool
	timeout         time.Duration
}

type Options struct {
	// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to false,
	// as fasthttp doesn't include it's own Recovery handler.
	Repanic bool
	// WaitForDelivery configures whether you want to block the request before moving forward with the response.
	// Because fasthttp doesn't include it's own Recovery handler, it will restart the application,
	// and event won't be delivered otherwise.
	WaitForDelivery bool
	// Timeout for the event delivery requests.
	Timeout time.Duration
}

// New returns a struct that provides Handle method
// that satisfy fasthttp.RequestHandler interface.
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

// Handle wraps fasthttp.RequestHandler and recovers from caught panics.
func (h *Handler) Handle(handler fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		hub := GetHubFromContext(ctx)
		if hub == nil {
			hub = mytracelight.CurrentHub().Clone()
		}

		if client := hub.Client(); client != nil {
			client.SetSDKIdentifier(sdkIdentifier)
		}

		r := convert(ctx)

		options := []mytracelight.SpanOption{
			mytracelight.ContinueTrace(hub, r.Header.Get(mytracelight.MyTraceLightTraceHeader), r.Header.Get(mytracelight.MyTraceLightBaggageHeader)),
			mytracelight.WithOpName("http.server"),
			mytracelight.WithTransactionSource(mytracelight.SourceURL),
			mytracelight.WithSpanOrigin(mytracelight.SpanOriginFastHTTP),
		}

		transaction := mytracelight.StartTransaction(
			mytracelight.SetHubOnContext(ctx, hub),
			fmt.Sprintf("%s %s", r.Method, string(ctx.Path())),
			options...,
		)
		defer func() {
			status := ctx.Response.StatusCode()
			transaction.Status = mytracelight.HTTPtoSpanStatus(status)
			transaction.SetData("http.response.status_code", status)
			transaction.Finish()
		}()

		transaction.SetData("http.request.method", r.Method)

		scope := hub.Scope()
		scope.SetRequest(r)
		scope.SetRequestBody(bytes.Clone(ctx.Request.Body()))
		ctx.SetUserValue(valuesKey, hub)
		ctx.SetUserValue(transactionKey, transaction)
		defer h.recoverWithMyTraceLight(hub, ctx)

		handler(ctx)
	}
}

func (h *Handler) recoverWithMyTraceLight(hub *mytracelight.Hub, ctx *fasthttp.RequestCtx) {
	if err := recover(); err != nil {
		eventID := hub.RecoverWithContext(
			context.WithValue(context.Background(), mytracelight.RequestContextKey, ctx),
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

// GetHubFromContext retrieves attached *mytracelight.Hub instance from fasthttp.RequestCtx.
func GetHubFromContext(ctx *fasthttp.RequestCtx) *mytracelight.Hub {
	hub := ctx.UserValue(valuesKey)
	if hub, ok := hub.(*mytracelight.Hub); ok {
		return hub
	}
	return nil
}

// SetHubOnContext attaches the *mytracelight.Hub instance to the fasthttp.RequestCtx.
func SetHubOnContext(ctx *fasthttp.RequestCtx, hub *mytracelight.Hub) {
	ctx.SetUserValue(valuesKey, hub)
}

// GetSpanFromContext retrieves attached *mytracelight.Span instance from *fasthttp.RequestCtx.
// If there is no transaction on *fasthttp.RequestCtx, it will return nil.
func GetSpanFromContext(ctx *fasthttp.RequestCtx) *mytracelight.Span {
	if span, ok := ctx.UserValue(transactionKey).(*mytracelight.Span); ok {
		return span
	}
	return nil
}

func convert(ctx *fasthttp.RequestCtx) *http.Request {
	defer func() {
		if err := recover(); err != nil {
			debuglog.Printf("%v", err)
		}
	}()

	r := new(http.Request)

	r.Method = string(ctx.Method())

	uri := ctx.URI()
	r.URL = &url.URL{Path: string(uri.Path())}
	r.URL.RawQuery = string(uri.QueryString())

	if parsedURL, err := url.Parse(fmt.Sprintf("%s://%s%s", uri.Scheme(), uri.Host(), uri.Path())); err == nil {
		r.URL = parsedURL
		r.URL.RawQuery = string(uri.QueryString())
	}

	host := string(ctx.Host())
	r.Host = host

	// Headers
	r.Header = make(http.Header)
	r.Header.Add("Host", host)
	for key, value := range ctx.Request.Header.All() {
		r.Header.Add(string(key), string(value))
	}

	// Cookies
	for key, value := range ctx.Request.Header.Cookies() {
		r.AddCookie(&http.Cookie{Name: string(key), Value: string(value)}) //nolint:gosec // G124: mirrors an inbound request cookie.
	}

	r.RemoteAddr = ctx.RemoteAddr().String()

	return r
}
