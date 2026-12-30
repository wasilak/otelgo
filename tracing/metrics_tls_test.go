package tracing

import (
	"context"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wasilak/otelgo/internal"
	"github.com/wasilak/otelgo/internal/testcollector"
)

// Host and runtime metrics must use Config.TLS, not only the environment.
func TestInitMetricsUseConfigTLS(t *testing.T) {
	for _, kind := range []string{"host", "runtime"} {
		t.Run(kind, func(t *testing.T) {
			collector := testcollector.NewHTTP(t, true)
			path := "/v1/metrics"

			caPath := filepath.Join(t.TempDir(), "ca.pem")
			pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: collector.Certificate().Raw})
			if err := os.WriteFile(caPath, pemBytes, 0o600); err != nil {
				t.Fatal(err)
			}

			t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", testcollector.NewHTTP(t, false).URL)
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)

			cfg := Config{
				HostMetricsEnabled:    kind == "host",
				RuntimeMetricsEnabled: kind == "runtime",
				TLS:                   &internal.TLSConfig{CACertPath: caPath},
			}
			cfg.HostMetricsInterval, cfg.RuntimeMetricsInterval = 20*time.Millisecond, 20*time.Millisecond

			ctx, provider, err := Init(t.Context(), cfg)
			if err != nil {
				t.Fatalf("Init() error = %v", err)
			}
			t.Cleanup(func() { _ = Shutdown(context.WithoutCancel(ctx), provider) })

			eventually(t, func() bool { return collector.Seen(path) }, "metrics did not reach the HTTPS collector with the CA from Config.TLS")
		})
	}
}
