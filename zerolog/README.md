<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight Zerolog Writer for MyTraceLight-Go SDK

**Go.dev Documentation:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/zerolog  
**Example Usage:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/zerolog

## Overview

This package provides a writer for the [Zerolog](https://github.com/rs/zerolog) logger, enabling seamless integration with [MyTraceLight](https://mytracelight.my.id). With this writer, logs at specific levels can be captured as MyTraceLight events, while others can be added as breadcrumbs for enhanced context.

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/zerolog
```

## Usage

```go
package main

import (
	"time"

	"github.com/rs/zerolog"
	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightzerolog "github.com/Endless-Creative-Corp/mytracelight-go/zerolog"
)

func main() {
	// Initialize MyTraceLight
	err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "your-public-dsn",
	})
	if err != nil {
		panic(err)
	}
	defer mytracelight.Flush(2 * time.Second)

	// Configure MyTraceLight Zerolog Writer
	writer, err := mytracelightzerolog.New(mytracelightzerolog.Config{
		ClientOptions: mytracelight.ClientOptions{
			Dsn:   "your-public-dsn",
			Debug: true,
		},
		Options: mytracelightzerolog.Options{
			Levels:         []zerolog.Level{zerolog.ErrorLevel, zerolog.FatalLevel},
			FlushTimeout:   3 * time.Second,
			WithBreadcrumbs: true,
		},
	})
	if err != nil {
		panic(err)
	}
	defer writer.Close()

	// Initialize Zerolog
	logger := zerolog.New(writer).With().Timestamp().Logger()

	// Example Logs
	logger.Info().Msg("This is an info message")           // Breadcrumb
	logger.Error().Msg("This is an error message")         // Captured as an event
	logger.Fatal().Msg("This is a fatal message")          // Captured as an event and flushes
}
```

## Configuration

The `mytracelightzerolog.New` function accepts a `mytracelightzerolog.Config` struct, which allows for the following configuration options:

- `ClientOptions`: A struct of `mytracelight.ClientOptions` that allows you to configure how the MyTraceLight client will behave.
- `Options`: A struct of `mytracelightzerolog.Options` that allows you to configure how the MyTraceLight Zerolog writer will behave.

The `mytracelightzerolog.Options` struct allows you to configure the following:

- `Levels`: An array of `zerolog.Level` that defines which log levels should be sent to MyTraceLight.
- `FlushTimeout`: A `time.Duration` that defines how long to wait before flushing events.
- `WithBreadcrumbs`: A `bool` that enables or disables adding logs as breadcrumbs for contextual logging. Non-event logs will appear as breadcrumbs in MyTraceLight.

## Notes

- Always call `Flush` or `FlushWithContext` to ensure all events are sent to MyTraceLight before program termination