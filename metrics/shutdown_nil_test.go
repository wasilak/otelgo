package metrics

import (
	"context"
	"testing"

	sdk "go.opentelemetry.io/otel/sdk/metric"
)

// A defer Shutdown after a failed Init passes a nil provider.
func TestShutdownNilProvider(t *testing.T) {
	var p *sdk.MeterProvider
	if err := Shutdown(context.Background(), p); err != nil {
		t.Fatalf("Shutdown(nil) = %v, want nil", err)
	}
}
