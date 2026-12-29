package crosstest

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/mytracelighttest"
	mytracelightlogrus "github.com/Endless-Creative-Corp/mytracelight-go/logrus"
	mytracelightslog "github.com/Endless-Creative-Corp/mytracelight-go/slog"
	mytracelightzap "github.com/Endless-Creative-Corp/mytracelight-go/zap"
	"github.com/sirupsen/logrus"
	"go.uber.org/zap"
)

type noopContextKey struct{}

func TestLogrusLogHookLinksOTelTrace(t *testing.T) {
	t.Parallel()
	mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
		otelCtx, traceID, spanID := fixedOTelContext()

		logger := logrus.New()
		logger.AddHook(mytracelightlogrus.NewLogHookFromClient([]logrus.Level{logrus.InfoLevel}, f.Client))
		logger.WithContext(context.WithValue(otelCtx, noopContextKey{}, "noop")).Info("logrus linked log")

		f.Flush()
		requireLinked(t, f.Events(), linkedLogEvent(traceID, spanID, "logrus linked log"))
	}, otelOpts()...)
}

func TestSlogLinksOTelTrace(t *testing.T) {
	t.Parallel()
	mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
		otelCtx, traceID, spanID := fixedOTelContext()

		baseCtx := context.Background()
		baseCtx = mytracelight.SetHubOnContext(baseCtx, f.Hub)
		handler := mytracelightslog.Option{}.NewMyTraceLightHandler(baseCtx)
		logger := slog.New(handler)
		logger.InfoContext(mytracelight.SetHubOnContext(otelCtx, f.Hub), "slog linked log")

		f.Flush()
		requireLinked(t, f.Events(), linkedLogEvent(traceID, spanID, "slog linked log"))
	}, otelOpts()...)
}

func TestZapLinksOTelTrace(t *testing.T) {
	t.Parallel()
	mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
		otelCtx, traceID, spanID := fixedOTelContext()

		logger := zap.New(mytracelightzap.NewMyTraceLightCore(mytracelight.SetHubOnContext(otelCtx, f.Hub), mytracelightzap.Option{}))
		logger.Info("zap linked log")

		f.Flush()
		requireLinked(t, f.Events(), linkedLogEvent(traceID, spanID, "zap linked log"))
	}, otelOpts()...)
}
