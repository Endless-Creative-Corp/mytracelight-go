package mytracelightecho_test

import (
	"context"
	"net/http"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightecho "github.com/Endless-Creative-Corp/mytracelight-go/echo"
	"github.com/labstack/echo/v5"
)

func ExampleGetSpanFromContext() {
	router := echo.New()
	router.Use(mytracelightecho.New(mytracelightecho.Options{}))
	router.GET("/", func(c *echo.Context) error {
		expensiveThing := func(ctx context.Context) error {
			span := mytracelight.StartTransaction(ctx, "expensive_thing")
			defer span.Finish()
			// do resource intensive thing
			return nil
		}

		// Acquire transaction on current hub that's created by the SDK.
		// Be careful, it might be a nil value if you didn't set up mytracelightecho middleware.
		mytracelightSpan := mytracelightecho.GetSpanFromContext(c)
		// Pass in the `.Context()` method from `*mytracelight.Span` struct.
		// The `context.Context` instance inherits the context from `echo.Context`.
		err := expensiveThing(mytracelightSpan.Context())
		if err != nil {
			return err
		}

		return c.NoContent(http.StatusOK)
	})
}
