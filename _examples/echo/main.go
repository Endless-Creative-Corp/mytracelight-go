package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightecho "github.com/Endless-Creative-Corp/mytracelight-go/echo"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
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

	app := echo.New()

	app.Use(middleware.Logger())
	app.Use(middleware.Recover())

	app.Use(mytracelightecho.New(mytracelightecho.Options{
		Repanic: true,
	}))

	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx echo.Context) error {
			if hub := mytracelightecho.GetHubFromContext(ctx); hub != nil {
				hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
			}
			return next(ctx)
		}
	})

	app.GET("/", func(ctx echo.Context) error {
		if hub := mytracelightecho.GetHubFromContext(ctx); hub != nil {
			hub.WithScope(func(scope *mytracelight.Scope) {
				scope.SetTag("unwantedQuery", "someQueryDataMaybe")
				hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
			})
		}

		expensiveThing := func(ctx context.Context) error {
			span := mytracelight.StartTransaction(ctx, "expensive_thing")
			defer span.Finish()
			// do resource intensive thing
			return nil
		}

		// Acquire transaction on current hub that's created by the SDK.
		// Be careful, it might be a nil value if you didn't set up mytracelightecho middleware.
		mytracelightSpan := mytracelightecho.GetSpanFromContext(ctx)
		// Pass in the `.Context()` method from `*mytracelight.Span` struct.
		// The `context.Context` instance inherits the context from `echo.Context`.
		err := expensiveThing(mytracelightSpan.Context())
		if err != nil {
			return err
		}

		return ctx.String(http.StatusOK, "Hello, World!")
	})

	app.GET("/foo", func(ctx echo.Context) error {
		// mytracelightecho handler will catch it just fine, and because we attached "someRandomTag"
		// in the middleware before, it will be sent through as well
		panic("y tho")
	})

	app.Logger.Fatal(app.Start(":3000"))
}
