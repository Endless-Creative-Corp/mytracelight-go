<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight Gin Handler for MyTraceLight-go SDK

**go.dev:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/gin

**Example:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/gin

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/gin
```

```go
import (
    "fmt"
    "net/http"

    "github.com/Endless-Creative-Corp/mytracelight-go"
    mytracelightgin "github.com/Endless-Creative-Corp/mytracelight-go/gin"
    "github.com/gin-gonic/gin"
)

// To initialize MyTraceLight's handler, you need to initialize MyTraceLight itself beforehand
if err := mytracelight.Init(mytracelight.ClientOptions{
    Dsn: "your-public-dsn",
}); err != nil {
    fmt.Printf("MyTraceLight initialization failed: %v\n", err)
}

// Then create your app
app := gin.Default()

// Once it's done, you can attach the handler as one of your middleware
app.Use(mytracelightgin.New(mytracelightgin.Options{}))

// Set up routes
app.GET("/", func(ctx gin.Context) {
    ctx.String(http.StatusOK, "Hello world!")
})

// And run it
app.Run(":3000")
```

## Configuration

`mytracelightgin` accepts a struct of `Options` that allows you to configure how the handler will behave.

Currently it respects 3 options:

```go
// Whether MyTraceLight should repanic after recovery, in most cases it should be set to true,
// as gin.Default includes its own Recovery middleware that handles http responses.
Repanic         bool
// Whether you want to block the request before moving forward with the response.
// Because Gin's default `Recovery` handler doesn't restart the application,
// it's safe to either skip this option or set it to `false`.
WaitForDelivery bool
// Timeout for the event delivery requests.
Timeout         time.Duration
```

## Usage

`mytracelightgin` attaches an instance of `*mytracelight.Hub` (https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go#Hub) to the `*gin.Context`, which makes it available throughout the rest of the request's lifetime.
You can access it by using the `mytracelightgin.GetHubFromContext()` method on the context itself in any of your proceeding middleware and routes.
And it should be used instead of the global `mytracelight.CaptureMessage`, `mytracelight.CaptureException`, or any other calls, as it keeps the separation of data between the requests.

**Keep in mind that `*mytracelight.Hub` won't be available in middleware attached before to `mytracelightgin`!**

```go
app := gin.Default()

app.Use(mytracelightgin.New(mytracelightgin.Options{
    Repanic: true,
}))

app.Use(func(ctx *gin.Context) {
    if hub := mytracelightgin.GetHubFromContext(ctx); hub != nil {
        hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
    }
    ctx.Next()
})

app.GET("/", func(ctx *gin.Context) {
    if hub := mytracelightgin.GetHubFromContext(ctx); hub != nil {
        hub.WithScope(func(scope *mytracelight.Scope) {
            scope.SetTag("unwantedQuery", "someQueryDataMaybe")
            hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
        })
    }
    ctx.Status(http.StatusOK)
})

app.GET("/foo", func(ctx *gin.Context) {
    // mytracelightgin handler will catch it just fine. Also, because we attached "someRandomTag"
    // in the middleware before, it will be sent through as well
    panic("y tho")
})

app.Run(":3000")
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
