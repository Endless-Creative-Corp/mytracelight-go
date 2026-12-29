package mytracelighthttpclient_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelighthttpclient "github.com/Endless-Creative-Corp/mytracelight-go/httpclient"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/mytracelighttest"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type noopRoundTripper struct {
	ExpectResponseStatus int
	ExpectResponseLength int
	ExpectError          bool
}

func (n *noopRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	if n.ExpectError {
		return nil, errors.New("error")
	}

	responseBody := make([]byte, n.ExpectResponseLength)
	_, _ = rand.Read(responseBody)
	return &http.Response{
		Status:     "",
		StatusCode: n.ExpectResponseStatus,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header: map[string][]string{
			"Content-Length": {strconv.Itoa(len(responseBody))},
		},
		Body:             io.NopCloser(bytes.NewReader(responseBody)),
		ContentLength:    int64(len(responseBody)),
		TransferEncoding: []string{},
		Close:            false,
		Uncompressed:     false,
		Trailer:          map[string][]string{},
		Request:          request,
		TLS:              &tls.ConnectionState{},
	}, nil
}

type captureRoundTripper struct {
	requests []*http.Request
}

func (c *captureRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	c.requests = append(c.requests, request)
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    request,
	}, nil
}

func TestIntegration(t *testing.T) {
	tests := []struct {
		RequestMethod      string
		RequestURL         string
		TracerOptions      []mytracelighthttpclient.MyTraceLightRoundTripTracerOption
		WantStatus         int
		WantResponseLength int
		WantError          bool
		WantSpan           *mytracelight.Span
	}{
		{
			RequestMethod:      "GET",
			RequestURL:         "https://example.com/foo",
			WantStatus:         200,
			WantResponseLength: 0,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":                string(""),
					"http.query":                   string(""),
					"http.request.method":          string("GET"),
					"http.response.status_code":    int(200),
					"http.response_content_length": int64(0),
					"server.address":               string("example.com"),
					"server.port":                  string(""),
				},
				Description: "GET https://example.com/foo",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusOK,
			},
		},
		{
			RequestMethod:      "GET",
			RequestURL:         "https://example.com:443/foo/bar?baz=123#readme",
			TracerOptions:      []mytracelighthttpclient.MyTraceLightRoundTripTracerOption{nil, nil, nil},
			WantStatus:         200,
			WantResponseLength: 0,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":                string("readme"),
					"http.query":                   string("baz=123"),
					"http.request.method":          string("GET"),
					"http.response.status_code":    int(200),
					"http.response_content_length": int64(0),
					"server.address":               string("example.com"),
					"server.port":                  string("443"),
				},
				Description: "GET https://example.com:443/foo/bar?baz=123#readme",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusOK,
			},
		},
		{
			RequestMethod:      "HEAD",
			RequestURL:         "https://example.com:8443/foo?bar=123&abc=def",
			TracerOptions:      []mytracelighthttpclient.MyTraceLightRoundTripTracerOption{},
			WantStatus:         400,
			WantResponseLength: 0,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":                string(""),
					"http.query":                   string("bar=123&abc=def"),
					"http.request.method":          string("HEAD"),
					"http.response.status_code":    int(400),
					"http.response_content_length": int64(0),
					"server.address":               string("example.com"),
					"server.port":                  string("8443"),
				},
				Description: "HEAD https://example.com:8443/foo?bar=123&abc=def",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusInvalidArgument,
			},
		},
		{ //nolint:gosec // G101: not real credentials
			RequestMethod:      "POST",
			RequestURL:         "https://john:verysecurepassword@example.com:4321/secret",
			WantStatus:         200,
			WantResponseLength: 1024,
			WantSpan: &mytracelight.Span{ //nolint:gosec // G101: not real credentials
				Data: map[string]interface{}{
					"http.fragment":                     string(""),
					"http.query":                        string(""),
					"http.request.method":               string("POST"),
					"http.request.header.authorization": string("[Filtered]"),
					"http.response.status_code":         int(200),
					"http.response_content_length":      int64(1024),
					"server.address":                    string("example.com"),
					"server.port":                       string("4321"),
				},
				Description: "POST https://john:xxxxx@example.com:4321/secret",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusOK,
			},
		},
		{
			RequestMethod: "POST",
			RequestURL:    "https://example.com",
			WantError:     true,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":       string(""),
					"http.query":          string(""),
					"http.request.method": string("POST"),
					"server.address":      string("example.com"),
					"server.port":         string(""),
				},
				Description: "POST https://example.com",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusInternalError,
			},
		},
		{
			RequestMethod: "OPTIONS",
			RequestURL:    "https://example.com",
			WantError:     false,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":                string(""),
					"http.query":                   string(""),
					"http.request.method":          string("OPTIONS"),
					"http.response.status_code":    int(0),
					"http.response_content_length": int64(0),
					"server.address":               string("example.com"),
					"server.port":                  string(""),
				},
				Description: "OPTIONS https://example.com",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusOK,
			},
		},
		{
			RequestMethod:      "GET",
			RequestURL:         "https://example.com/foo/bar?baz=123#readme",
			TracerOptions:      []mytracelighthttpclient.MyTraceLightRoundTripTracerOption{mytracelighthttpclient.WithTracePropagationTargets([]string{"example.com"}), mytracelighthttpclient.WithTracePropagationTargets([]string{"example.org"})},
			WantStatus:         200,
			WantResponseLength: 0,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":                string("readme"),
					"http.query":                   string("baz=123"),
					"http.request.method":          string("GET"),
					"http.response.status_code":    int(200),
					"http.response_content_length": int64(0),
					"server.address":               string("example.com"),
					"server.port":                  string(""),
				},
				Description: "GET https://example.com/foo/bar?baz=123#readme",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusOK,
			},
		},
		{
			RequestMethod:      "GET",
			RequestURL:         "https://example.net/foo/bar?baz=123#readme",
			TracerOptions:      []mytracelighthttpclient.MyTraceLightRoundTripTracerOption{mytracelighthttpclient.WithTracePropagationTargets([]string{"example.com"})},
			WantStatus:         200,
			WantResponseLength: 0,
			WantSpan: &mytracelight.Span{
				Data: map[string]interface{}{
					"http.fragment":                "readme",
					"http.query":                   "baz=123",
					"http.request.method":          "GET",
					"http.response.status_code":    200,
					"http.response_content_length": int64(0),
					"server.address":               "example.net",
					"server.port":                  "",
				},
				Description: "GET https://example.net/foo/bar?baz=123#readme",
				Op:          "http.client",
				Origin:      "manual",
				Sampled:     mytracelight.SampledTrue,
				Status:      mytracelight.SpanStatusOK,
			},
		},
	}

	spansCh := make(chan []*mytracelight.Span, len(tests))

	mytracelightClient, err := mytracelight.NewClient(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			spansCh <- event.Spans
			return event
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		hub := mytracelight.NewHub(mytracelightClient, mytracelight.NewScope())
		ctx := mytracelight.SetHubOnContext(context.Background(), hub)
		span := mytracelight.StartSpan(ctx, "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
		ctx = span.Context()

		request, err := http.NewRequestWithContext(ctx, tt.RequestMethod, tt.RequestURL, nil)
		if err != nil && !tt.WantError {
			t.Fatal(err)
		}

		roundTripper := &noopRoundTripper{
			ExpectResponseStatus: tt.WantStatus,
			ExpectResponseLength: tt.WantResponseLength,
			ExpectError:          tt.WantError,
		}

		client := &http.Client{
			Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(roundTripper, tt.TracerOptions...),
		}

		response, err := client.Do(request)
		if err != nil && !tt.WantError {
			t.Fatal(err)
		}

		if response != nil && response.Body != nil {
			response.Body.Close()
		}
		span.Finish()
	}

	if ok := mytracelightClient.Flush(testutils.FlushTimeout()); !ok {
		t.Fatal("mytracelight.Flush timed out")
	}
	close(spansCh)

	var got [][]*mytracelight.Span
	for e := range spansCh {
		got = append(got, e)
	}

	optstrans := cmp.Options{
		cmpopts.IgnoreFields(
			mytracelight.Span{},
			"TraceID", "SpanID", "ParentSpanID", "StartTime", "EndTime",
			"mu", "parent", "sampleRate", "ctx", "dynamicSamplingContext", "recorder", "finishOnce", "contexts",
			"explicitSampled", "serializedTags", "serializedData", "serializationSafe",
		),
		testutils.EquateKeyValueStrings(),
	}
	for i, tt := range tests {
		gotSpans := got[i]

		if tt.WantSpan == nil {
			if len(gotSpans) > 0 {
				t.Errorf("Expected no span, got %+v", gotSpans)
			}
			continue
		}

		// The noopRoundTripper always returns a Content-Length response header,
		// which the default deny-list collects as span data.
		if !tt.WantError {
			tt.WantSpan.Data["http.response.header.content-length"] = strconv.Itoa(tt.WantResponseLength)
		}

		var foundMatch = false
		var diffs []string
		for _, gotSpan := range gotSpans {
			if diff := cmp.Diff(tt.WantSpan, gotSpan, optstrans); diff != "" {
				diffs = append(diffs, diff)
			} else {
				foundMatch = true
				break
			}
		}

		if !foundMatch {
			t.Errorf("Span mismatch (-want +got):\n%s", strings.Join(diffs, "\n"))
		}
	}
}

type bodyRoundTripper struct {
	responseBody    string
	responseHeaders map[string]string
}

func (b *bodyRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		_, _ = io.Copy(io.Discard, request.Body)
		_ = request.Body.Close()
	}
	header := http.Header{}
	for k, v := range b.responseHeaders {
		header.Set(k, v)
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        header,
		Body:          io.NopCloser(strings.NewReader(b.responseBody)),
		ContentLength: int64(len(b.responseBody)),
		Request:       request,
	}, nil
}

func TestDataCollectionCollectsHeadersAndBodies(t *testing.T) {
	tests := []struct {
		name           string
		dataCollection *mytracelight.DataCollection
		wantData       map[string]interface{}
		wantAbsent     []string
	}{
		{
			name:           "default collects and filters headers and bodies",
			dataCollection: &mytracelight.DataCollection{},
			wantData: map[string]interface{}{
				"http.request.header.authorization": "[Filtered]",
				"http.request.header.cookie":        "session=[Filtered]; theme=dark",
				"http.request.header.x-custom":      "custom-value",
				"http.request.body":                 `{"password":"[Filtered]","safe":"keep"}`,
				"http.response.header.content-type": "application/json",
				"http.response.header.set-cookie":   "session=[Filtered]; theme=dark",
			},
			wantAbsent: []string{"http.response.body"},
		},
		{
			name: "bodies disabled keeps headers but drops bodies",
			dataCollection: &mytracelight.DataCollection{
				HTTPBodies: []mytracelight.BodyType{},
			},
			wantData: map[string]interface{}{
				"http.request.header.cookie":        "session=[Filtered]; theme=dark",
				"http.request.header.x-custom":      "custom-value",
				"http.response.header.content-type": "application/json",
				"http.response.header.set-cookie":   "session=[Filtered]; theme=dark",
			},
			wantAbsent: []string{"http.request.body", "http.response.body"},
		},
		{
			name: "response headers disabled keeps request headers and bodies",
			dataCollection: &mytracelight.DataCollection{
				HTTPHeaders: &mytracelight.HeaderCollectionConfig{
					Request:  &mytracelight.KeyValueCollectionBehavior{},
					Response: &mytracelight.KeyValueCollectionBehavior{Mode: mytracelight.CollectionOff},
				},
			},
			wantData: map[string]interface{}{
				"http.request.header.authorization": "[Filtered]",
				"http.request.header.cookie":        "session=[Filtered]; theme=dark",
				"http.request.header.x-custom":      "custom-value",
				"http.request.body":                 `{"password":"[Filtered]","safe":"keep"}`,
			},
			wantAbsent: []string{
				"http.response.header.content-type",
				"http.response.body",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spansCh := make(chan []*mytracelight.Span, 1)
			mytracelightClient, err := mytracelight.NewClient(mytracelight.ClientOptions{
				EnableTracing:    true,
				TracesSampleRate: 1.0,
				DataCollection:   tt.dataCollection,
				BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
					spansCh <- event.Spans
					return event
				},
			})
			if err != nil {
				t.Fatal(err)
			}

			hub := mytracelight.NewHub(mytracelightClient, mytracelight.NewScope())
			ctx := mytracelight.SetHubOnContext(context.Background(), hub)
			span := mytracelight.StartSpan(ctx, "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
			ctx = span.Context()

			request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com/api",
				strings.NewReader(`{"password":"secret","safe":"keep"}`))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer secret")
			request.Header.Set("Cookie", "session=secret; theme=dark")
			request.Header.Set("X-Custom", "custom-value")

			responseBody := `{"token":"abc","data":"ok"}`
			roundTripper := &bodyRoundTripper{
				responseBody: responseBody,
				responseHeaders: map[string]string{
					"Content-Type": "application/json",
					"Set-Cookie":   "session=secret; theme=dark",
				},
			}
			client := &http.Client{Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(roundTripper)}

			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}

			// The caller must still be able to read the full, untouched body.
			gotBody, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if string(gotBody) != responseBody {
				t.Errorf("response body = %q, want %q", gotBody, responseBody)
			}

			span.Finish()
			if ok := mytracelightClient.Flush(testutils.FlushTimeout()); !ok {
				t.Fatal("mytracelight.Flush timed out")
			}
			close(spansCh)

			var got *mytracelight.Span
			for spans := range spansCh {
				for _, candidate := range spans {
					if candidate.Op == "http.client" {
						got = candidate
					}
				}
			}
			if got == nil {
				t.Fatal("missing http.client span")
			}

			for key, want := range tt.wantData {
				if diff := cmp.Diff(want, got.Data[key], testutils.EquateKeyValueStrings()); diff != "" {
					t.Errorf("span data[%q] mismatch (-want +got):\n%s", key, diff)
				}
			}
			for _, key := range tt.wantAbsent {
				if _, ok := got.Data[key]; ok {
					t.Errorf("span data[%q] should be absent, got %v", key, got.Data[key])
				}
			}
		})
	}
}

type headerRoundTripper struct {
	header http.Header
}

func (h *headerRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     h.header.Clone(),
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    request,
	}, nil
}

func TestSetCookieResponseHeadersPreserveAttributes(t *testing.T) {
	spansCh := make(chan []*mytracelight.Span, 1)
	mytracelightClient, err := mytracelight.NewClient(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		DataCollection:   &mytracelight.DataCollection{},
		BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			spansCh <- event.Spans
			return event
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	hub := mytracelight.NewHub(mytracelightClient, mytracelight.NewScope())
	ctx := mytracelight.SetHubOnContext(context.Background(), hub)
	span := mytracelight.StartSpan(ctx, "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
	ctx = span.Context()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/api", nil)
	if err != nil {
		t.Fatal(err)
	}

	header := http.Header{}
	header.Add("Set-Cookie", "sessionid=abc123; Path=/; HttpOnly")
	header.Add("Set-Cookie", "theme=dark; Password=hunter2; Path=/settings; Secure")
	client := &http.Client{Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(&headerRoundTripper{header: header})}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	span.Finish()
	if ok := mytracelightClient.Flush(testutils.FlushTimeout()); !ok {
		t.Fatal("mytracelight.Flush timed out")
	}
	close(spansCh)

	var got *mytracelight.Span
	for spans := range spansCh {
		for _, candidate := range spans {
			if candidate.Op == "http.client" {
				got = candidate
			}
		}
	}
	if got == nil {
		t.Fatal("missing http.client span")
	}

	want := "sessionid=[Filtered]; Path=/; HttpOnly, theme=dark; Password=[Filtered]; Path=/settings; Secure"
	if diff := cmp.Diff(want, got.Data["http.response.header.set-cookie"]); diff != "" {
		t.Errorf("span data[\"http.response.header.set-cookie\"] mismatch (-want +got):\n%s", diff)
	}
}

func TestIntegration_GlobalClientOptions(t *testing.T) {
	spansCh := make(chan []*mytracelight.Span, 1)

	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:           true,
		TracePropagationTargets: []string{"example.com"},
		TracesSampleRate:        1.0,
		BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			spansCh <- event.Spans
			return event
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx := mytracelight.SetHubOnContext(context.Background(), mytracelight.CurrentHub())
	span := mytracelight.StartSpan(ctx, "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
	ctx = span.Context()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}

	roundTripper := &noopRoundTripper{
		ExpectResponseStatus: 200,
		ExpectResponseLength: 48,
		ExpectError:          false,
	}

	client := &http.Client{
		Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(roundTripper),
	}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if response != nil && response.Body != nil {
		response.Body.Close()
	}
	span.Finish()

	if ok := mytracelight.Flush(testutils.FlushTimeout()); !ok {
		t.Fatal("mytracelight.Flush timed out")
	}
	close(spansCh)

	var got []*mytracelight.Span
	for e := range spansCh {
		got = append(got, e...)
	}

	optstrans := cmp.Options{
		cmpopts.IgnoreFields(
			mytracelight.Span{},
			"TraceID", "SpanID", "ParentSpanID", "StartTime", "EndTime",
			"mu", "parent", "sampleRate", "ctx", "dynamicSamplingContext", "recorder", "finishOnce", "contexts",
			"explicitSampled", "serializedTags", "serializedData", "serializationSafe",
		),
	}

	gotSpan := got[0]
	wantSpan := &mytracelight.Span{
		Data: map[string]interface{}{
			"http.fragment":                       string(""),
			"http.query":                          string(""),
			"http.request.method":                 string("POST"),
			"http.response.status_code":           int(200),
			"http.response_content_length":        int64(48),
			"http.response.header.content-length": string("48"),
			"server.address":                      string("example.com"),
			"server.port":                         string(""),
		},
		Description: "POST https://example.com",
		Op:          "http.client",
		Origin:      "manual",
		Sampled:     mytracelight.SampledTrue,
		Status:      mytracelight.SpanStatusOK,
	}

	if diff := cmp.Diff(wantSpan, gotSpan, optstrans); diff != "" {
		t.Errorf("Span mismatch (-want +got):\n%s", diff)
	}
}

func TestIntegration_NoParentSpan(t *testing.T) {
	spansCh := make(chan []*mytracelight.Span, 1)

	mytracelightClient, err := mytracelight.NewClient(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
			spansCh <- event.Spans
			return event
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	hub := mytracelight.NewHub(mytracelightClient, mytracelight.NewScope())
	ctx := mytracelight.SetHubOnContext(context.Background(), hub)

	request, err := http.NewRequestWithContext(ctx, "GET", "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}

	roundTripper := &noopRoundTripper{
		ExpectResponseStatus: 200,
		ExpectResponseLength: 0,
	}

	client := &http.Client{
		Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(roundTripper),
	}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	response.Body.Close()

	if ok := mytracelightClient.Flush(testutils.FlushTimeout()); !ok {
		t.Fatal("mytracelight.Flush timed out")
	}
	close(spansCh)

	var got [][]*mytracelight.Span
	for e := range spansCh {
		got = append(got, e)
	}

	// Expect no spans.
	if len(got) != 0 {
		t.Errorf("Expected no spans, got %d", len(got))
	}

	// Expect "Baggage" and "Mytracelight-Trace" headers.
	if value := response.Request.Header.Get("Baggage"); value != "" {
		t.Errorf(`Expected "Baggage" header to be empty, got %s`, value)
	}

	if value := response.Request.Header.Get("Mytracelight-Trace"); value == "" {
		t.Errorf(`Expected "Mytracelight-Trace" header, got %s`, value)
	}
}

func TestPropagateTraceparentHeader(t *testing.T) {
	err := mytracelight.Init(mytracelight.ClientOptions{
		EnableTracing:         true,
		TracesSampleRate:      1.0,
		PropagateTraceparent:  true,
		BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event { return event },
	})
	if err != nil {
		t.Fatal(err)
	}

	span := mytracelight.StartSpan(context.Background(), "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
	ctx := span.Context()

	request, err := http.NewRequestWithContext(ctx, "GET", "https://example.com/foo", nil)
	if err != nil {
		t.Fatal(err)
	}

	roundTripper := &noopRoundTripper{
		ExpectResponseStatus: 200,
		ExpectResponseLength: 0,
	}

	client := &http.Client{
		Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(roundTripper),
	}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.Body != nil {
		response.Body.Close()
	}
	span.Finish()

	traceparent := response.Request.Header.Get("traceparent")
	if traceparent == "" {
		t.Fatalf(`Expected "traceparent" header to be set`)
	}

	mytracelightTrace := response.Request.Header.Get("Mytracelight-Trace")
	if mytracelightTrace == "" {
		t.Fatalf(`Expected "Mytracelight-Trace" header to be set`)
	}

	if want := traceparentFromMyTraceLightTraceHeader(t, mytracelightTrace); traceparent != want {
		t.Fatalf(`Unexpected "traceparent" header value, got %q want %q`, traceparent, want)
	}
}

func TestRoundTripDoesNotMutateCallerRequest(t *testing.T) {
	mytracelightClient, err := mytracelight.NewClient(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	})
	if err != nil {
		t.Fatal(err)
	}

	hub := mytracelight.NewHub(mytracelightClient, mytracelight.NewScope())
	ctx := mytracelight.SetHubOnContext(context.Background(), hub)
	span := mytracelight.StartSpan(ctx, "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
	t.Cleanup(span.Finish)

	request, err := http.NewRequestWithContext(span.Context(), http.MethodGet, "https://example.com/foo", nil)
	if err != nil {
		t.Fatal(err)
	}

	roundTripper := &captureRoundTripper{}
	wrapped := mytracelighthttpclient.NewMyTraceLightRoundTripper(roundTripper)

	for i := 0; i < 3; i++ {
		response, err := wrapped.RoundTrip(request)
		if err != nil {
			t.Fatal(err)
		}
		if response.Body != nil {
			response.Body.Close()
		}
	}

	if got := request.Header.Values(mytracelight.MyTraceLightTraceHeader); len(got) != 0 {
		t.Fatalf("caller request mutated, got %d mytracelight-trace headers", len(got))
	}
	if got := request.Header.Values(mytracelight.MyTraceLightBaggageHeader); len(got) != 0 {
		t.Fatalf("caller request mutated, got %d baggage headers", len(got))
	}

	if len(roundTripper.requests) != 3 {
		t.Fatalf("got %d requests, want 3", len(roundTripper.requests))
	}

	for i, roundTripRequest := range roundTripper.requests {
		if roundTripRequest == request {
			t.Fatalf("round trip %d reused the caller request", i)
		}
		if got := len(roundTripRequest.Header.Values(mytracelight.MyTraceLightTraceHeader)); got != 1 {
			t.Fatalf("round trip %d got %d mytracelight-trace headers, want 1", i, got)
		}
		if got := len(roundTripRequest.Header.Values(mytracelight.MyTraceLightBaggageHeader)); got != 1 {
			t.Fatalf("round trip %d got %d baggage headers, want 1", i, got)
		}
	}
}

func TestDefaults(t *testing.T) {
	t.Run("Create a regular outgoing HTTP request with default NewMyTraceLightRoundTripper", func(t *testing.T) {
		roundTripper := mytracelighthttpclient.NewMyTraceLightRoundTripper(nil)
		client := &http.Client{Transport: roundTripper}

		res, err := client.Head("https://example.com")
		if err != nil {
			t.Error(err)
		}

		if res != nil && res.Body != nil {
			res.Body.Close()
		}
	})
}

func traceparentFromMyTraceLightTraceHeader(t *testing.T, mytracelightTrace string) string {
	t.Helper()

	traceParentContext, valid := mytracelight.ParseTraceParentContext([]byte(mytracelightTrace))
	if !valid {
		t.Fatalf("Invalid mytracelight-trace header: %q", mytracelightTrace)
	}

	traceFlags := "00"
	if traceParentContext.Sampled == mytracelight.SampledTrue {
		traceFlags = "01"
	}

	return fmt.Sprintf("00-%s-%s-%s", traceParentContext.TraceID.String(), traceParentContext.ParentSpanID.String(), traceFlags)
}

func TestDataCollectionFiltersQuerySpanData(t *testing.T) {
	tests := []struct {
		name           string
		dataCollection *mytracelight.DataCollection
		requestURL     string
		wantData       map[string]interface{}
		wantDesc       string
	}{
		{
			name:       "filters sensitive query values",
			requestURL: "https://example.com/foo?page=1&token=secret#readme",
			wantData: map[string]interface{}{
				"http.fragment":                       "readme",
				"http.query":                          "page=1&token=[Filtered]",
				"http.request.method":                 "GET",
				"http.response.status_code":           200,
				"http.response_content_length":        int64(0),
				"http.response.header.content-length": "0",
				"server.address":                      "example.com",
				"server.port":                         "",
			},
			wantDesc: "GET https://example.com/foo?page=1&token=[Filtered]#readme",
		},
		{
			name: "omits query values when disabled",
			dataCollection: &mytracelight.DataCollection{
				QueryParams: &mytracelight.KeyValueCollectionBehavior{Mode: mytracelight.CollectionOff},
			},
			requestURL: "https://example.com/foo?page=1&token=secret#readme",
			wantData: map[string]interface{}{
				"http.fragment":                       "readme",
				"http.request.method":                 "GET",
				"http.response.status_code":           200,
				"http.response_content_length":        int64(0),
				"http.response.header.content-length": "0",
				"server.address":                      "example.com",
				"server.port":                         "",
			},
			wantDesc: "GET https://example.com/foo#readme",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spansCh := make(chan []*mytracelight.Span, 1)
			mytracelightClient, err := mytracelight.NewClient(mytracelight.ClientOptions{
				EnableTracing:    true,
				TracesSampleRate: 1.0,
				DataCollection:   tt.dataCollection,
				BeforeSendTransaction: func(event *mytracelight.Event, _ *mytracelight.EventHint) *mytracelight.Event {
					spansCh <- event.Spans
					return event
				},
			})
			if err != nil {
				t.Fatal(err)
			}

			hub := mytracelight.NewHub(mytracelightClient, mytracelight.NewScope())
			ctx := mytracelight.SetHubOnContext(context.Background(), hub)
			span := mytracelight.StartSpan(ctx, "fake_parent", mytracelight.WithTransactionName("Fake Parent"))
			ctx = span.Context()

			request, err := http.NewRequestWithContext(ctx, http.MethodGet, tt.requestURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			client := &http.Client{Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(&noopRoundTripper{ExpectResponseStatus: http.StatusOK})}
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			span.Finish()

			if ok := mytracelightClient.Flush(testutils.FlushTimeout()); !ok {
				t.Fatal("mytracelight.Flush timed out")
			}
			close(spansCh)

			var got *mytracelight.Span
			for spans := range spansCh {
				for _, candidate := range spans {
					if candidate.Op == "http.client" {
						got = candidate
						break
					}
				}
			}
			if got == nil {
				t.Fatal("missing http.client span")
			}
			if diff := cmp.Diff(tt.wantData, got.Data, testutils.EquateKeyValueStrings()); diff != "" {
				t.Fatalf("span data mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantDesc, got.Description, testutils.EquateKeyValueStrings()); diff != "" {
				t.Fatalf("span description mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestTracePropagationTargets(t *testing.T) {
	previousClient := mytracelight.CurrentHub().Client()
	t.Cleanup(func() { mytracelight.CurrentHub().BindClient(previousClient) })

	for _, globalTargets := range []bool{false, true} {
		for _, parentSpan := range []bool{false, true} {
			for _, propagateTraceparent := range []bool{false, true} {
				for _, tt := range []struct {
					name            string
					targets         []string
					wantPropagation bool
				}{
					{name: "default", wantPropagation: true},
					{name: "empty", targets: []string{}, wantPropagation: true},
					{name: "matching", targets: []string{"other.example", "example.com"}, wantPropagation: true},
					{name: "nonmatching", targets: []string{"internal.service.local"}},
				} {
					t.Run(fmt.Sprintf("%s/global=%t/parent=%t/traceparent=%t", tt.name, globalTargets, parentSpan, propagateTraceparent), func(t *testing.T) {
						opts := mytracelight.ClientOptions{
							EnableTracing:        true,
							TracesSampleRate:     1,
							PropagateTraceparent: propagateTraceparent,
						}
						var tracerOptions []mytracelighthttpclient.MyTraceLightRoundTripTracerOption
						if globalTargets {
							opts.TracePropagationTargets = tt.targets
						} else {
							tracerOptions = append(tracerOptions, mytracelighthttpclient.WithTracePropagationTargets(tt.targets))
						}
						fixture := mytracelighttest.NewFixture(t, mytracelighttest.WithGlobal(), mytracelighttest.WithClientOptions(opts))
						ctx := fixture.NewContext(context.Background())
						var transaction *mytracelight.Span
						if parentSpan {
							transaction = mytracelight.StartTransaction(ctx, "outgoing request")
							ctx = transaction.Context()
						}
						request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/foo", nil)
						require.NoError(t, err)
						transport := &captureRoundTripper{}
						client := &http.Client{Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(transport, tracerOptions...)}
						response, err := client.Do(request)
						require.NoError(t, err)
						require.NoError(t, response.Body.Close())
						require.Len(t, transport.requests, 1)
						headers := transport.requests[0].Header
						assert.Equal(t, tt.wantPropagation, headers.Get(mytracelight.MyTraceLightTraceHeader) != "")
						assert.Equal(t, tt.wantPropagation, len(headers.Values(mytracelight.MyTraceLightBaggageHeader)) != 0)
						assert.Equal(t, tt.wantPropagation && propagateTraceparent, headers.Get(mytracelight.TraceparentHeader) != "")
						assert.Empty(t, request.Header)

						if transaction != nil {
							transaction.Finish()
						}
						fixture.Flush()
						events := fixture.Events()
						if !parentSpan {
							assert.Empty(t, events)
							return
						}
						require.Len(t, events, 1)
						assert.Equal(t, "transaction", events[0].Type)
						require.Len(t, events[0].Spans, 1)
						span := events[0].Spans[0]
						assert.Equal(t, "http.client", span.Op)
						assert.Equal(t, "GET https://example.com/foo", span.Description)
						assert.Equal(t, transaction.SpanID, span.ParentSpanID)
						assert.Equal(t, mytracelight.SpanStatusOK, span.Status)
						assert.Equal(t, http.StatusOK, span.Data["http.response.status_code"])
						assert.False(t, span.EndTime.IsZero())
					})
				}
			}
		}
	}
}
