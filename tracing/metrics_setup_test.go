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

	"go.opentelemetry.io/otel/sdk/resource"
)

type setupFunc func(ctx context.Context, res *resource.Resource, interval time.Duration)

var setups = []struct {
	name  string
	setup setupFunc
	label string
}{
	{"host", setupHostMetrics, "host"},
	{"runtime", setupRuntimeMetrics, "runtime"},
}

// The setup functions start periodic readers that cannot be shut down (the providers are not returned),
// so the collectors they talk to must outlive the individual tests, otherwise the readers would log
// connection errors for the rest of the run. They are closed when the test binary exits.
var (
	sharedHTTP = sync.OnceValue(func() *fakeCollector { return newFakeCollector(nopTB{}, false) })
	sharedTLS  = sync.OnceValue(func() *fakeCollector { return newFakeCollector(nopTB{}, true) })
)

// nopTB lets the fake collectors be created outside a test and never be cleaned up.
type nopTB struct{ testing.TB }

func (nopTB) Helper()        {}
func (nopTB) Cleanup(func()) {}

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
			collector, path := sharedHTTP(), "/v1/metrics/"+s.name+"-http"
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)

			s.setup(t.Context(), resource.Empty(), 20*time.Millisecond)

			eventually(t, func() bool { return collector.seen(path) }, "no metrics export over HTTP")
		})

		t.Run(s.name+"/https custom CA", func(t *testing.T) {
			collector, path := sharedTLS(), "/v1/metrics/"+s.name+"-https"
			caPath := filepath.Join(t.TempDir(), "ca.pem")
			pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: collector.Certificate().Raw})
			if err := os.WriteFile(caPath, pemBytes, 0o600); err != nil {
				t.Fatal(err)
			}

			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)
			t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caPath)

			s.setup(t.Context(), resource.Empty(), 20*time.Millisecond)

			eventually(t, func() bool { return collector.seen(path) }, "no metrics export over HTTPS")
		})

		t.Run(s.name+"/grpc", func(t *testing.T) {
			collector := newFakeGRPCCollector(nopTB{})
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "grpc")
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL)
			t.Setenv("OTEL_EXPORTER_OTLP_INSECURE", "true")

			s.setup(t.Context(), resource.Empty(), 20*time.Millisecond)

			eventually(t, func() bool {
				return collector.seen("/opentelemetry.proto.collector.metrics.v1.MetricsService/Export")
			}, "no metrics export over gRPC")
		})
	}
}

func TestSetupMetricsPanicsOnBadTLS(t *testing.T) {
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

				defer func() {
					r := recover()
					err, ok := r.(error)
					if !ok {
						t.Fatalf("expected panic with an error, got %v", r)
					}
					if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), s.label) {
						t.Errorf("panic = %q, want it to mention %q and %q", err, tt.want, s.label)
					}
				}()

				s.setup(t.Context(), resource.Empty(), time.Second)
			})
		}
	}
}
