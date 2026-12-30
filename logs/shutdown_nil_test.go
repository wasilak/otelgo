package logs

import (
	"context"
	"testing"

	sdk "go.opentelemetry.io/otel/sdk/log"
)

// A defer Shutdown after a failed Init passes a nil provider.
func TestShutdownNilProvider(t *testing.T) {
	var p *sdk.LoggerProvider
	if err := Shutdown(context.Background(), p); err != nil {
		t.Fatalf("Shutdown(nil) = %v, want nil", err)
	}
}
