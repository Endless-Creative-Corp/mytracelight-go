<p align="center">
  <b>MyTraceLight</b>
  <br />
</p>

# Official MyTraceLight Negroni Handler for MyTraceLight-go SDK

**go.dev:** https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go/negroni

**Example:** https://github.com/Endless-Creative-Corp/mytracelight-go/tree/main/_examples/negroni

## Installation

```sh
go get github.com/Endless-Creative-Corp/mytracelight-go/negroni
```

```go
import (
    "fmt"
    "net/http"

    "github.com/Endless-Creative-Corp/mytracelight-go"
    mytracelightnegroni "github.com/Endless-Creative-Corp/mytracelight-go/negroni"
    "github.com/urfave/negroni"
)

// To initialize MyTraceLight's handler, you need to initialize MyTraceLight itself beforehand
if err := mytracelight.Init(mytracelight.ClientOptions{
    Dsn: "your-public-dsn",
}); err != nil {
    fmt.Printf("MyTraceLight initialization failed: %v\n", err)
}

// Then create your app
app := negroni.Classic()

// Once it's done, you can attach the handler as one of your middleware
app.Use(mytracelightnegroni.New(mytracelightnegroni.Options{}))

// Set up routes
mux := http.NewServeMux()

mux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
    fmt.Fprintf(w, "Hello world!")
})

app.UseHandler(mux)

// And run it
http.ListenAndServe(":3000", app)
```

## Configuration

`mytracelightnegroni` accepts a struct of `Options` that allows you to configure how the handler will behave.

Currently it respects 3 options:

```go
// Whether MyTraceLight should repanic after recovery, in most cases it should be set to true,
// as negroni.Classic includes its own Recovery middleware that handles http responses.
Repanic         bool
// Whether you want to block the request before moving forward with the response.
// Because Negroni's default `Recovery` handler doesn't restart the application,
// it's safe to either skip this option or set it to `false`.
WaitForDelivery bool
// Timeout for the event delivery requests.
Timeout         time.Duration
```

## Usage

`mytracelightnegroni` attaches an instance of `*mytracelight.Hub` (https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go#Hub) to the request's context, which makes it available throughout the rest of the request's lifetime.
You can access it by using the `mytracelight.GetHubFromContext()` method on the request itself in any of your proceeding middleware and routes.
And it should be used instead of the global `mytracelight.CaptureMessage`, `mytracelight.CaptureException`, or any other calls, as it keeps the separation of data between the requests.

**Keep in mind that `*mytracelight.Hub` won't be available in middleware attached before to `mytracelightnegroni`!**

```go
app := negroni.Classic()

app.Use(mytracelightnegroni.New(mytracelightnegroni.Options{
    Repanic: true,
}))

app.Use(negroni.HandlerFunc(func(rw http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
    hub := mytracelight.GetHubFromContext(r.Context())
    hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
    next(rw, r)
}))

mux := http.NewServeMux()

mux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
    hub := mytracelight.GetHubFromContext(r.Context())
    hub.WithScope(func(scope *mytracelight.Scope) {
        scope.SetTag("unwantedQuery", "someQueryDataMaybe")
        hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
    })
    rw.WriteHeader(http.StatusOK)
})

mux.HandleFunc("/foo", func(rw http.ResponseWriter, r *http.Request) {
    // mytracelightnagroni handler will catch it just fine. Also, because we attached "someRandomTag"
    // in the middleware before, it will be sent through as well
    panic("y tho")
})

app.UseHandler(mux)

http.ListenAndServe(":3000", app)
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

## Using Negroni's `PanicHandlerFunc` Option

Negroni provides an option called `PanicHandlerFunc`, which lets you "plug-in" to its default `Recovery` middleware.

`mytracelightnegroni` exports a very barebones implementation, which utilizes it, so if you don't need anything else than just reporting panics to MyTraceLight,
you can use it instead, as it's just one line of code!

You can still use `BeforeSend` and event processors to modify data before delivering it to MyTraceLight, using this method as well.

```go
app := negroni.New()

recovery := negroni.NewRecovery()
recovery.PanicHandlerFunc = mytracelightnegroni.PanicHandlerFunc

app.Use(recovery)

mux := http.NewServeMux()
mux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
    panic("y tho")
})

app.UseHandler(mux)

http.ListenAndServe(":3000", app)
```
