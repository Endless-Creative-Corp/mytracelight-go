package main

import (
	"context"
	"errors"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightzap "github.com/Endless-Creative-Corp/mytracelight-go/zap"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func main() {
	// Initialize MyTraceLight with logs enabled
	err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "your-mytracelight-dsn",
	})
	if err != nil {
		panic(err)
	}
	defer mytracelight.Flush(2 * time.Second)

	// Create the MyTraceLight core
	ctx := context.Background()
	mytracelightCore := mytracelightzap.NewMyTraceLightCore(ctx, mytracelightzap.Option{
		Level: []zapcore.Level{ // define capture levels
			zapcore.InfoLevel,
			zapcore.WarnLevel,
			zapcore.ErrorLevel,
		},
		AddCaller: true,
	})

	logger := zap.New(mytracelightCore)
	logger.Info("Application started",
		zap.String("version", "1.0.0"),
		zap.String("environment", "production"),
	)

	logger.Warn("High memory usage",
		zap.Float64("usage_percent", 85.5),
	)

	logger.Error("Database connection failed",
		zap.Error(errors.New("connection timeout")),
		zap.String("host", "db.example.com"),
	)
}
