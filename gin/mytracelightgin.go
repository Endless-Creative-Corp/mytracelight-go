package mytracelightgin

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/gin-gonic/gin"
)

const (
	// sdkIdentifier is the identifier of the Gin SDK.
	sdkIdentifier = "mytracelight.go.gin"

	// valuesKey is used as a key to store the MyTraceLight Hub instance on the gin.Context.
	valuesKey = "mytracelight"

	// transactionKey is used as a key to store the MyTraceLight transaction on the gin.Context.
	transactionKey = "mytracelight_transaction"
)

type handler struct {
	repanic         bool
	waitForDelivery bool
	timeout         time.Duration
}

type Options struct {
	// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to true,
	// as gin.Default includes it's own Recovery middleware what handles http responses.
	Repanic bool
	// WaitForDelivery configures whether you want to block the request before moving forward with the response.
	// Because Gin's default Recovery handler doesn't restart the application,
	// it's safe to either skip this option or set it to false.
	WaitForDelivery bool
	// Timeout for the event delivery requests.
	Timeout time.Duration
}

// New returns a function that satisfies gin.HandlerFunc interface
// It can be used with Use() methods.
func New(options Options) gin.HandlerFunc {
	if options.Timeout == 0 {
		options.Timeout = mytracelight.DefaultFlushTimeout
	}

	return (&handler{
		repanic:         options.Repanic,
		timeout:         options.Timeout,
		waitForDelivery: options.WaitForDelivery,
	}).handle
}

func (h *handler) handle(c *gin.Context) {
	ctx := c.Request.Context()
	hub := mytracelight.GetHubFromContext(ctx)
	if hub == nil {
		hub = mytracelight.CurrentHub().Clone()
	}

	if client := hub.Client(); client != nil {
		client.SetSDKIdentifier(sdkIdentifier)
	}

	transactionName := c.Request.URL.Path
	transactionSource := mytracelight.SourceURL

	if fp := c.FullPath(); fp != "" {
		transactionName = fp
		transactionSource = mytracelight.SourceRoute
	}

	options := []mytracelight.SpanOption{
		mytracelight.ContinueTrace(hub, c.GetHeader(mytracelight.MyTraceLightTraceHeader), c.GetHeader(mytracelight.MyTraceLightBaggageHeader)),
		mytracelight.WithOpName("http.server"),
		mytracelight.WithTransactionSource(transactionSource),
		mytracelight.WithSpanOrigin(mytracelight.SpanOriginGin),
	}

	transaction := mytracelight.StartTransaction(
		mytracelight.SetHubOnContext(ctx, hub),
		fmt.Sprintf("%s %s", c.Request.Method, transactionName),
		options...,
	)

	transaction.SetData("http.request.method", c.Request.Method)

	defer func() {
		status := c.Writer.Status()
		transaction.Status = mytracelight.HTTPtoSpanStatus(status)
		transaction.SetData("http.response.status_code", status)
		transaction.Finish()
	}()

	c.Request = c.Request.WithContext(transaction.Context())
	hub.Scope().SetRequest(c.Request)
	c.Set(valuesKey, hub)
	c.Set(transactionKey, transaction)
	defer h.recoverWithMyTraceLight(hub, c.Request)

	c.Next()
}

func (h *handler) recoverWithMyTraceLight(hub *mytracelight.Hub, r *http.Request) {
	if err := recover(); err != nil {
		if !isBrokenPipeError(err) {
			eventID := hub.RecoverWithContext(
				context.WithValue(r.Context(), mytracelight.RequestContextKey, r),
				err,
			)
			if eventID != nil && h.waitForDelivery {
				hub.Flush(h.timeout)
			}
		}
		if h.repanic {
			panic(err)
		}
	}
}

// Check for a broken connection, as this is what Gin does already.
func isBrokenPipeError(err interface{}) bool {
	if netErr, ok := err.(*net.OpError); ok {
		if sysErr, ok := netErr.Err.(*os.SyscallError); ok {
			if strings.Contains(strings.ToLower(sysErr.Error()), "broken pipe") ||
				strings.Contains(strings.ToLower(sysErr.Error()), "connection reset by peer") {
				return true
			}
		}
	}
	return false
}

// GetHubFromContext retrieves attached *mytracelight.Hub instance from gin.Context.
func GetHubFromContext(ctx *gin.Context) *mytracelight.Hub {
	if hub, ok := ctx.Get(valuesKey); ok {
		if hub, ok := hub.(*mytracelight.Hub); ok {
			return hub
		}
	}
	return nil
}

// SetHubOnContext sets *mytracelight.Hub instance to gin.Context.
func SetHubOnContext(ctx *gin.Context, hub *mytracelight.Hub) {
	ctx.Set(valuesKey, hub)
}

// GetSpanFromContext retrieves attached *mytracelight.Span instance from gin.Context.
// If there is no transaction on echo.Context, it will return nil.
func GetSpanFromContext(ctx *gin.Context) *mytracelight.Span {
	if span, ok := ctx.Get(transactionKey); ok {
		if span, ok := span.(*mytracelight.Span); ok {
			return span
		}
	}
	return nil
}
