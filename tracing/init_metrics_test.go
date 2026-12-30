package tracing

import (
	"strings"
	"testing"
	"time"

	"github.com/wasilak/otelgo/internal"
)

// Init must start the host and runtime metrics when the caller enables them in the config.
func TestInitStartsOptionalMetrics(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{"host", Config{HostMetricsEnabled: true, HostMetricsInterval: 20 * time.Millisecond}},
		{"runtime", Config{RuntimeMetricsEnabled: true, RuntimeMetricsInterval: 20 * time.Millisecond}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector, path := sharedHTTP(), "/v1/metrics/init-"+tt.name
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)
			t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL+"/v1/traces/init-"+tt.name)

			ctx, provider, err := Init(t.Context(), tt.cfg)
			if err != nil {
				t.Fatalf("Init() error = %v", err)
			}
			t.Cleanup(func() { _ = Shutdown(ctx, provider) })

			eventually(t, func() bool { return collector.Seen(path) }, "Init did not start "+tt.name+" metrics")
		})
	}
}

// Metrics stay off when the caller does not enable them.
func TestInitDoesNotStartMetricsByDefault(t *testing.T) {
	collector, path := sharedHTTP(), "/v1/metrics/init-disabled"
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL+path)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL+"/v1/traces/init-disabled")

	// Short intervals make a wrongly started reader export well within the wait below.
	ctx, provider, err := Init(t.Context(), Config{
		HostMetricsInterval:    20 * time.Millisecond,
		RuntimeMetricsInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	t.Cleanup(func() { _ = Shutdown(ctx, provider) })

	time.Sleep(200 * time.Millisecond)
	if collector.Seen(path) {
		t.Fatal("metrics were exported although they are disabled")
	}
}

// A failing metrics setup must surface as an Init error, not a panic or log.Fatal.
func TestInitReturnsMetricsSetupError(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", "/definitely/missing/ca.pem")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", sharedHTTP().URL+"/v1/traces/init-bad-tls")

	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{"host", Config{HostMetricsEnabled: true}, "host metrics"},
		{"runtime", Config{RuntimeMetricsEnabled: true}, "runtime metrics"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A custom TLS config keeps the trace exporter valid, only the metrics setup reads the env.
			tt.cfg.TLS = &internal.TLSConfig{Insecure: true}

			_, provider, err := Init(t.Context(), tt.cfg)
			if err == nil {
				_ = Shutdown(t.Context(), provider)
				t.Fatal("expected an error")
			}
			if provider != nil {
				t.Error("provider must be nil on error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to mention %q", err, tt.want)
			}
		})
	}
}
