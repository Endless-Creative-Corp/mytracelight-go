package crosstest

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/mytracelighttest"
	mytracelightotel "github.com/Endless-Creative-Corp/mytracelight-go/otel"
	"github.com/google/go-cmp/cmp"
	"go.opentelemetry.io/otel/trace"
)

func fixedOTelContext() (context.Context, mytracelight.TraceID, mytracelight.SpanID) {
	var traceID mytracelight.TraceID
	var spanID mytracelight.SpanID
	if _, err := hex.Decode(traceID[:], []byte("d4cda95b652f4a1592b449d5929fda1b")); err != nil {
		panic(err)
	}
	if _, err := hex.Decode(spanID[:], []byte("6e0c63257de34c92")); err != nil {
		panic(err)
	}

	otelCtx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID(traceID),
		SpanID:     trace.SpanID(spanID),
		TraceFlags: trace.FlagsSampled,
	}))

	return otelCtx, traceID, spanID
}

// otelOpts returns the common fixture options for OTel integration tests.
func otelOpts() []mytracelighttest.Option {
	return []mytracelighttest.Option{
		mytracelighttest.WithClientOptions(mytracelight.ClientOptions{
			EnableTracing:    true,
			TracesSampleRate: 1.0,
			Integrations: func(integrations []mytracelight.Integration) []mytracelight.Integration {
				return append(integrations, mytracelightotel.NewOtelIntegration())
			},
		}),
	}
}

func linkedErrorEvent(traceID mytracelight.TraceID, spanID mytracelight.SpanID, message string) *mytracelight.Event {
	return &mytracelight.Event{
		Contexts: map[string]mytracelight.Context{
			"trace": mytracelight.TraceContext{
				TraceID: traceID,
				SpanID:  spanID,
			}.Map(),
		},
		Exception: []mytracelight.Exception{{
			Value: message,
		}},
	}
}

func linkedLogEvent(traceID mytracelight.TraceID, spanID mytracelight.SpanID, body string) *mytracelight.Event {
	return &mytracelight.Event{
		Logs: []mytracelight.Log{{
			TraceID: traceID,
			SpanID:  spanID,
			Level:   mytracelight.LogLevelInfo,
			Body:    body,
		}},
	}
}

func linkedMetricEvent(traceID mytracelight.TraceID, spanID mytracelight.SpanID, name string, value int64) *mytracelight.Event {
	return &mytracelight.Event{
		Metrics: []mytracelight.Metric{{
			TraceID: traceID,
			SpanID:  spanID,
			Type:    mytracelight.MetricTypeCounter,
			Name:    name,
			Value:   mytracelight.Int64MetricValue(value),
		}},
	}
}

type linkedSignal struct {
	Kind       string
	TraceID    string
	SpanID     string
	Message    string
	Level      mytracelight.LogLevel
	MetricType mytracelight.MetricType
	Name       string
	Value      string
}

func requireLinked(t *testing.T, got []*mytracelight.Event, want ...*mytracelight.Event) {
	t.Helper()

	diff := cmp.Diff(normalizeLinkedSignals(want), normalizeLinkedSignals(got))
	if diff != "" {
		t.Fatalf("linked payload mismatch (-want +got):\n%s", diff)
	}
}

func normalizeLinkedSignals(events []*mytracelight.Event) []linkedSignal {
	signals := make([]linkedSignal, 0, len(events))

	for _, event := range events {
		if event == nil {
			continue
		}

		traceID, spanID := linkedTraceContext(event)

		message := event.Message
		if len(event.Exception) > 0 {
			message = event.Exception[0].Value
		}
		if message != "" {
			signals = append(signals, linkedSignal{
				Kind:    "event",
				TraceID: traceID,
				SpanID:  spanID,
				Message: message,
			})
		}

		for _, log := range event.Logs {
			signals = append(signals, linkedSignal{
				Kind:    "log",
				TraceID: log.TraceID.String(),
				SpanID:  log.SpanID.String(),
				Level:   log.Level,
				Message: log.Body,
			})
		}

		for _, metric := range event.Metrics {
			signals = append(signals, linkedSignal{
				Kind:       "metric",
				TraceID:    metric.TraceID.String(),
				SpanID:     metric.SpanID.String(),
				MetricType: metric.Type,
				Name:       metric.Name,
				Value:      fmt.Sprint(metric.Value.AsInterface()),
			})
		}
	}

	sort.SliceStable(signals, func(i, j int) bool {
		return linkedSignalSortKey(signals[i]) < linkedSignalSortKey(signals[j])
	})

	return signals
}

func linkedTraceContext(event *mytracelight.Event) (string, string) {
	if event == nil {
		return "", ""
	}

	traceCtx, ok := event.Contexts["trace"]
	if !ok {
		return "", ""
	}

	return fmt.Sprint(traceCtx["trace_id"]), fmt.Sprint(traceCtx["span_id"])
}

func linkedSignalSortKey(signal linkedSignal) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s",
		signal.Kind,
		signal.TraceID,
		signal.SpanID,
		signal.Message,
		signal.Level,
		signal.MetricType,
		signal.Name,
		signal.Value,
	)
}
