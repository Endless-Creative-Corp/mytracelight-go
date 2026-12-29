package crosstest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightecho "github.com/Endless-Creative-Corp/mytracelight-go/echo"
	mytracelightfasthttp "github.com/Endless-Creative-Corp/mytracelight-go/fasthttp"
	mytracelightfiber "github.com/Endless-Creative-Corp/mytracelight-go/fiber"
	mytracelightfiberv3 "github.com/Endless-Creative-Corp/mytracelight-go/fiberv3"
	mytracelightgin "github.com/Endless-Creative-Corp/mytracelight-go/gin"
	mytracelighthttp "github.com/Endless-Creative-Corp/mytracelight-go/http"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/mytracelighttest"
	mytracelightiris "github.com/Endless-Creative-Corp/mytracelight-go/iris"
	mytracelightnegroni "github.com/Endless-Creative-Corp/mytracelight-go/negroni"
	"github.com/gin-gonic/gin"
	"github.com/gofiber/fiber/v2"
	fiberv3 "github.com/gofiber/fiber/v3"
	"github.com/kataras/iris/v12"
	"github.com/labstack/echo/v5"
	"github.com/urfave/negroni/v3"
	"github.com/valyala/fasthttp"
)

func sendSignals(ctx context.Context, identifier string, logger mytracelight.Logger, meter mytracelight.Meter) {
	hub := mytracelight.GetHubFromContext(ctx)
	hub.CaptureException(errors.New(identifier + " manual error"))
	logger.Info().WithCtx(ctx).Emit(identifier + " linked log")
	meter.WithCtx(ctx).Count(identifier+".linked.metric", 1)
	panic(identifier + " panic")
}

func requireRequestSignalsLinked(t *testing.T, events []*mytracelight.Event, traceID mytracelight.TraceID, spanID mytracelight.SpanID, identifier string) {
	t.Helper()
	requireLinked(t, events,
		linkedErrorEvent(traceID, spanID, identifier+" manual error"),
		linkedErrorEvent(traceID, spanID, identifier+" panic"),
		linkedLogEvent(traceID, spanID, identifier+" linked log"),
		linkedMetricEvent(traceID, spanID, identifier+".linked.metric", 1),
	)
}

func TestHTTPFamilyIntegrationsLinkManualErrorsLogsMetricsAndPanicsToOTel(t *testing.T) {
	t.Parallel()
	otelCtx, traceID, spanID := fixedOTelContext()

	t.Run("http", func(t *testing.T) {
		t.Parallel()
		mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
			const identifier = "http"
			baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
			logger := mytracelight.NewLogger(baseCtx)
			meter := mytracelight.NewMeter(baseCtx)
			handler := mytracelighthttp.New(mytracelighthttp.Options{WaitForDelivery: true}).HandleFunc(func(_ http.ResponseWriter, r *http.Request) {
				sendSignals(r.Context(), identifier, logger, meter)
			})

			req := httptest.NewRequest(http.MethodGet, "http://example.com/test", nil)
			req = req.WithContext(mytracelight.SetHubOnContext(otelCtx, f.Hub))
			handler.ServeHTTP(httptest.NewRecorder(), req)

			f.Flush()
			requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
		}, otelOpts()...)
	})

	t.Run("gin", func(t *testing.T) {
		t.Parallel()
		mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
			const identifier = "gin"
			baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
			logger := mytracelight.NewLogger(baseCtx)
			meter := mytracelight.NewMeter(baseCtx)
			gin.SetMode(gin.ReleaseMode)
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Request = c.Request.WithContext(mytracelight.SetHubOnContext(otelCtx, f.Hub))
				c.Next()
			})
			router.Use(mytracelightgin.New(mytracelightgin.Options{WaitForDelivery: true}))
			router.GET("/test", func(c *gin.Context) {
				sendSignals(c.Request.Context(), identifier, logger, meter)
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			router.ServeHTTP(httptest.NewRecorder(), req)

			f.Flush()
			requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
		}, otelOpts()...)
	})

	t.Run("echo", func(t *testing.T) {
		t.Parallel()
		mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
			const identifier = "echo"
			baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
			logger := mytracelight.NewLogger(baseCtx)
			meter := mytracelight.NewMeter(baseCtx)
			e := echo.New()
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c *echo.Context) error {
					mytracelightecho.SetHubOnContext(c, f.Hub)
					c.SetRequest(c.Request().WithContext(mytracelight.SetHubOnContext(otelCtx, f.Hub)))
					return next(c)
				}
			})
			e.Use(mytracelightecho.New(mytracelightecho.Options{WaitForDelivery: true}))
			e.GET("/test", func(c *echo.Context) error {
				sendSignals(c.Request().Context(), identifier, logger, meter)
				return nil
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			e.ServeHTTP(httptest.NewRecorder(), req)

			f.Flush()
			requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
		}, otelOpts()...)
	})

	t.Run("negroni", func(t *testing.T) {
		t.Parallel()
		mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
			const identifier = "negroni"
			baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
			logger := mytracelight.NewLogger(baseCtx)
			meter := mytracelight.NewMeter(baseCtx)
			n := negroni.New()
			n.Use(negroni.HandlerFunc(func(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
				next(w, r.WithContext(mytracelight.SetHubOnContext(otelCtx, f.Hub)))
			}))
			n.Use(mytracelightnegroni.New(mytracelightnegroni.Options{WaitForDelivery: true}))
			n.UseHandler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				sendSignals(r.Context(), identifier, logger, meter)
			}))

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			n.ServeHTTP(httptest.NewRecorder(), req)

			f.Flush()
			requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
		}, otelOpts()...)
	})

	t.Run("iris", func(t *testing.T) {
		t.Parallel()
		mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
			const identifier = "iris"
			baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
			logger := mytracelight.NewLogger(baseCtx)
			meter := mytracelight.NewMeter(baseCtx)
			app := iris.New()
			app.Use(func(ctx iris.Context) {
				ctx.ResetRequest(ctx.Request().WithContext(mytracelight.SetHubOnContext(otelCtx, f.Hub)))
				ctx.Next()
			})
			app.Use(mytracelightiris.New(mytracelightiris.Options{WaitForDelivery: true}))
			app.Get("/test", func(ctx iris.Context) {
				sendSignals(ctx.Request().Context(), identifier, logger, meter)
			})

			if err := app.Build(); err != nil {
				t.Fatalf("iris build: %v", err)
			}
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			app.ServeHTTP(httptest.NewRecorder(), req)

			f.Flush()
			requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
		}, otelOpts()...)
	})

	// fiber uses app.Test which starts a real fasthttp listener that leaks
	// background goroutines (updateServerDate), so it cannot run inside a
	// synctest bubble.
	t.Run("fiber", func(t *testing.T) {
		t.Parallel()
		f := mytracelighttest.NewFixture(t, otelOpts()...)
		const identifier = "fiber"
		baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
		logger := mytracelight.NewLogger(baseCtx)
		meter := mytracelight.NewMeter(baseCtx)
		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.SetUserContext(mytracelight.SetHubOnContext(otelCtx, f.Hub))
			mytracelightfiber.SetHubOnContext(c, f.Hub)
			return c.Next()
		})
		app.Use(mytracelightfiber.New(mytracelightfiber.Options{WaitForDelivery: true}))
		app.Get("/test", func(c *fiber.Ctx) error {
			sendSignals(c.UserContext(), identifier, logger, meter)
			return nil
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Host = "example.com"
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("fiber request: %v", err)
		}
		defer resp.Body.Close()

		f.Flush()
		requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
	})

	t.Run("fiberv3", func(t *testing.T) {
		t.Parallel()
		f := mytracelighttest.NewFixture(t, otelOpts()...)
		const identifier = "fiberv3"
		baseCtx := mytracelight.SetHubOnContext(context.Background(), f.Hub)
		logger := mytracelight.NewLogger(baseCtx)
		meter := mytracelight.NewMeter(baseCtx)
		app := fiberv3.New()
		app.Use(func(c fiberv3.Ctx) error {
			c.SetContext(mytracelight.SetHubOnContext(otelCtx, f.Hub))
			mytracelightfiberv3.SetHubOnContext(c, f.Hub)
			return c.Next()
		})
		app.Use(mytracelightfiberv3.New(mytracelightfiberv3.Options{WaitForDelivery: true}))
		app.Get("/test", func(c fiberv3.Ctx) error {
			sendSignals(c.Context(), identifier, logger, meter)
			return nil
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Host = "example.com"
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("fiberv3 request: %v", err)
		}
		defer resp.Body.Close()

		f.Flush()
		requireRequestSignalsLinked(t, f.Events(), traceID, spanID, identifier)
	})
}

func TestFastHTTPOTelValidationGap(t *testing.T) {
	_ = mytracelightfasthttp.New
	_ = fasthttp.RequestCtx{}
	t.Skip("fasthttp does not preserve a standard request context that the OTel integration can resolve automatically today")
}
