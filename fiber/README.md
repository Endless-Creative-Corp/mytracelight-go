<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight fiber Handler for MyTraceLight-go SDK

**Godoc:** https://godoc.org/github.com/enrichoalkalas01/mytracelight-go/fiber

**Example:** https://github.com/enrichoalkalas01/mytracelight-go/tree/main/example/fiber

## Installation

```sh
go get github.com/enrichoalkalas01/mytracelight-go/fiber
```

```go
import (
	"fmt"
	"github.com/gofiber/fiber/v2"
	"github.com/enrichoalkalas01/mytracelight-go"
	mytracelightfiber "github.com/enrichoalkalas01/mytracelight-go/fiber"
	"github.com/gofiber/fiber/v2/utils"
)
```

To initialize MyTraceLight's handler, you need to initialize MyTraceLight itself beforehand

```go
if err := mytracelight.Init(mytracelight.ClientOptions{
	Dsn: "your-public-dsn",
}); err != nil {
	fmt.Printf("MyTraceLight initialization failed: %v\n", err)
}

// Create an instance of mytracelightfiber
mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{})

// Once it's done, you can attach the handler as one of your middlewares
app := fiber.New()

app.Use(mytracelightHandler)

// And run it
app.Listen(":3000")
```

## Configuration

`mytracelightfiber` accepts a struct of `Options` that allows you to configure how the handler will behave.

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

`mytracelightfiber` attaches an instance of `*mytracelight.Hub` (https://godoc.org/github.com/enrichoalkalas01/mytracelight-go#Hub) to the request's context, which makes it available throughout the rest of the request's lifetime.
You can access it by using the `mytracelightfiber.GetHubFromContext()` method on the context itself in any of your proceeding middleware and routes.
And it should be used instead of the global `mytracelight.CaptureMessage`, `mytracelight.CaptureException`, or any other calls, as it keeps the separation of data between the requests.

**Keep in mind that `*mytracelight.Hub` won't be available in middleware attached before to `mytracelightfiber`!**

```go
// Later in the code
mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{
    Repanic:         true,
    WaitForDelivery: true,
})

enhanceMyTraceLightEvent := func(ctx *fiber.Ctx) {
    if hub := mytracelightfiber.GetHubFromContext(ctx); hub != nil {
        hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
    }
    ctx.Next()
}

app := fiber.New()

app.Use(mytracelightHandler)

app.All("/foo", enhanceMyTraceLightEvent, func(ctx *fiber.Ctx) {
    panic("y tho")
})

app.All("/", func(ctx *fiber.Ctx) {
    if hub := mytracelightfiber.GetHubFromContext(ctx); hub != nil {
        hub.WithScope(func(scope *mytracelight.Scope) {
            scope.SetTag("unwantedQuery", "someQueryDataMaybe")
            hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
        })
    }
    ctx.Status(fiber.StatusOK)
})

app.Listen(":3000")
```

### Accessing Context in `BeforeSend` callback

```go
mytracelight.Init(mytracelight.ClientOptions{
	Dsn: "your-public-dsn",
	BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
		if hint.Context != nil {
			if ctx, ok := hint.Context.Value(mytracelight.RequestContextKey).(*fiber.Ctx); ok {
				// You have access to the original Context if it panicked
				fmt.Println(ctx.Hostname())
			}
		}
		return event
	},
})
```
