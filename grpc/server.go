// SPDX-License-Identifier: Apache-2.0
// Part of this code is derived from [github.com/johnbellone/grpc-middleware-mytracelight], licensed under the Apache 2.0 License.

package mytracelightgrpc

import (
	"context"
	"strings"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	sdkIdentifier              = "mytracelight.go.grpc"
	defaultServerOperationName = "rpc.server"
	internalServerErrorMessage = "internal server error"
)

type ServerOptions struct {
	// Repanic determines whether the application should re-panic after recovery.
	Repanic bool

	// WaitForDelivery determines if the interceptor should block until events are sent to MyTraceLight.
	WaitForDelivery bool

	// Timeout sets the maximum duration for MyTraceLight event delivery.
	Timeout time.Duration
}

func (o *ServerOptions) setDefaults() {
	if o.Timeout == 0 {
		o.Timeout = mytracelight.DefaultFlushTimeout
	}
}

func recoverWithMyTraceLight(ctx context.Context, hub *mytracelight.Hub, o ServerOptions, onRecover func()) {
	if r := recover(); r != nil {
		eventID := hub.RecoverWithContext(ctx, r)

		if onRecover != nil {
			onRecover()
		}

		if eventID != nil && o.WaitForDelivery {
			hub.Flush(o.Timeout)
		}

		if o.Repanic {
			panic(r)
		}
	}
}

func hubFromServerContext(ctx context.Context) *mytracelight.Hub {
	hub := mytracelight.GetHubFromContext(ctx)
	if hub == nil {
		hub = mytracelight.CurrentHub().Clone()
	}

	if client := hub.Client(); client != nil {
		client.SetSDKIdentifier(sdkIdentifier)
	}

	return hub
}

func traceHeadersFromContext(ctx context.Context) (metadata.MD, string, string) {
	md, _ := metadata.FromIncomingContext(ctx)
	return md, getFirstHeader(md, mytracelight.MyTraceLightTraceHeader), getFirstHeader(md, mytracelight.MyTraceLightBaggageHeader)
}

func startServerTransaction(ctx context.Context, fullMethod string) (context.Context, *mytracelight.Hub, *mytracelight.Span) {
	hub := hubFromServerContext(ctx)
	md, mytracelightTraceHeader, mytracelightBaggageHeader := traceHeadersFromContext(ctx)
	name, service, method := parseGRPCMethod(fullMethod)

	setScopeMetadata(hub, name, md)

	transaction := mytracelight.StartTransaction(
		mytracelight.SetHubOnContext(ctx, hub),
		name,
		mytracelight.ContinueTrace(hub, mytracelightTraceHeader, mytracelightBaggageHeader),
		mytracelight.WithOpName(defaultServerOperationName),
		mytracelight.WithDescription(name),
		mytracelight.WithTransactionSource(mytracelight.SourceRoute),
		mytracelight.WithSpanOrigin(mytracelight.SpanOriginGrpc),
	)
	if service != "" {
		transaction.SetData("rpc.service", service)
	}
	if method != "" {
		transaction.SetData("rpc.method", method)
	}
	transaction.SetData("rpc.system", "grpc")

	return transaction.Context(), hub, transaction
}

func setRPCStatus(span *mytracelight.Span, err error) {
	code := grpcStatusCode(err)
	span.Status = toSpanStatus(code)
	span.SetData("rpc.grpc.status_code", int(code))
}

func grpcStatusCode(err error) codes.Code {
	if err == nil {
		return codes.OK
	}

	if s, ok := status.FromError(err); ok {
		return s.Code()
	}

	return status.FromContextError(err).Code()
}

func UnaryServerInterceptor(opts ServerOptions) grpc.UnaryServerInterceptor {
	opts.setDefaults()

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		ctx, hub, transaction := startServerTransaction(ctx, info.FullMethod)
		defer transaction.Finish()

		defer recoverWithMyTraceLight(ctx, hub, opts, func() {
			err = status.Error(codes.Internal, internalServerErrorMessage)
			setRPCStatus(transaction, err)
		})

		resp, err = handler(ctx, req)
		setRPCStatus(transaction, err)

		return resp, err
	}
}

// StreamServerInterceptor provides MyTraceLight integration for streaming gRPC calls.
func StreamServerInterceptor(opts ServerOptions) grpc.StreamServerInterceptor {
	opts.setDefaults()
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		ctx, hub, transaction := startServerTransaction(ss.Context(), info.FullMethod)
		defer transaction.Finish()

		stream := wrapServerStream(ctx, ss)

		defer recoverWithMyTraceLight(ctx, hub, opts, func() {
			err = status.Error(codes.Internal, internalServerErrorMessage)
			setRPCStatus(transaction, err)
		})

		err = handler(srv, stream)
		setRPCStatus(transaction, err)

		return err
	}
}

func getFirstHeader(md metadata.MD, key string) string {
	if values := md.Get(key); len(values) > 0 {
		return values[0]
	}
	return ""
}

func setScopeMetadata(hub *mytracelight.Hub, method string, md metadata.MD) {
	hub.ConfigureScope(func(scope *mytracelight.Scope) {
		scope.SetContext("grpc", mytracelight.Context{
			"method":   method,
			"metadata": metadataToContext(hub.Client(), md),
		})
	})
}

func filterMetadataCookies(dc mytracelight.DataCollection, key string, values []string) (string, bool) {
	var cookies string
	if strings.EqualFold(key, "set-cookie") {
		cookies = dc.FilterSetCookies(values)
	} else {
		cookies = dc.FilterCookies(values)
	}
	return cookies, cookies != ""
}

func metadataToContext(client *mytracelight.Client, md metadata.MD) map[string]any {
	if len(md) == 0 {
		return nil
	}

	dc := client.GetDataCollection()
	raw := make(map[string]string, len(md))
	for key, values := range md {
		if len(values) == 0 {
			continue
		}

		value := strings.Join(values, ",")
		if strings.EqualFold(key, "cookie") || strings.EqualFold(key, "set-cookie") {
			var ok bool
			value, ok = filterMetadataCookies(dc, key, values)
			if !ok {
				continue
			}
		}

		raw[key] = value
	}
	filtered := dc.FilterRequestHeaders(raw)
	if len(filtered) == 0 {
		return nil
	}
	ctx := make(map[string]any, len(filtered))
	for key, value := range filtered {
		ctx[key] = value
	}
	return ctx
}

// parseGRPCMethod parses a gRPC full method name and returns the span name, service, and method components.
//
// It expects the format "/service/method" and parsing is compatible with:
// https://github.com/grpc/grpc-go/blob/v1.79.3/internal/grpcutil/method.go#L28
//
// Returns the original string as name and empty service/method if the format is invalid.
func parseGRPCMethod(fullMethod string) (name, service, method string) {
	if !strings.HasPrefix(fullMethod, "/") {
		return fullMethod, "", ""
	}
	name = fullMethod[1:]
	pos := strings.Index(name, "/")
	if pos < 0 {
		return name, "", ""
	}
	return name, name[:pos], name[pos+1:]
}

// wrapServerStream wraps a grpc.ServerStream, allowing you to inject a custom context.
func wrapServerStream(ctx context.Context, ss grpc.ServerStream) grpc.ServerStream {
	return &wrappedServerStream{ServerStream: ss, ctx: ctx}
}

// wrappedServerStream is a wrapper around grpc.ServerStream that overrides the Context method.
type wrappedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

// Context returns the custom context for the stream.
func (w *wrappedServerStream) Context() context.Context {
	return w.ctx
}

var codeToSpanStatus = map[codes.Code]mytracelight.SpanStatus{
	codes.OK:                 mytracelight.SpanStatusOK,
	codes.Canceled:           mytracelight.SpanStatusCanceled,
	codes.Unknown:            mytracelight.SpanStatusUnknown,
	codes.InvalidArgument:    mytracelight.SpanStatusInvalidArgument,
	codes.DeadlineExceeded:   mytracelight.SpanStatusDeadlineExceeded,
	codes.NotFound:           mytracelight.SpanStatusNotFound,
	codes.AlreadyExists:      mytracelight.SpanStatusAlreadyExists,
	codes.PermissionDenied:   mytracelight.SpanStatusPermissionDenied,
	codes.ResourceExhausted:  mytracelight.SpanStatusResourceExhausted,
	codes.FailedPrecondition: mytracelight.SpanStatusFailedPrecondition,
	codes.Aborted:            mytracelight.SpanStatusAborted,
	codes.OutOfRange:         mytracelight.SpanStatusOutOfRange,
	codes.Unimplemented:      mytracelight.SpanStatusUnimplemented,
	codes.Internal:           mytracelight.SpanStatusInternalError,
	codes.Unavailable:        mytracelight.SpanStatusUnavailable,
	codes.DataLoss:           mytracelight.SpanStatusDataLoss,
	codes.Unauthenticated:    mytracelight.SpanStatusUnauthenticated,
}

func toSpanStatus(code codes.Code) mytracelight.SpanStatus {
	if spanStatus, ok := codeToSpanStatus[code]; ok {
		return spanStatus
	}
	return mytracelight.SpanStatusUndefined
}
