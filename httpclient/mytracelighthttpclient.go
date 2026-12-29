// Package mytracelighthttpclient provides MyTraceLight integration for Requests modules to enable distributed tracing between services.
// It is compatible with `net/http.RoundTripper`.
//
//	import mytracelighthttpclient "github.com/Endless-Creative-Corp/mytracelight-go/httpclient"
//
//	roundTrippper := mytracelighthttpclient.NewMyTraceLightRoundTripper(nil, nil)
//	client := &http.Client{
//		Transport: roundTripper,
//	}
//
//	request, err := client.Do(request)
package mytracelighthttpclient

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/httputils"
)

// MyTraceLightRoundTripTracerOption provides a specific type in which defines the option for MyTraceLightRoundTripper.
type MyTraceLightRoundTripTracerOption func(*MyTraceLightRoundTripper)

// WithTracePropagationTargets configures additional trace propagation targets URL for the RoundTripper.
// Does not support regex patterns.
func WithTracePropagationTargets(targets []string) MyTraceLightRoundTripTracerOption {
	return func(t *MyTraceLightRoundTripper) {
		if t.tracePropagationTargets == nil {
			t.tracePropagationTargets = targets
		} else {
			t.tracePropagationTargets = append(t.tracePropagationTargets, targets...)
		}
	}
}

// NewMyTraceLightRoundTripper provides a wrapper to existing http.RoundTripper to have required span data and trace headers for outgoing HTTP requests.
//
//   - If `nil` is passed to `originalRoundTripper`, it will use http.DefaultTransport instead.
func NewMyTraceLightRoundTripper(originalRoundTripper http.RoundTripper, opts ...MyTraceLightRoundTripTracerOption) http.RoundTripper {
	if originalRoundTripper == nil {
		originalRoundTripper = http.DefaultTransport
	}

	// Configure trace propagation targets
	var tracePropagationTargets []string
	var propagateTraceparent bool
	if hub := mytracelight.CurrentHub(); hub != nil {
		client := hub.Client()
		if client.IsEnabled() {
			clientOptions := client.Options()
			if clientOptions.TracePropagationTargets != nil {
				tracePropagationTargets = clientOptions.TracePropagationTargets
			}
			propagateTraceparent = clientOptions.PropagateTraceparent
		}
	}

	t := &MyTraceLightRoundTripper{
		originalRoundTripper:    originalRoundTripper,
		tracePropagationTargets: tracePropagationTargets,
		propagateTraceparent:    propagateTraceparent,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(t)
		}
	}

	return t
}

// MyTraceLightRoundTripper provides a http.RoundTripper implementation for MyTraceLight Requests module.
type MyTraceLightRoundTripper struct {
	originalRoundTripper http.RoundTripper

	propagateTraceparent    bool
	tracePropagationTargets []string
}

func dataCollectionFromRequest(request *http.Request) mytracelight.DataCollection {
	if hub := mytracelight.GetHubFromContext(request.Context()); hub != nil {
		if client := hub.Client(); client.IsEnabled() {
			return client.GetDataCollection()
		}
	}
	if hub := mytracelight.CurrentHub(); hub != nil {
		if client := hub.Client(); client.IsEnabled() {
			return client.GetDataCollection()
		}
	}
	return mytracelight.DataCollection{}
}

func (s *MyTraceLightRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	// Respect trace propagation targets
	propagateTrace := len(s.tracePropagationTargets) == 0 ||
		matchesTracePropagationTargets(request, s.tracePropagationTargets)

	// Only create the `http.client` span only if there is a parent span.
	parentSpan := mytracelight.SpanFromContext(request.Context())
	if parentSpan == nil {
		if hub := mytracelight.GetHubFromContext(request.Context()); hub != nil && propagateTrace {
			request = request.Clone(request.Context())
			request.Header.Add(mytracelight.MyTraceLightBaggageHeader, hub.GetBaggage())
			request.Header.Add(mytracelight.MyTraceLightTraceHeader, hub.GetTraceparent())
			if s.propagateTraceparent {
				request.Header.Add(mytracelight.TraceparentHeader, hub.GetTraceparentW3C())
			}
		}

		return s.originalRoundTripper.RoundTrip(request)
	}

	dc := dataCollectionFromRequest(request)
	cleanRequestURL := dc.FilterURL(request.URL)

	span := parentSpan.StartChild("http.client", mytracelight.WithDescription(fmt.Sprintf("%s %s", request.Method, cleanRequestURL)))
	defer span.Finish()

	if dc.CollectQueryParams() {
		span.SetData("http.query", dc.FilterQueryString(request.URL.RawQuery))
	}
	span.SetData("http.fragment", request.URL.Fragment)
	span.SetData("http.request.method", request.Method)
	span.SetData("server.address", request.URL.Hostname())
	span.SetData("server.port", request.URL.Port())
	for key, value := range filterOutgoingRequestHeaders(dc, request.Header) {
		span.SetData("http.request.header."+strings.ToLower(key), value)
	}
	request = request.Clone(request.Context())
	if propagateTrace {
		request.Header.Add(mytracelight.MyTraceLightBaggageHeader, span.ToBaggage())
		request.Header.Add(mytracelight.MyTraceLightTraceHeader, span.ToMyTraceLightTrace())
		if s.propagateTraceparent {
			request.Header.Add(mytracelight.TraceparentHeader, span.ToTraceparent())
		}
	}

	var requestBody *httputils.LimitedBuffer
	hasRequestBody := request.Body != nil && request.Body != http.NoBody
	if dc.CollectHTTPBody(mytracelight.BodyOutgoingRequest) && hasRequestBody && request.ContentLength <= httputils.MaxBodyBytes {
		requestBody = httputils.NewLimitedBuffer(httputils.MaxBodyBytes)
		request.Body = &httputils.ReadCloser{
			Reader: io.TeeReader(request.Body, requestBody),
			Closer: request.Body,
		}
	}

	response, err := s.originalRoundTripper.RoundTrip(request)
	if requestBody != nil && !requestBody.Overflow() && requestBody.Len() > 0 {
		span.SetData("http.request.body", dc.FilterHTTPBody(requestBody.Bytes(), request.Header.Get("Content-Type")))
	}
	if err != nil {
		span.Status = mytracelight.SpanStatusInternalError
		return response, err
	}

	if response != nil {
		span.Status = mytracelight.HTTPtoSpanStatus(response.StatusCode)
		span.SetData("http.response.status_code", response.StatusCode)
		span.SetData("http.response_content_length", response.ContentLength)
		for key, value := range filterIncomingResponseHeaders(dc, response.Header) {
			span.SetData("http.response.header."+strings.ToLower(key), value)
		}
	}

	return response, err
}

func matchesTracePropagationTargets(request *http.Request, targets []string) bool {
	requestURL := request.URL.String()

	for _, target := range targets {
		if strings.Contains(requestURL, target) {
			return true
		}
	}

	return false
}

func filterOutgoingRequestHeaders(dc mytracelight.DataCollection, headers http.Header) map[string]string {
	return dc.FilterRequestHeaders(headerStringMap(headers, dc, "Cookie", dc.FilterCookies))
}

func filterIncomingResponseHeaders(dc mytracelight.DataCollection, headers http.Header) map[string]string {
	return dc.FilterResponseHeaders(headerStringMap(headers, dc, "Set-Cookie", dc.FilterSetCookies))
}

// headerStringMap flattens HTTP headers into a map. Cookie headers are parsed
// and filtered through the cookie collection settings via filterCookies
// before header filtering.
func headerStringMap(headers http.Header, dc mytracelight.DataCollection, cookieHeader string, filterCookies func([]string) string) map[string]string {
	if len(headers) == 0 {
		return nil
	}

	m := make(map[string]string, len(headers))
	for key, values := range headers {
		if len(values) == 0 {
			continue
		}

		value := strings.Join(values, ",")
		if strings.EqualFold(key, cookieHeader) {
			if !dc.CollectCookies() {
				continue
			}
			value = filterCookies(values)
			if value == "" {
				continue
			}
		}
		m[key] = value
	}
	return m
}
