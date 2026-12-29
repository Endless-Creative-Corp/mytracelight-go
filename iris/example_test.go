package mytracelightiris_test

import (
	"context"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightiris "github.com/Endless-Creative-Corp/mytracelight-go/iris"
	"github.com/kataras/iris/v12"
)

func ExampleGetSpanFromContext() {
	app := iris.New()
	app.Use(mytracelightiris.New(mytracelightiris.Options{}))
	app.Get("/", func(ctx iris.Context) {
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
}
