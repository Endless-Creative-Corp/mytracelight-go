package main

import (
	"context"
	"fmt"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfasthttp "github.com/Endless-Creative-Corp/mytracelight-go/fasthttp"
	"github.com/valyala/fasthttp"
)

func enhanceMyTraceLightEvent(handler fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		if hub := mytracelightfasthttp.GetHubFromContext(ctx); hub != nil {
			hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
		}

		expensiveThing := func(ctx context.Context) error {
			span := mytracelight.StartTransaction(ctx, "expensive_thing")
			defer span.Finish()
			// do resource intensive thing
			return nil
		}

		// Acquire transaction on current hub that's created by the SDK.
		// Be careful, it might be a nil value if you didn't set up mytracelightecho middleware.
		mytracelightSpan := mytracelightfasthttp.GetSpanFromContext(ctx)
		// Pass in the `.Context()` method from `*mytracelight.Span` struct.
		// The `context.Context` instance inherits the context from `echo.Context`.
		err := expensiveThing(mytracelightSpan.Context())
		if err != nil {
			mytracelight.CaptureException(err)
		}

		handler(ctx)
	}
}

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "",
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			if hint.Context != nil {
				if ctx, ok := hint.Context.Value(mytracelight.RequestContextKey).(*fasthttp.RequestCtx); ok {
					// You have access to the original Context if it panicked
					fmt.Println(string(ctx.Request.Host()))
				}
			}
			fmt.Println(event)
			return event
		},
		Debug:            true,
		AttachStacktrace: true,
	})

	mytracelightHandler := mytracelightfasthttp.New(mytracelightfasthttp.Options{})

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
}
