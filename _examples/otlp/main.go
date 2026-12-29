// This example demonstrates two ways to set up OpenTelemetry tracing with MyTraceLight.
//
// setupTracerProviderWithMyTraceLight exports spans directly to MyTraceLight using
// mytracelightotlp.NewTraceExporter.
//
// setupTracerProviderWithCollector exports spans to a standard OpenTelemetry
// Collector using otlptracehttp.New.
//
// To link MyTraceLight errors, register mytracelightotel.NewOtelIntegration in
// mytracelight.Init.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightotel "github.com/Endless-Creative-Corp/mytracelight-go/otel"
	mytracelightotlp "github.com/Endless-Creative-Corp/mytracelight-go/otel/otlp"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func main() {
	dsn := os.Getenv("MYTRACELIGHT_DSN")
	if err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn:              dsn,
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		Integrations: func(integrations []mytracelight.Integration) []mytracelight.Integration {
			return append(integrations, mytracelightotel.NewOtelIntegration())
		},
	}); err != nil {
		log.Fatalf("mytracelight.Init: %v", err)
	}
	defer mytracelight.Flush(2 * time.Second)

	ctx := context.Background()
	// Direct-to-MyTraceLight setup:
	tp, err := setupTracerProviderWithMyTraceLight(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	// When exporting through a collector, keep the same MyTraceLight initialization above
	// and switch only the TracerProvider setup:
	//
	// tp, err := setupTracerProviderWithCollector(ctx)
	// ...
	defer func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("TracerProvider.Shutdown: %v", err)
		}
	}()

	otel.SetTracerProvider(tp)

	mux := http.NewServeMux()
	mux.HandleFunc("/demo", func(w http.ResponseWriter, r *http.Request) {
		ctx, span := otel.Tracer("example-service").Start(r.Context(), "GET /demo")
		defer span.End()

		hub := mytracelight.GetHubFromContext(ctx)
		if hub == nil {
			hub = mytracelight.CurrentHub()
		}
		hub.Client().CaptureException(
			errors.New("demo handler failure"),
			&mytracelight.EventHint{Context: ctx},
			hub.Scope(),
		)

		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("captured an error and linked it to the active trace\n"))
	})

	fmt.Println("Send a request to http://localhost:8080/demo to generate one trace and one linked error.")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

// setupTracerProviderWithMyTraceLight sends spans directly to MyTraceLight's OTLP endpoint.
func setupTracerProviderWithMyTraceLight(ctx context.Context, dsn string) (*sdktrace.TracerProvider, error) {
	exporter, err := mytracelightotlp.NewTraceExporter(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("mytracelightotlp.NewTraceExporter: %w", err)
	}

	return sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
	), nil
}
