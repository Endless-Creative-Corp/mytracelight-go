package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"log/slog"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightslog "github.com/Endless-Creative-Corp/mytracelight-go/slog"
)

func main() {
	err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn:           "",
		EnableTracing: false,
	})
	if err != nil {
		log.Fatal(err)
	}

	defer mytracelight.Flush(2 * time.Second)

	ctx := context.Background()
	handler := mytracelightslog.Option{
		LogLevel: []slog.Level{slog.LevelWarn, slog.LevelInfo, slog.LevelError, mytracelightslog.LevelFatal},
	}.NewMyTraceLightHandler(ctx)
	logger := slog.New(handler)
	logger = logger.With("release", "v1.0.0")

	logger.
		With(
			slog.Group("user",
				slog.String("id", "user-123"),
				slog.Time("created_at", time.Now()),
			),
		).
		With("environment", "dev").
		With("error", fmt.Errorf("an error")).
		Error("a message")
}
