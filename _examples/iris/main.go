package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightiris "github.com/Endless-Creative-Corp/mytracelight-go/iris"
	"github.com/kataras/iris/v12"
)

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "",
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
		Debug:            true,
		AttachStacktrace: true,
	})

	app := iris.Default()

	app.Use(mytracelightiris.New(mytracelightiris.Options{
		Repanic: true,
	}))

	app.Use(func(ctx iris.Context) {
		if hub := mytracelightiris.GetHubFromContext(ctx); hub != nil {
			hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
		}
		ctx.Next()
	})

	app.Get("/", func(ctx iris.Context) {
		if hub := mytracelightiris.GetHubFromContext(ctx); hub != nil {
			hub.WithScope(func(scope *mytracelight.Scope) {
				scope.SetTag("unwantedQuery", "someQueryDataMaybe")
				hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
			})
		}

		expensiveThing := func(ctx context.Context) {
			span := mytracelight.StartSpan(ctx, "expensive_thing")
			defer span.Finish()

			// do resource intensive thing
		}

		// Acquire transaction on current hub that's created by the SDK.
		// Be careful, it might be a nil value if you didn't set up mytracelightiris middleware.
		mytracelightSpan := mytracelightiris.GetSpanFromContext(ctx)
		// Pass in the `.Context()` method from `*mytracelight.Span` struct.
		// The `context.Context` instance inherits the context from `iris.Context`.
		expensiveThing(mytracelightSpan.Context())

		ctx.StatusCode(http.StatusOK)
	})

	app.Get("/foo", func(ctx iris.Context) {
		// mytracelightiris handler will catch it just fine, and because we attached "someRandomTag"
		// in the middleware before, it will be sent through as well
		panic("y tho")
	})

	_ = app.Run(iris.Addr(":3000"))
}
