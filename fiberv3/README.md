<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight Fiber v3 Handler for MyTraceLight-go SDK

**Godoc:** https://godoc.org/github.com/Endless-Creative-Corp/mytracelight-go/fiberv3

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/fiberv3
```

```go
import (
	"fmt"
	fiber "github.com/gofiber/fiber/v3"
	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfiber "github.com/Endless-Creative-Corp/mytracelight-go/fiberv3"
)
```

To initialize MyTraceLight's handler, you need to initialize MyTraceLight itself beforehand.

```go
if err := mytracelight.Init(mytracelight.ClientOptions{
	Dsn: "your-public-dsn",
}); err != nil {
	fmt.Printf("MyTraceLight initialization failed: %v\n", err)
}

mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{})

app := fiber.New()
app.Use(mytracelightHandler)
app.Listen(":3000")
```

## Configuration

`mytracelightfiber` accepts a struct of `Options` that allows you to configure how the handler will behave.

```go
// Repanic configures whether MyTraceLight should repanic after recovery, in most cases it should be set to false,
// as fasthttp doesn't include its own Recovery handler.
Repanic bool
// WaitForDelivery configures whether you want to block the request before moving forward with the response.
// Because fasthttp doesn't include its own `Recovery` handler, it will restart the application,
// and event won't be delivered otherwise.
WaitForDelivery bool
// Timeout for the event delivery requests.
Timeout time.Duration
```

## Usage

`mytracelightfiber` attaches an instance of `*mytracelight.Hub` to the request context, which makes it available throughout the rest of the request's lifetime.
You can access it by using `mytracelightfiber.GetHubFromContext()` in any subsequent middleware and routes.

**Keep in mind that `*mytracelight.Hub` won't be available in middleware attached before `mytracelightfiber`.**

```go
mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{
	Repanic:         true,
	WaitForDelivery: true,
})

enhanceMyTraceLightEvent := func(ctx fiber.Ctx) error {
	if hub := mytracelightfiber.GetHubFromContext(ctx); hub != nil {
		hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
	}
	return ctx.Next()
}

app := fiber.New()
app.Use(mytracelightHandler)

app.All("/foo", enhanceMyTraceLightEvent, func(ctx fiber.Ctx) error {
	panic("y tho")
})

app.All("/", func(ctx fiber.Ctx) error {
	if hub := mytracelightfiber.GetHubFromContext(ctx); hub != nil {
		hub.WithScope(func(scope *mytracelight.Scope) {
			scope.SetTag("unwantedQuery", "someQueryDataMaybe")
			hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
		})
	}
	return ctx.SendStatus(fiber.StatusOK)
})

app.Listen(":3000")
```

### Accessing Context in `BeforeSend` callback

```go
mytracelight.Init(mytracelight.ClientOptions{
	Dsn: "your-public-dsn",
	BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
		if hint.Context != nil {
			if ctx, ok := hint.Context.Value(mytracelight.RequestContextKey).(fiber.Ctx); ok {
				fmt.Println(ctx.Hostname())
			}
		}
		return event
	},
})
```
