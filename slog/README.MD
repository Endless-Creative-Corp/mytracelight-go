<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight Integration for slog

**Go.dev Documentation:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/slog
**Example Usage:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/slog

---

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/slog

```

## Usage

```go
package main

import (
	"context"
	"log/slog"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightslog "github.com/Endless-Creative-Corp/mytracelight-go/slog"
)

func main() {
	// Initialize MyTraceLight
	err := mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "your-public-dsn",
		Debug: true,
	})
	if err != nil {
		panic(err)
	}
	defer mytracelight.Flush(5 * time.Second)

	ctx := context.Background()
	handler := mytracelightslog.Option{
		LogLevel: []slog.Level{slog.LevelWarn, slog.LevelInfo, slog.LevelError, mytracelightslog.LevelFatal},
	}.NewMyTraceLightHandler(ctx)
	logger := slog.New(handler)

	// Example logging
	logger.Info("This will be sent to MyTraceLight as a log")
	logger.Error("An error occurred", "user", "test-user")
	// These will be ignored
	logger.Debug("This will be ignored")
}
```

## Configuration

The slog-mytracelight package offers several options to customize how logs are handled and sent to MyTraceLight. These are specified through the Option struct:

- `LogLevel`: Slice of specific levels to send `Log` entries to MyTraceLight. Defaults to `[]slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError, LevelFatal}`.

- `AttrFromContext`: Functions to extract additional attributes from the context.

- `AddSource`: Include file/line source info in MyTraceLight log attributes. Defaults to `false`.

- `ReplaceAttr`:  Allows modification or filtering of attributes before sending to MyTraceLight.


### Example Customization

```go
handler := slogMyTraceLight.Option{
	LogLevel: []slog.Level{slog.LevelWarn, slog.LevelError, mytracelightslog.LevelFatal},
	AddSource: true,
}.NewMyTraceLightHandler(ctx)
```
## Notes

- Always call `Flush` or `FlushWithContext` to ensure all logs are sent to MyTraceLight before program termination
