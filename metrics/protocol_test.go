package metrics

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/wasilak/otelgo/internal"
	"github.com/wasilak/otelgo/internal/testcollector"
)

func emitAndShutdown(t *testing.T, ctx context.Context, cfg OtelGoMetricsConfig) {
	t.Helper()

	ctx, provider, err := Init(ctx, cfg)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	counter, err := provider.Meter("test").Int64Counter("test.counter")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(ctx, 1)

	if err := Shutdown(ctx, provider); err != nil {
		t.Errorf("Shutdown() error = %v", err)
	}
}

func TestInitHTTPExportsToCollector(t *testing.T) {
	plain := testcollector.NewHTTP(t, false)
	secure := testcollector.NewHTTP(t, true)

	caPath := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: secure.Certificate().Raw})
	if err := os.WriteFile(caPath, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(secure.Certificate())

	tests := []struct {
		name      string
		env       map[string]string
		collector *testcollector.HTTP
		tls       *internal.TLSConfig
	}{
		{
			name:      "http endpoint, signal specific protocol",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL": "http/protobuf", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": plain.URL + "/v1/metrics"},
			collector: plain,
		},
		{
			name:      "http endpoint, general endpoint and no protocol",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": plain.URL},
			collector: plain,
		},
		{
			name:      "https endpoint, insecure skip verify",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": secure.URL + "/v1/metrics"},
			collector: secure,
			tls:       &internal.TLSConfig{Insecure: true},
		},
		{
			name:      "https endpoint, custom CA from config",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": secure.URL + "/v1/metrics"},
			collector: secure,
			tls:       &internal.TLSConfig{CACertPath: caPath},
		},
		{
			name: "https endpoint, TLS settings from env",
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": secure.URL + "/v1/metrics",
				"OTEL_EXPORTER_OTLP_CERTIFICATE":      caPath,
			},
			collector: secure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			emitAndShutdown(t, t.Context(), OtelGoMetricsConfig{TLS: tt.tls})

			if !tt.collector.Seen("/v1/metrics") {
				t.Errorf("collector did not receive /v1/metrics request")
			}
		})
	}
}

func TestInitGRPC(t *testing.T) {
	tests := []struct {
		name string
		env  string
	}{
		{"signal specific protocol", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL"},
		{"general protocol", "OTEL_EXPORTER_OTLP_PROTOCOL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := testcollector.NewGRPC(t)
			t.Setenv(tt.env, "grpc")
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", collector.URL)

			emitAndShutdown(t, t.Context(), OtelGoMetricsConfig{TLS: &internal.TLSConfig{Insecure: true}})

			if !collector.Seen("/opentelemetry.proto.collector.metrics.v1.MetricsService/Export") {
				t.Errorf("collector did not receive an Export call")
			}
		})
	}
}

func TestInitTLSErrors(t *testing.T) {
	tests := []struct {
		name string
		tls  *internal.TLSConfig
	}{
		{"insecure with CA", &internal.TLSConfig{Insecure: true, CACertPath: "ca.pem"}},
		{"client cert without key", &internal.TLSConfig{ClientCertPath: "c.pem"}},
		{"missing CA file", &internal.TLSConfig{CACertPath: filepath.Join(t.TempDir(), "missing.pem")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, provider, err := Init(t.Context(), OtelGoMetricsConfig{TLS: tt.tls})
			if err == nil {
				t.Fatal("Init() expected error")
			}
			if provider != nil {
				t.Error("Init() returned provider together with error")
			}
		})
	}
}
