package main

import (
	"context"
	"fmt"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn:   "https://hello@example.com/1337",
		Debug: true,
	})

	mytracelight.CaptureMessage("Event #1")
	mytracelight.CaptureMessage("Event #2")
	mytracelight.CaptureMessage("Event #3")

	go func() {
		mytracelight.CaptureMessage("Event #4")
		mytracelight.CaptureMessage("Event #5")
	}()

	fmt.Println("=> Flushing transport buffer")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*2)
	defer cancel()

	if mytracelight.FlushWithContext(ctx) {
		fmt.Println("=> All queued events delivered!")
	} else {
		fmt.Println("=> Flush timeout reached")
	}
}
