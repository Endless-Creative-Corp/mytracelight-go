<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight Logrus Hook for MyTraceLight-go SDK

**Go.dev Documentation:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/logrus  
**Example Usage:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/logrus

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/logrus
```

## Usage

```go
import (
	"fmt"
	"os"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightlogrus "github.com/Endless-Creative-Corp/mytracelight-go/logrus"
)

func main() {
	// Initialize Logrus
	logger := logrus.New()

	// Log DEBUG and higher level logs to STDERR
	logger.Level = logrus.DebugLevel
	logger.Out = os.Stderr

	// send logs on InfoLevel and above
	logHook, err := mytracelightlogrus.NewLogHook(
		[]logrus.Level{
			logrus.InfoLevel,
			logrus.ErrorLevel,
			logrus.FatalLevel,
			logrus.PanicLevel,
		},
		mytracelight.ClientOptions{
			Dsn: "your-public-dsn",
			BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
				if hint.Context != nil {
					if req, ok := hint.Context.Value(mytracelight.RequestContextKey).(*http.Request); ok {
						// You have access to the original Request
						fmt.Println(req)
					}
				}
				fmt.Println(event)
				return event
			},
			// need to have logs enabled
			Debug:            true,
			AttachStacktrace: true,
		})

	if err != nil {
		panic(err)
	}
	defer logHook.Flush(5 * time.Second)
	logger.AddHook(logHook)

	// Flushes before calling os.Exit(1) when using logger.Fatal
	// (else all defers are not called, and MyTraceLight does not have time to send the log)
	logrus.RegisterExitHandler(func() {
		logHook.Flush(5 * time.Second)
	})

    // Log a InfoLevel entry STDERR which is sent as a log to MyTraceLight
    logger.Infof("Application has started")

	// Log an error to STDERR which is also sent to MyTraceLight as a log
	logger.Errorf("oh no!")

	// Log a fatal error to STDERR, which sends a log to MyTraceLight and terminates the application
	logger.Fatalf("can't continue...")
	
    // Example of logging with attributes
	logger.WithField("user", "test-user").Error("An error occurred")
}
```

## Configuration

The `mytracelightlogrus` package accepts an array of `logrus.Level` and a struct of `mytracelight.ClientOptions` that allows you to configure how the hook will behave.
The `logrus.Level` array defines which log levels should be sent to MyTraceLight.

In addition, the Hook returned by `mytracelightlogrus.New` can be configured with the following options:

- Fallback Functionality: Configure a fallback for handling errors during log transmission.

```go
mytracelightHook.Fallback = func(entry *logrus.Entry, err error) {
    // Handle error
}
```

- Setting default tags for all events sent to MyTraceLight

```go
mytracelightHook.AddTags(map[string]string{
    "key": "value",
})
```

- Using `hubProvider` for Scoped MyTraceLight Hubs

The hubProvider allows you to configure the MyTraceLight hook to use a custom MyTraceLight hub. This can be particularly useful when you want to scope logs to specific goroutines or operations, enabling more precise grouping and context in MyTraceLight.

You can set a custom hubProvider function using the SetHubProvider method:

```go
mytracelightHook.SetHubProvider(func() *mytracelight.Hub {
    // Create or return a specific MyTraceLight hub
    return mytracelight.NewHub(mytracelight.GetCurrentHub().Client(), mytracelight.NewScope())
})
```

This ensures that logs from specific contexts or threads use the appropriate MyTraceLight hub and scope.


## Notes

- Always call `Flush` or `FlushWithContext` to ensure all logs are sent to MyTraceLight before program termination
