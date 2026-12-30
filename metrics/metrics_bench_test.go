package metrics

import (
	"testing"

	"github.com/wasilak/otelgo/internal"
	"go.opentelemetry.io/otel/attribute"
)

// BenchmarkInitBasic benchmarks the basic initialization of the metrics provider with minimal configuration.
func BenchmarkInitBasic(b *testing.B) {
	// Set required environment variables for the benchmark
	b.Setenv("OTEL_SERVICE_NAME", "benchmark-service")
	b.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "http") // Use HTTP to avoid gRPC overhead in benchmark

	config := OtelGoMetricsConfig{}

	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		// Clear context between iterations if needed
		testCtx := b.Context()
		b.StartTimer()

		_, provider, err := Init(testCtx, config)
		if err != nil {
			b.Fatalf("Init failed: %v", err)
		}

		b.StopTimer()
		if provider != nil {
			_ = Shutdown(testCtx, provider)
		}
		b.StartTimer()
	}
}

// BenchmarkInitWithAttributes benchmarks initialization with multiple attributes.
func BenchmarkInitWithAttributes(b *testing.B) {
	b.Setenv("OTEL_SERVICE_NAME", "benchmark-service")
	b.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "http")

	attrs := []attribute.KeyValue{
		attribute.String("service.name", "test-service"),
		attribute.String("service.version", "v1.0.0"),
		attribute.String("env", "production"),
		attribute.Int("partition", 1),
		attribute.Bool("feature.enabled", true),
	}
	config := OtelGoMetricsConfig{
		Attributes: attrs,
	}

	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		testCtx := b.Context()
		b.StartTimer()

		_, provider, err := Init(testCtx, config)
		if err != nil {
			b.Fatalf("Init failed: %v", err)
		}

		b.StopTimer()
		if provider != nil {
			_ = Shutdown(testCtx, provider)
		}
		b.StartTimer()
	}
}

// BenchmarkInitWithTLS benchmarks initialization with TLS configuration.
func BenchmarkInitWithTLS(b *testing.B) {
	b.Setenv("OTEL_SERVICE_NAME", "benchmark-service")
	b.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "http")

	config := OtelGoMetricsConfig{
		TLS: &internal.TLSConfig{
			Insecure: true, // Use insecure for benchmark to avoid file I/O
		},
	}

	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		testCtx := b.Context()
		b.StartTimer()

		_, provider, err := Init(testCtx, config)
		if err != nil {
			b.Fatalf("Init failed: %v", err)
		}

		b.StopTimer()
		if provider != nil {
			_ = Shutdown(testCtx, provider)
		}
		b.StartTimer()
	}
}

// BenchmarkInitMemory benchmarks the memory allocation during initialization.
func BenchmarkInitMemory(b *testing.B) {
	b.Setenv("OTEL_SERVICE_NAME", "benchmark-service")
	b.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "http")

	config := OtelGoMetricsConfig{}

	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		testCtx := b.Context()
		b.StartTimer()

		_, provider, err := Init(testCtx, config)
		if err != nil {
			b.Fatalf("Init failed: %v", err)
		}

		b.StopTimer()
		if provider != nil {
			_ = Shutdown(testCtx, provider)
		}
		b.StartTimer()
	}
}

// BenchmarkBuilderPattern benchmarks the builder pattern initialization.
func BenchmarkBuilderPattern(b *testing.B) {
	b.Setenv("OTEL_SERVICE_NAME", "benchmark-service")
	b.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "http")

	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		testCtx := b.Context()
		b.StartTimer()

		_, provider, err := NewBuilder().
			WithAttributes(
				attribute.String("env", "benchmark"),
				attribute.String("iteration", "test"),
			).
			WithTLSInsecure().
			Build(testCtx)
		if err != nil {
			b.Fatalf("Builder Build failed: %v", err)
		}

		b.StopTimer()
		if provider != nil {
			_ = Shutdown(testCtx, provider)
		}
		b.StartTimer()
	}
}
