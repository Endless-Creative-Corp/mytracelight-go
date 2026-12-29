<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight fasthttp Handler for MyTraceLight-go SDK

**go.dev:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/fasthttp

**Example:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/fasthttp

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/fasthttp
```

```go
import (
	"fmt"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfasthttp "github.com/Endless-Creative-Corp/mytracelight-go/fasthttp"
)

// To initialize MyTraceLight's handler, you need to initialize MyTraceLight itself beforehand
if err := mytracelight.Init(mytracelight.ClientOptions{
	Dsn: "your-public-dsn",
}); err != nil {
	fmt.Printf("MyTraceLight initialization failed: %v\n", err)
}

// Create an instance of mytracelightfasthttp
mytracelightHandler := mytracelightfasthttp.New(mytracelightfasthttp.Options{})

// Once it's done, you can attach the handler as one of your middlewares
fastHTTPHandler := mytracelightHandler.Handle(func(ctx *fasthttp.RequestCtx) {
	panic("y tho")
})

fmt.Println("Listening and serving HTTP on :3000")

// And run it
if err := fasthttp.ListenAndServe(":3000", fastHTTPHandler); err != nil {
	panic(err)
}
```

## Configuration

`mytracelightfasthttp` accepts a struct of `Options` that allows you to configure how the handler will behave.

Currently it respects 3 options:

```go
// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to false,
// as fasthttp doesn't include it's own Recovery handler.
Repanic bool
// WaitForDelivery configures whether you want to block the request before moving forward with the response.
// Because fasthttp doesn't include it's own `Recovery` handler, it will restart the application,
// and event won't be delivered otherwise.
WaitForDelivery bool
// Timeout for the event delivery requests.
Timeout time.Duration
```

## Usage

`mytracelightfasthttp` attaches an instance of `*mytracelight.Hub` (https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go#Hub) to the request's context, which makes it available throughout the rest of the request's lifetime.
You can access it by using the `mytracelightfasthttp.GetHubFromContext()` method on the context itself in any of your proceeding middleware and routes.
And it should be used instead of the global `mytracelight.CaptureMessage`, `mytracelight.CaptureException`, or any other calls, as it keeps the separation of data between the requests.

**Keep in mind that `*mytracelight.Hub` won't be available in middleware attached before to `mytracelightfasthttp`!**

```go
func enhanceMyTraceLightEvent(handler fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		if hub := mytracelightfasthttp.GetHubFromContext(ctx); hub != nil {
			hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
		}
		handler(ctx)
	}
}

// Later in the code
mytracelightHandler := mytracelightfasthttp.New(mytracelightfasthttp.Options{
	Repanic: true,
	WaitForDelivery: true,
})

defaultHandler := func(ctx *fasthttp.RequestCtx) {
	if hub := mytracelightfasthttp.GetHubFromContext(ctx); hub != nil {
		hub.WithScope(func(scope *mytracelight.Scope) {
			scope.SetTag("unwantedQuery", "someQueryDataMaybe")
			hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
		})
	}
	ctx.SetStatusCode(fasthttp.StatusOK)
}

fooHandler := enhanceMyTraceLightEvent(func(ctx *fasthttp.RequestCtx) {
	panic("y tho")
})

fastHTTPHandler := func(ctx *fasthttp.RequestCtx) {
	switch string(ctx.Path()) {
	case "/foo":
		fooHandler(ctx)
	default:
		defaultHandler(ctx)
	}
}

fmt.Println("Listening and serving HTTP on :3000")

if err := fasthttp.ListenAndServe(":3000", mytracelightHandler.Handle(fastHTTPHandler)); err != nil {
	panic(err)
}
```

### Accessing Context in `BeforeSend` callback

```go
mytracelight.Init(mytracelight.ClientOptions{
	Dsn: "your-public-dsn",
	BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
		if hint.Context != nil {
			if ctx, ok := hint.Context.Value(mytracelight.RequestContextKey).(*fasthttp.RequestCtx); ok {
				// You have access to the original Context if it panicked
				fmt.Println(string(ctx.Request.Host()))
			}
		}
		return event
	},
})
```
