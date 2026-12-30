package tracing

import (
	"testing"
	"time"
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
