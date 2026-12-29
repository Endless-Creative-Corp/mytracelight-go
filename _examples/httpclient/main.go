package main

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelighthttpclient "github.com/Endless-Creative-Corp/mytracelight-go/httpclient"
)

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn:              "",
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			fmt.Println(event)
			return event
		},
		BeforeSendTransaction: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			fmt.Println(event)
			return event
		},
		Debug: true,
	})

	// With custom HTTP client
	ctx := mytracelight.SetHubOnContext(context.Background(), mytracelight.CurrentHub().Clone())
	httpClient := &http.Client{
		Transport: mytracelighthttpclient.NewMyTraceLightRoundTripper(nil),
	}

	err := getExamplePage(ctx, httpClient)
	if err != nil {
		panic(err)
	}
}

func getExamplePage(ctx context.Context, httpClient *http.Client) error {
	span := mytracelight.StartSpan(ctx, "getExamplePage")
	ctx = span.Context()
	defer span.Finish()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com", nil)
	if err != nil {
		return err
	}

	response, err := httpClient.Do(request)
	if err != nil {
		return err
	}
	defer func() {
		if response.Body != nil {
			_ = response.Body.Close()
		}
	}()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	fmt.Println(string(body))

	return nil
}
