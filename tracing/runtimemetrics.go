package tracing

import (
	"context"
	"fmt"
	"time"

	"github.com/wasilak/otelgo/common"
	"github.com/wasilak/otelgo/internal"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// setupRuntimeMetrics configures and starts the runtime metrics collection with the specified settings.
// It initializes a metric exporter based on the configured protocol (gRPC or HTTP) and sets up
// periodic collection of Go runtime metrics (e.g., memory stats, goroutine count).
//
// Parameters:
//   - ctx: The context for controlling the metrics setup lifetime
//   - res: The resource to associate with the metrics
//   - interval: The duration between metric collections
//   - tlsCfg: The TLS settings of the exporter, nil to read them from the environment
//
// It returns the meter provider that owns the periodic reader, so the caller can shut it down.
// On error nothing is left running and the returned provider is nil.
func setupRuntimeMetrics(ctx context.Context, res *resource.Resource, interval time.Duration, tlsCfg *common.TLSConfig) (*metric.MeterProvider, error) {
	var exp metric.Exporter

	// Use the same TLS configuration as other components
	tlsConfigInternal := tlsCfg
	if tlsConfigInternal == nil {
		tlsConfigInternal = internal.NewTLSConfig()
	}
	if err := tlsConfigInternal.Validate(); err != nil {
		return nil, fmt.Errorf("invalid TLS configuration for runtime metrics: %w", err)
	}

	tlsConfig, err := tlsConfigInternal.BuildTLSConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to build TLS config for runtime metrics: %w", err)
	}

	if common.IsOtlpProtocolGrpc("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL") {
		// Configure gRPC dial options to use the custom TLS configuration
		grpcOpts := []grpc.DialOption{
			grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
		}

		exp, err = otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithDialOption(grpcOpts...))
	} else {
		httpOpts := []otlpmetrichttp.Option{}
		if !common.IsInsecureHTTPEndpoint("METRICS") {
			httpOpts = append(httpOpts, otlpmetrichttp.WithTLSClientConfig(tlsConfig))
		}

		exp, err = otlpmetrichttp.New(ctx, httpOpts...)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create runtime metrics exporter: %w", err)
	}

	read := metric.NewPeriodicReader(exp, metric.WithInterval(interval))
	provider := metric.NewMeterProvider(metric.WithResource(res), metric.WithReader(read))

	if err := runtime.Start(runtime.WithMeterProvider(provider)); err != nil {
		// Stop the reader that was just started, nothing else can reach it.
		_ = provider.Shutdown(ctx)
		return nil, fmt.Errorf("failed to start runtime metrics: %w", err)
	}

	return provider, nil
}
