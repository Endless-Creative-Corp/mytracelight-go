package main

import (
	"fmt"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightfiber "github.com/Endless-Creative-Corp/mytracelight-go/fiber"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/utils"
)

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "",
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			if hint.Context != nil {
				if ctx, ok := hint.Context.Value(mytracelight.RequestContextKey).(*fiber.Ctx); ok {
					// You have access to the original Context if it panicked
					fmt.Println(utils.CopyString(ctx.Hostname()))
				}
			}
			fmt.Println(event)
			return event
		},
		Debug:            true,
		AttachStacktrace: true,
	})

	// Later in the code
	mytracelightHandler := mytracelightfiber.New(mytracelightfiber.Options{
		Repanic:         true,
		WaitForDelivery: true,
	})

	enhanceMyTraceLightEvent := func(ctx *fiber.Ctx) error {
		if hub := mytracelightfiber.GetHubFromContext(ctx); hub != nil {
			hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
		}
		return ctx.Next()
	}

	app := fiber.New()

	app.Use(mytracelightHandler)

	app.All("/foo", enhanceMyTraceLightEvent, func(c *fiber.Ctx) error {
		panic("y tho")
	})

	app.All("/", func(ctx *fiber.Ctx) error {
		if hub := mytracelightfiber.GetHubFromContext(ctx); hub != nil {
			hub.WithScope(func(scope *mytracelight.Scope) {
				scope.SetTag("unwantedQuery", "someQueryDataMaybe")
				hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
			})
		}
		return ctx.SendStatus(fiber.StatusOK)
	})

	if err := app.Listen(":3000"); err != nil {
		panic(err)
	}
}
