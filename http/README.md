<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight net/http Handler for MyTraceLight-go SDK

**go.dev:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/http

**Example:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/http

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/http
```

```go
import (
    "fmt"
    "net/http"

    "github.com/Endless-Creative-Corp/mytracelight-go"
    mytracelighthttp "github.com/Endless-Creative-Corp/mytracelight-go/http"
)

// To initialize MyTraceLight's handler, you need to initialize MyTraceLight itself beforehand
if err := mytracelight.Init(mytracelight.ClientOptions{
    Dsn: "your-public-dsn",
}); err != nil {
    fmt.Printf("MyTraceLight initialization failed: %v\n", err)
}

// Create an instance of mytracelighthttp
mytracelightHandler := mytracelighthttp.New(mytracelighthttp.Options{})

// Once it's done, you can setup routes and attach the handler as one of your middleware
http.Handle("/", mytracelightHandler.Handle(&handler{}))
http.HandleFunc("/foo", mytracelightHandler.HandleFunc(func(rw http.ResponseWriter, r *http.Request) {
    panic("y tho")
}))

fmt.Println("Listening and serving HTTP on :3000")

// And run it
if err := http.ListenAndServe(":3000", nil); err != nil {
    panic(err)
}
```

## Configuration

`mytracelighthttp` accepts a struct of `Options` that allows you to configure how the handler will behave.

Currently it respects 3 options:

```go
// Whether MyTraceLight should repanic after recovery, in most cases it should be set to true,
// and you should gracefully handle http responses.
Repanic         bool
// Whether you want to block the request before moving forward with the response.
// Useful, when you want to restart the process after it panics.
WaitForDelivery bool
// Timeout for the event delivery requests.
Timeout         time.Duration
```

## Usage

`mytracelighthttp` attaches an instance of `*mytracelight.Hub` (https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go#Hub) to the request's context, which makes it available throughout the rest of the request's lifetime.
You can access it by using the `mytracelight.GetHubFromContext()` method on the request itself in any of your proceeding middleware and routes.
And it should be used instead of the global `mytracelight.CaptureMessage`, `mytracelight.CaptureException`, or any other calls, as it keeps the separation of data between the requests.

**Keep in mind that `*mytracelight.Hub` won't be available in middleware attached before to `mytracelighthttp`!**

```go
type handler struct{}

func (h *handler) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if hub := mytracelight.GetHubFromContext(r.Context()); hub != nil {
		hub.WithScope(func(scope *mytracelight.Scope) {
			scope.SetTag("unwantedQuery", "someQueryDataMaybe")
			hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
		})
	}
	rw.WriteHeader(http.StatusOK)
}

func enhanceMyTraceLightEvent(handler http.HandlerFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		if hub := mytracelight.GetHubFromContext(r.Context()); hub != nil {
			hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
		}
		handler(rw, r)
	}
}

// Later in the code

mytracelightHandler := mytracelighthttp.New(mytracelighthttp.Options{
    Repanic: true,
})

http.Handle("/", mytracelightHandler.Handle(&handler{}))
http.HandleFunc("/foo", mytracelightHandler.HandleFunc(
    enhanceMyTraceLightEvent(func(rw http.ResponseWriter, r *http.Request) {
        panic("y tho")
    }),
))

fmt.Println("Listening and serving HTTP on :3000")

if err := http.ListenAndServe(":3000", nil); err != nil {
    panic(err)
}
```

### Accessing Request in `BeforeSend` callback

```go
mytracelight.Init(mytracelight.ClientOptions{
    Dsn: "your-public-dsn",
    BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
        if hint.Context != nil {
            if req, ok := hint.Context.Value(mytracelight.RequestContextKey).(*http.Request); ok {
                // You have access to the original Request here
            }
        }

        return event
    },
})
```
