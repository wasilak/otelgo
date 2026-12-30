package logs

import (
	"testing"

	"github.com/wasilak/otelgo/internal"
	"github.com/wasilak/otelgo/internal/testcollector"
	"go.opentelemetry.io/otel/attribute"
)

func TestLogsBuilder(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_PROTOCOL", "http")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "http://localhost:4318")

	tests := []struct {
		name        string
		builderFunc func() *LogsBuilder
	}{
		{
			name: "basic builder",
			builderFunc: func() *LogsBuilder {
				return NewBuilder()
			},
		},
		{
			name: "builder with attributes",
			builderFunc: func() *LogsBuilder {
				return NewBuilder().
					WithAttributes(attribute.String("env", "test")).
					WithAttributes(attribute.Int("version", 1))
			},
		},
		{
			name: "builder with TLS",
			builderFunc: func() *LogsBuilder {
				return NewBuilder().
					WithTLS(&internal.TLSConfig{Insecure: true}).
					WithAttributes(attribute.String("secure", "false"))
			},
		},
		{
			name: "builder with TLS insecure",
			builderFunc: func() *LogsBuilder {
				return NewBuilder().
					WithTLSInsecure()
			},
		},
		{
			name: "builder with custom TLS",
			builderFunc: func() *LogsBuilder {
				return NewBuilder().
					WithTLSCustom(true, "", "", "", "example.com")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			builder := tt.builderFunc()

			newCtx, provider, err := builder.Build(ctx)
			if err != nil {
				// For this test, we expect potential errors due to connection attempts
				// The important thing is that the builder functions work without panicking
				t.Logf("Build returned error (expected): %v", err)
			}

			if newCtx == nil {
				t.Error("Context should not be nil")
			}

			if provider != nil {
				// Only try to shutdown if provider was created successfully
				_ = Shutdown(newCtx, provider)
			}
		})
	}
}

func TestLogsBuilderFluentAPI(t *testing.T) {
	t.Parallel()
	// Test that the fluent API works as expected
	builder := NewBuilder()

	// Verify we can chain calls
	builder = builder.
		WithAttributes(attribute.String("key1", "value1")).
		WithAttributes(attribute.String("key2", "value2")).
		WithTLSInsecure()

	// Check internal state is properly configured
	if builder.config.TLS == nil || !builder.config.TLS.Insecure {
		t.Error("TLS insecure should be set")
	}

	if len(builder.config.Attributes) != 2 {
		t.Errorf("Expected 2 attributes, got %d", len(builder.config.Attributes))
	}
}

func TestLogsBuilderWithServiceName(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "test-builder-service")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	ctx := t.Context()

	_, provider, err := NewBuilder().Build(ctx)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if provider == nil {
		t.Fatal("Build() returned nil provider")
	}

	if err := Shutdown(ctx, provider); err != nil {
		t.Errorf("Shutdown() error = %v", err)
	}
}
