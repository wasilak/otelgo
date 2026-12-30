package tracing

import (
	"context"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wasilak/otelgo/common"
	"github.com/wasilak/otelgo/internal/testcollector"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

type setupFunc func(ctx context.Context, res *resource.Resource, interval time.Duration, tlsCfg *common.TLSConfig) (*sdkmetric.MeterProvider, error)

var setups = []struct {
	name  string
	setup setupFunc
	label string
}{
	{"host", setupHostMetrics, "host"},
	{"runtime", setupRuntimeMetrics, "runtime"},
}

// Init starts metric readers it cannot return, so the collectors used by the Init tests live until the end of the run.
var (
	sharedHTTP = sync.OnceValue(func() *testcollector.HTTP { return testcollector.NewHTTP(&runCleanup, false) })
	sharedTLS  = sync.OnceValue(func() *testcollector.HTTP { return testcollector.NewHTTP(&runCleanup, true) })
)

// startSetup runs a setup function and shuts the returned provider down when the test ends.
func startSetup(t *testing.T, s setupFunc, interval time.Duration) {
	t.Helper()

	provider, err := s(t.Context(), resource.Empty(), interval, nil)
	if err != nil {
		t.Fatalf("setup error = %v", err)
	}
	t.Cleanup(func() { _ = provider.Shutdown(context.WithoutCancel(t.Context())) })
}

// eventually polls cond until it holds or the deadline passes.
func eventually(t *testing.T, cond func() bool, msg string) {
	t.Helper()

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}

	t.Fatal(msg)
}

func TestSetupMetricsExports(t *testing.T) {
	for _, s := range setups {
		t.Run(s.name+"/http", func(t *testing.T) {
			collector, path := testcollector.NewHTTP(t, false), "/v1/metrics/"+s.name+"-http"
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)

			startSetup(t, s.setup, 20*time.Millisecond)

			eventually(t, func() bool { return collector.Seen(path) }, "no metrics export over HTTP")
		})

		t.Run(s.name+"/https custom CA", func(t *testing.T) {
			collector, path := testcollector.NewHTTP(t, true), "/v1/metrics/"+s.name+"-https"
			caPath := filepath.Join(t.TempDir(), "ca.pem")
			pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: collector.Certificate().Raw})
			if err := os.WriteFile(caPath, pemBytes, 0o600); err != nil {
				t.Fatal(err)
			}

			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)
			t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caPath)

			startSetup(t, s.setup, 20*time.Millisecond)

			eventually(t, func() bool { return collector.Seen(path) }, "no metrics export over HTTPS")
		})

		t.Run(s.name+"/grpc", func(t *testing.T) {
			collector := testcollector.NewGRPC(t)
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "grpc")
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL)
			t.Setenv("OTEL_EXPORTER_OTLP_INSECURE", "true")

			startSetup(t, s.setup, 20*time.Millisecond)

			eventually(t, func() bool {
				return collector.Seen("/opentelemetry.proto.collector.metrics.v1.MetricsService/Export")
			}, "no metrics export over gRPC")
		})
	}
}

func TestSetupMetricsReturnsErrorOnBadTLS(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "conflicting settings",
			env:  map[string]string{"OTEL_EXPORTER_OTLP_INSECURE": "true", "OTEL_EXPORTER_OTLP_CERTIFICATE": "ca.pem"},
			want: "invalid TLS configuration",
		},
		{
			name: "unreadable CA",
			env:  map[string]string{"OTEL_EXPORTER_OTLP_CERTIFICATE": "/definitely/missing/ca.pem"},
			want: "failed to build TLS config",
		},
	}

	for _, s := range setups {
		for _, tt := range tests {
			t.Run(s.name+"/"+tt.name, func(t *testing.T) {
				for k, v := range tt.env {
					t.Setenv(k, v)
				}

				provider, err := s.setup(t.Context(), resource.Empty(), time.Second, nil)
				if err == nil {
					_ = provider.Shutdown(context.WithoutCancel(t.Context()))
					t.Fatal("expected an error")
				}
				if provider != nil {
					t.Error("provider must be nil on error")
				}
				if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), s.label) {
					t.Errorf("error = %q, want it to mention %q and %q", err, tt.want, s.label)
				}
			})
		}
	}
}
