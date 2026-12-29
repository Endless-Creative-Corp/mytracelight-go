package common

import (
	"context"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"go.opentelemetry.io/otel/trace"
)

// NewEventProcessor creates a MyTraceLight event processor that attaches OTel trace
// information from the active SpanContext to an error event.
func NewEventProcessor() mytracelight.EventProcessor {
	return linkTraceContextToErrorEvent
}

func linkTraceContextToErrorEvent(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
	if hint == nil || hint.Context == nil {
		return event
	}
	if event.Type == "transaction" {
		return event
	}

	traceID, spanID, ok := ResolveTraceContext(hint.Context)
	if !ok {
		return event
	}

	if event.Contexts == nil {
		event.Contexts = make(map[string]mytracelight.Context)
	}

	traceContext, found := event.Contexts["trace"]
	if !found {
		event.Contexts["trace"] = make(map[string]any)
		traceContext = event.Contexts["trace"]
	}
	traceContext["trace_id"] = traceID.String()
	traceContext["span_id"] = spanID.String()
	return event
}

// ResolveTraceContext returns MyTraceLight trace/span IDs from the active OTel span in ctx.
func ResolveTraceContext(ctx context.Context) (mytracelight.TraceID, mytracelight.SpanID, bool) {
	if ctx == nil {
		return mytracelight.TraceID{}, mytracelight.SpanID{}, false
	}

	otelSpanContext := trace.SpanContextFromContext(ctx)
	if !otelSpanContext.IsValid() {
		return mytracelight.TraceID{}, mytracelight.SpanID{}, false
	}

	return mytracelight.TraceID(otelSpanContext.TraceID()), mytracelight.SpanID(otelSpanContext.SpanID()), true
}
