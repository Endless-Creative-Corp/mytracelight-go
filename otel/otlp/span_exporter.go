package mytracelightotlp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const apiVersion = "7"

// Option configures safe OTLP HTTP client behavior for the MyTraceLight exporter.
// Target selection and auth remain derived from the DSN.
type Option func(*config)

type config struct {
	otlpOptions []otlptracehttp.Option
}

// WithCompression configures OTLP payload compression.
func WithCompression(compression otlptracehttp.Compression) Option {
	return func(c *config) {
		c.otlpOptions = append(c.otlpOptions, otlptracehttp.WithCompression(compression))
	}
}

// WithTLSClientConfig configures the HTTP client's TLS settings.
func WithTLSClientConfig(tlsCfg *tls.Config) Option {
	return func(c *config) {
		c.otlpOptions = append(c.otlpOptions, otlptracehttp.WithTLSClientConfig(tlsCfg))
	}
}

// WithTimeout configures the OTLP export timeout.
func WithTimeout(duration time.Duration) Option {
	return func(c *config) {
		c.otlpOptions = append(c.otlpOptions, otlptracehttp.WithTimeout(duration))
	}
}

// WithRetry configures OTLP retry behavior.
func WithRetry(rc otlptracehttp.RetryConfig) Option {
	return func(c *config) {
		c.otlpOptions = append(c.otlpOptions, otlptracehttp.WithRetry(rc))
	}
}

// WithProxy configures the HTTP proxy function used for OTLP export requests.
//
// If not set, the exporter falls back to [http.ProxyFromEnvironment] (i.e. HTTP_PROXY/HTTPS_PROXY).
// See [otlptracehttp.WithProxy] for details.
func WithProxy(proxy otlptracehttp.HTTPTransportProxyFunc) Option {
	return func(c *config) {
		c.otlpOptions = append(c.otlpOptions, otlptracehttp.WithProxy(proxy))
	}
}

type mytracelightOTLPExporter struct {
	inner sdktrace.SpanExporter
}

// NewTraceExporter creates a new SpanExporter that sends spans to MyTraceLight via the OTLP HTTP protocol.
//
// The endpoint, URL path, headers, and HTTP/HTTPS mode are derived from the DSN.
func NewTraceExporter(ctx context.Context, dsn string, opts ...Option) (sdktrace.SpanExporter, error) {
	cfg := &config{}
	for _, opt := range opts {
		opt(cfg)
	}

	otlpOpts, err := buildOTLPOptions(dsn, cfg.otlpOptions...)
	if err != nil {
		return nil, err
	}

	inner, err := otlptracehttp.New(ctx, otlpOpts...)
	if err != nil {
		return nil, fmt.Errorf("mytracelightotlp: failed to create OTLP exporter: %w", err)
	}

	return &mytracelightOTLPExporter{inner: inner}, nil
}

func buildOTLPOptions(dsn string, opts ...otlptracehttp.Option) ([]otlptracehttp.Option, error) {
	if dsn == "" {
		return nil, errors.New("mytracelightotlp: dsn must be provided")
	}

	parsedDSN, err := mytracelight.NewDsn(dsn)
	if err != nil {
		return nil, fmt.Errorf("mytracelightotlp: invalid DSN: %w", err)
	}

	otlpURL := otlpTracesURL(parsedDSN)
	otlpOpts := []otlptracehttp.Option{
		otlptracehttp.WithEndpoint(otlpURL.Host),
		otlptracehttp.WithURLPath(otlpURL.EscapedPath()),
		otlptracehttp.WithHeaders(mytracelightAuthHeaders(parsedDSN)),
	}
	if otlpURL.Scheme == "http" {
		otlpOpts = append(otlpOpts, otlptracehttp.WithInsecure())
	}
	otlpOpts = append(otlpOpts, opts...)
	return otlpOpts, nil
}

func otlpTracesURL(dsn *mytracelight.Dsn) *url.URL {
	apiURL := dsn.GetAPIURL()
	apiURL.Path = strings.TrimSuffix(apiURL.Path, "/envelope/") + "/integration/otlp/v1/traces/"
	return apiURL
}

// ExportSpans exports a batch of spans to MyTraceLight via OTLP HTTP.
func (e *mytracelightOTLPExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	return e.inner.ExportSpans(ctx, spans)
}

// Shutdown shuts down the exporter, flushing any remaining spans.
func (e *mytracelightOTLPExporter) Shutdown(ctx context.Context) error {
	return e.inner.Shutdown(ctx)
}

// mytracelightAuthHeaders builds the X-MyTraceLight-Auth header map for OTLP requests.
func mytracelightAuthHeaders(dsn *mytracelight.Dsn) map[string]string {
	auth := fmt.Sprintf(
		"MyTraceLight mytracelight_version=%s, mytracelight_client=mytracelight.go/%s, mytracelight_key=%s",
		apiVersion, mytracelight.SDKVersion, dsn.GetPublicKey(),
	)
	return map[string]string{
		"X-MyTraceLight-Auth": auth,
	}
}
