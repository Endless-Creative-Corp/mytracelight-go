package main

import (
	"fmt"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightgin "github.com/Endless-Creative-Corp/mytracelight-go/gin"
	"github.com/gin-gonic/gin"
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
		// mytracelightgin handler will catch it just fine, and because we attached "someRandomTag"
		// in the middleware before, it will be sent through as well
		panic("y tho")
	})

	_ = app.Run(":3000")
}
