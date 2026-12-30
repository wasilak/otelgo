package logs

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"

	"github.com/wasilak/otelgo/internal"
	"github.com/wasilak/otelgo/internal/testcollector"
)

func emitAndShutdown(t *testing.T, ctx context.Context, cfg OtelGoLogsConfig) {
	t.Helper()

	ctx, provider, err := Init(ctx, cfg)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	var rec otellog.Record
	rec.SetBody(attribute.StringValue("hello"))
	rec.SetSeverity(otellog.SeverityInfo)
	provider.Logger("test").Emit(ctx, rec)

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
			env:       map[string]string{"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL": "http/protobuf", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": plain.URL + "/v1/logs"},
			collector: plain,
		},
		{
			name:      "http endpoint, general endpoint and no protocol",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": plain.URL},
			collector: plain,
		},
		{
			name:      "https endpoint, insecure skip verify",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": secure.URL + "/v1/logs"},
			collector: secure,
			tls:       &internal.TLSConfig{Insecure: true},
		},
		{
			name:      "https endpoint, custom CA from config",
			env:       map[string]string{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": secure.URL + "/v1/logs"},
			collector: secure,
			tls:       &internal.TLSConfig{CACertPath: caPath},
		},
		{
			name: "https endpoint, TLS settings from env",
			env: map[string]string{
				"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": secure.URL + "/v1/logs",
				"OTEL_EXPORTER_OTLP_CERTIFICATE":   caPath,
			},
			collector: secure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			emitAndShutdown(t, t.Context(), OtelGoLogsConfig{TLS: tt.tls})

			if !tt.collector.Seen("/v1/logs") {
				t.Errorf("collector did not receive /v1/logs request")
			}
		})
	}
}

func TestInitGRPC(t *testing.T) {
	tests := []struct {
		name string
		env  string
	}{
		{"signal specific protocol", "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL"},
		{"general protocol", "OTEL_EXPORTER_OTLP_PROTOCOL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := testcollector.NewGRPC(t)
			t.Setenv(tt.env, "grpc")
			t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", collector.URL)

			emitAndShutdown(t, t.Context(), OtelGoLogsConfig{TLS: &internal.TLSConfig{Insecure: true}})

			if !collector.Seen("/opentelemetry.proto.collector.logs.v1.LogsService/Export") {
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
			_, provider, err := Init(t.Context(), OtelGoLogsConfig{TLS: tt.tls})
			if err == nil {
				t.Fatal("Init() expected error")
			}
			if provider != nil {
				t.Error("Init() returned provider together with error")
			}
		})
	}
}
