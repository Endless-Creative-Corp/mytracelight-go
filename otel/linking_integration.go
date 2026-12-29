package mytracelightotel

import (
	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/otel/internal/common"
)

type integration struct{}

// NewOtelIntegration registers OpenTelemetry linking with MyTraceLight.
//
// It links captured MyTraceLight errors, logs, and metrics to the active
// OpenTelemetry trace when a context carrying an active OTel span is used.
func NewOtelIntegration() mytracelight.Integration {
	return integration{}
}

func (integration) Name() string {
	return "OTel"
}

func (integration) SetupOnce(client *mytracelight.Client) {
	client.SetExternalContextTraceResolver(common.ResolveTraceContext)
}
