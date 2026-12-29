# MyTraceLight Zap Integration

This package provides a [zap](https://github.com/uber-go/zap) `Core` implementation that sends logs to MyTraceLight.

## Installation

```bash
go get github.com/Endless-Creative-Corp/mytracelight-go/zap
```

## Usage

```go
package main

import (
    "context"
    "time"

    "github.com/Endless-Creative-Corp/mytracelight-go"
    mytracelightzap "github.com/Endless-Creative-Corp/mytracelight-go/zap"
    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"
)

func main() {
    // Initialize MyTraceLight with logs enabled
    err := mytracelight.Init(mytracelight.ClientOptions{
        Dsn:        "your-mytracelight-dsn",
    })
    if err != nil {
        panic(err)
    }
    defer mytracelight.Flush(2 * time.Second)

    // Create the MyTraceLight core
    ctx := context.Background()
    mytracelightCore := mytracelightzap.NewMyTraceLightCore(ctx, mytracelightzap.Option{
        Level: []zapcore.Level{
            zapcore.InfoLevel,
            zapcore.WarnLevel,
            zapcore.ErrorLevel,
        },
        AddCaller: true,
    })

    // Create a zap logger with the MyTraceLight core
    logger := zap.New(mytracelightCore)

    // Log messages will be sent to MyTraceLight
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
```

## Using with Multiple Cores (Tee)

A common pattern is to log to both the console and MyTraceLight. Use `zapcore.NewTee` to combine multiple cores:

```go
package main

import (
    "context"
    "os"
    "time"

    "github.com/Endless-Creative-Corp/mytracelight-go"
    mytracelightzap "github.com/Endless-Creative-Corp/mytracelight-go/zap"
    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"
)

func main() {
    // Initialize MyTraceLight
    mytracelight.Init(mytracelight.ClientOptions{
        Dsn:        "your-mytracelight-dsn",
    })
    defer mytracelight.Flush(2 * time.Second)

    // Create encoder config
    encoderConfig := zap.NewProductionEncoderConfig()
    encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

    // Console core - logs everything to stdout
    consoleEncoder := zapcore.NewConsoleEncoder(encoderConfig)
    consoleCore := zapcore.NewCore(
        consoleEncoder,
        zapcore.AddSync(os.Stdout),
        zapcore.DebugLevel,
    )

    // MyTraceLight core - only sends Warn and above to MyTraceLight
    ctx := context.Background()
    mytracelightCore := mytracelightzap.NewMyTraceLightCore(ctx, mytracelightzap.Option{
        Level: []zapcore.Level{
            zapcore.WarnLevel,
            zapcore.ErrorLevel,
        },
    })

    // Combine cores
    combinedCore := zapcore.NewTee(consoleCore, mytracelightCore)

    // Create logger with caller info
    logger := zap.New(combinedCore, zap.AddCaller())

    // Debug goes to console only
    logger.Debug("Debug message - console only")

    // Warn goes to both console and MyTraceLight
    logger.Warn("Warning message - console and MyTraceLight")
}
```

## Configuration Options

### Option struct

| Field          | Type              | Description                                | Default                          |
| -------------- | ----------------- | ------------------------------------------ | -------------------------------- |
| `Level`        | `[]zapcore.Level` | Zap levels to capture and send to MyTraceLight   | All levels (Debug through Fatal) |
| `AddCaller`    | `bool`            | Include caller info (file, line, function) | `false`                          |
| `FlushTimeout` | `time.Duration`   | How long to wait when syncing/flushing     | 5 seconds                        |

## Context and Tracing

The MyTraceLight core respects the context passed during initialization. If you have MyTraceLight tracing enabled, logs will be associated with the current span.

### Option 1: Pass context when creating the core

```go
ctx := context.Background()

// Start a transaction
span := mytracelight.StartSpan(ctx, "operation.name")
defer span.Finish()

// Create logger with the span's context
ctx = span.Context()
mytracelightCore := mytracelightzap.NewMyTraceLightCore(ctx, mytracelightzap.Option{})
logger := zap.New(mytracelightCore)

// This log will be associated with the transaction
logger.Info("Processing started")
```

### Option 2: Use the Context() helper for dynamic trace propagation

If you need to propagate different contexts for different log calls, use the `Context()` helper with `logger.With()`:

```go
// Create logger with base context
mytracelightCore := mytracelightzap.NewMyTraceLightCore(context.Background(), mytracelightzap.Option{})
logger := zap.New(mytracelightCore)

// Start a transaction
span := mytracelight.StartTransaction(ctx, "operation.name")
defer span.Finish()

// Create a logger scoped to this transaction
scopedLogger := logger.With(mytracelightzap.Context(span.Context()))

// These logs will be associated with the transaction
scopedLogger.Info("Processing started")
scopedLogger.Info("Processing completed")
```

## Notes

- This integration only sends logs to MyTraceLight (not events/errors). For error reporting, use the main `mytracelight-go` package.
- Call `mytracelight.Flush()` before your application exits to ensure all logs are sent.
