package metrics

import (
	"context"
	"fmt"

	"github.com/wasilak/otelgo/common"
	"github.com/wasilak/otelgo/internal"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	sdk "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// OtelGoMetricsConfig specifies the configuration for the OpenTelemetry metrics.
type OtelGoMetricsConfig struct {
	Attributes []attribute.KeyValue `json:"attributes"` // Attributes specifies the attributes to be added to the metric resource. Default is an empty slice.
	TLS        *common.TLSConfig
}

// defaultConfig specifies the default configuration. service.name is not listed: the resource reads it
// from OTEL_SERVICE_NAME at Init. The defaults apply only when the config has no attributes, and the
// environment (OTEL_RESOURCE_ATTRIBUTES) overrides them; attributes set in the config override the environment. for the OpenTelemetry metrics.
var defaultConfig = OtelGoMetricsConfig{
	Attributes: []attribute.KeyValue{
		attribute.String("service.version", "v1.0.0"),
	},
}

// Init initializes the OpenTelemetry metric provider with the specified configuration.
// It sets up a federated metric pipeline by configuring exporters and resource attributes.
//
// The function automatically merges provided configuration with defaults and sets up
// appropriate OTLP exporters based on the environment configuration.
//
// Parameters:
//   - ctx: The context for controlling metric initialization lifetime
//   - config: The configuration containing metric setup options and attributes
//
// Returns:
//   - context.Context: Updated context with metric provider
//   - *sdk.MeterProvider: Configured metric provider for emitting metrics
//   - error: Non-nil if initialization fails
//
// Example:
//
//	config := metrics.OtelGoMetricsConfig{
//	    Attributes: []attribute.KeyValue{
//	        attribute.String("service.name", "my-service"),
//	    },
//	}
//	ctx, provider, err := metrics.Init(context.Background(), config)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer func() {
//	    if err := provider.Shutdown(ctx); err != nil {
//	        log.Printf("failed to shutdown provider: %v", err)
//	    }
//	}()
func Init(ctx context.Context, config OtelGoMetricsConfig) (context.Context, *sdk.MeterProvider, error) {
	localConfig := OtelGoMetricsConfig{TLS: config.TLS}

	if localConfig.TLS == nil {
		localConfig.TLS = internal.NewTLSConfig()
	}

	if err := localConfig.TLS.Validate(); err != nil {
		return ctx, nil, fmt.Errorf("invalid TLS configuration: %w", err)
	}

	tlsConfig, err := localConfig.TLS.BuildTLSConfig()
	if err != nil {
		return ctx, nil, fmt.Errorf("failed to build TLS config: %w", err)
	}

	resOpts := []resource.Option{
		resource.WithHost(),
		resource.WithContainer(),
		resource.WithProcess(),
		resource.WithTelemetrySDK(),
		resource.WithOS(),
	}
	if len(config.Attributes) == 0 {
		// Before WithFromEnv, so OTEL_RESOURCE_ATTRIBUTES wins over the defaults.
		resOpts = append(resOpts, resource.WithAttributes(defaultConfig.Attributes...))
	}
	resOpts = append(resOpts, resource.WithFromEnv(), resource.WithAttributes(config.Attributes...))

	res, err := resource.New(ctx, resOpts...)
	if err != nil {
		return ctx, nil, fmt.Errorf("failed to create resource: %w", err)
	}

	var exporter sdk.Exporter

	if common.IsOtlpProtocolGrpc("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL") {
		grpcOpts := []grpc.DialOption{
			grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
		}

		exporter, err = otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithDialOption(grpcOpts...))
		if err != nil {
			return ctx, nil, fmt.Errorf("failed to create gRPC metrics exporter: %w", err)
		}
	} else {
		httpOpts := []otlpmetrichttp.Option{}
		if !common.IsInsecureHTTPEndpoint("METRICS") {
			httpOpts = append(httpOpts, otlpmetrichttp.WithTLSClientConfig(tlsConfig))
		}

		exporter, err = otlpmetrichttp.New(ctx, httpOpts...)
		if err != nil {
			return ctx, nil, fmt.Errorf("failed to create HTTP metrics exporter: %w", err)
		}
	}

	meterProvider := sdk.NewMeterProvider(
		sdk.WithResource(res),
		sdk.WithReader(sdk.NewPeriodicReader(exporter)),
	)

	otel.SetMeterProvider(meterProvider)

	return ctx, meterProvider, nil
}

// Shutdown gracefully shuts down the metric provider and flushes any pending metrics.
// It should be called when the application is terminating to ensure all metrics are exported.
//
// Parameters:
//   - ctx: The context for controlling shutdown timeout
//   - meterProvider: The provider instance to shut down
//
// Returns:
//   - error: Non-nil if shutdown fails
//
// Example:
//
//	ctx := context.Background()
//	ctx, provider, err := metrics.Init(ctx, metrics.OtelGoMetricsConfig{})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer metrics.Shutdown(ctx, provider)
func Shutdown(ctx context.Context, meterProvider *sdk.MeterProvider) error {
	if meterProvider == nil {
		return nil
	}

	return meterProvider.Shutdown(ctx)
}
