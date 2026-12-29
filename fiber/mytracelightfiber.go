package mytracelightfiber

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/utils"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/debuglog"
)

const (
	// sdkIdentifier is the identifier of the FastHTTP SDK.
	sdkIdentifier = "mytracelight.go.fiber"

	// valuesKey is used as a key to store the MyTraceLight Hub instance on the fasthttp.RequestCtx.
	valuesKey = "mytracelight"

	// transactionKey is used as a key to store the MyTraceLight transaction on the fasthttp.RequestCtx.
	transactionKey = "mytracelight_transaction"
)

type handler struct {
	repanic         bool
	waitForDelivery bool
	timeout         time.Duration
}

type Options struct {
	// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to false,
	// as fasthttp doesn't include its own Recovery handler.
	Repanic bool
	// WaitForDelivery configures whether you want to block the request before moving forward with the response.
	// Because fasthttp doesn't include its own Recovery handler, it will restart the application,
	// and event won't be delivered otherwise.
	WaitForDelivery bool
	// Timeout for the event delivery requests.
	Timeout time.Duration
}

// New returns a handler struct which satisfies Fiber's middleware interface.
func New(options Options) fiber.Handler {
	if options.Timeout == 0 {
		options.Timeout = mytracelight.DefaultFlushTimeout
	}

	return (&handler{
		repanic:         options.Repanic,
		timeout:         options.Timeout,
		waitForDelivery: options.WaitForDelivery,
	}).handle
}

func (h *handler) handle(ctx *fiber.Ctx) error {
	hub := GetHubFromContext(ctx)
	if hub == nil {
		hub = mytracelight.CurrentHub().Clone()
	}

	if client := hub.Client(); client != nil {
		client.SetSDKIdentifier(sdkIdentifier)
	}

	r := convert(ctx)

	transactionName := ctx.Path()
	transactionSource := mytracelight.SourceURL

	options := []mytracelight.SpanOption{
		mytracelight.ContinueTrace(hub, r.Header.Get(mytracelight.MyTraceLightTraceHeader), r.Header.Get(mytracelight.MyTraceLightBaggageHeader)),
		mytracelight.WithOpName("http.server"),
		mytracelight.WithTransactionSource(transactionSource),
		mytracelight.WithSpanOrigin(mytracelight.SpanOriginFiber),
	}

	savedCtx := ctx.UserContext()
	requestCtx, cancel := context.WithCancel(savedCtx)
	defer cancel()
	defer func() { ctx.SetUserContext(savedCtx) }()

	transaction := mytracelight.StartTransaction(
		mytracelight.SetHubOnContext(requestCtx, hub),
		fmt.Sprintf("%s %s", r.Method, transactionName),
		options...,
	)
	ctx.SetUserContext(transaction.Context())

	defer func() {
		// Fiber v2 does not expose whether ctx.Route() originates from a middleware. We keep the
		// URL-based name (opposite to v3) because middlewares that short-circuits the handler chain can
		// otherwise replace the ctx.Route(). See https://github.com/Endless-Creative-Corp/mytracelight-go/issues/1361.
		status := ctx.Response().StatusCode()
		transaction.Status = mytracelight.HTTPtoSpanStatus(status)
		transaction.SetData("http.response.status_code", status)
		transaction.Finish()
	}()

	transaction.SetData("http.request.method", r.Method)
	r = r.WithContext(transaction.Context())

	scope := hub.Scope()
	scope.SetRequest(r)
	scope.SetRequestBody(bytes.Clone(ctx.Request().Body()))
	ctx.Locals(valuesKey, hub)
	ctx.Locals(transactionKey, transaction)
	defer h.recoverWithMyTraceLight(hub, ctx)

	return ctx.Next()
}

func (h *handler) recoverWithMyTraceLight(hub *mytracelight.Hub, ctx *fiber.Ctx) {
	if err := recover(); err != nil {
		eventID := hub.RecoverWithContext(
			context.WithValue(ctx.UserContext(), mytracelight.RequestContextKey, ctx),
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

// GetHubFromContext retrieves the Hub instance from the *fiber.Ctx.
func GetHubFromContext(ctx *fiber.Ctx) *mytracelight.Hub {
	if hub, ok := ctx.Locals(valuesKey).(*mytracelight.Hub); ok {
		return hub
	}
	return nil
}

// SetHubOnContext sets the Hub instance on the *fiber.Ctx.
func SetHubOnContext(ctx *fiber.Ctx, hub *mytracelight.Hub) {
	ctx.Locals(valuesKey, hub)
}

// GetSpanFromContext retrieves the Span instance from the *fiber.Ctx.
func GetSpanFromContext(ctx *fiber.Ctx) *mytracelight.Span {
	if span, ok := ctx.Locals(transactionKey).(*mytracelight.Span); ok {
		return span
	}
	return nil
}

func convert(ctx *fiber.Ctx) *http.Request {
	defer func() {
		if err := recover(); err != nil {
			debuglog.Printf("%v", err)
		}
	}()

	r := new(http.Request)

	r.Method = utils.CopyString(ctx.Method())

	uri := ctx.Request().URI()
	r.URL = &url.URL{Path: string(uri.Path())}
	r.URL.RawQuery = string(uri.QueryString())

	if parsedURL, err := url.Parse(fmt.Sprintf("%s://%s%s", uri.Scheme(), uri.Host(), uri.Path())); err == nil {
		r.URL = parsedURL
		r.URL.RawQuery = string(uri.QueryString())
	}

	host := utils.CopyString(ctx.Hostname())
	r.Host = host

	// Headers
	r.Header = make(http.Header)
	r.Header.Add("Host", host)

	ctx.Request().Header.VisitAll(func(key, value []byte) { // nolint: staticcheck // this is intentional to support older versions of fasthttp for fiber v2
		r.Header.Add(string(key), string(value))
	})

	// Cookies
	ctx.Request().Header.VisitAllCookie(func(key, value []byte) { // nolint: staticcheck // this is intentional to support older versions of fasthttp for fiber v2
		r.AddCookie(&http.Cookie{Name: string(key), Value: string(value)}) //nolint:gosec // G124: mirrors an inbound request cookie.
	})

	r.RemoteAddr = ctx.Context().RemoteAddr().String()

	return r
}
