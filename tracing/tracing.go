package tracing

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"dario.cat/mergo"
	"github.com/wasilak/otelgo/common"
	"github.com/wasilak/otelgo/internal"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// Sampler control
// https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/#general-sdk-configuration
// OTEL_TRACES_SAMPLER see: https://opentelemetry.io/docs/specs/otel/trace/sdk/#sampling

// The Config type is used to configure whether host metrics are enabled or not.
// @property {bool} HostMetricsEnabled - A boolean value that indicates whether host metrics are
// enabled or not.
type Config struct {
	HostMetricsEnabled     bool              `json:"host_metrics_enabled"`     // HostMetricsEnabled specifies whether host metrics are enabled. Default is false.
	HostMetricsInterval    time.Duration     `json:"host_metrics_interval"`    // HostMetricsInterval specifies the interval at which host metrics are collected. Default is 2 seconds.
	RuntimeMetricsEnabled  bool              `json:"runtime_metrics_enabled"`  // RuntimeMetricsEnabled specifies whether runtime metrics are enabled. Default is false.
	RuntimeMetricsInterval time.Duration     `json:"runtime_metrics_interval"` // RuntimeMetricsInterval specifies the interval at which runtime metrics are collected. Default is 2 seconds.
	TLS                    *common.TLSConfig // TLS specifies the TLS configuration for exporters. Default is nil.
}

// The defaultConfig variable is an instance of the Config struct that specifies the default configuration
var defaultConfig = Config{
	HostMetricsEnabled:     false,
	RuntimeMetricsEnabled:  false,
	HostMetricsInterval:    2 * time.Second,
	RuntimeMetricsInterval: 2 * time.Second,
}

// Init initializes the OpenTelemetry tracer provider with the specified configuration.
// It sets up a trace pipeline by configuring exporters and resource attributes.
//
// The function automatically merges provided configuration with defaults and sets up
// appropriate OTLP exporters based on the environment configuration. It also configures
// host and runtime metrics if enabled in the configuration.
//
// Parameters:
//   - ctx: The context for controlling tracer initialization lifetime
//   - config: The configuration containing tracer setup options and metrics settings
//
// Returns:
//   - context.Context: Updated context with tracer provider
//   - *trace.TracerProvider: Configured tracer provider for creating spans
//   - error: Non-nil if initialization fails
//
// Example:
//
//	config := tracing.Config{
//	    HostMetricsEnabled: true,
//	    RuntimeMetricsEnabled: true,
//	    HostMetricsInterval: 5 * time.Second,
//	}
//	ctx, provider, err := tracing.Init(context.Background(), config)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer func() {
//	    if err := provider.Shutdown(ctx); err != nil {
//	        log.Printf("failed to shutdown provider: %v", err)
//	    }
//	}()
func Init(ctx context.Context, config Config) (context.Context, *trace.TracerProvider, error) {
	localConfig := Config{
		HostMetricsEnabled:     defaultConfig.HostMetricsEnabled,
		HostMetricsInterval:    defaultConfig.HostMetricsInterval,
		RuntimeMetricsEnabled:  defaultConfig.RuntimeMetricsEnabled,
		RuntimeMetricsInterval: defaultConfig.RuntimeMetricsInterval,
		TLS:                    config.TLS,
	}

	// The code `err := mergo.Merge(&defaultConfig, config, mergo.WithOverride)` is using the `mergo`
	// library to merge the `config` object into the `defaultConfig` object.
	err := mergo.Merge(&localConfig, config, mergo.WithOverride)
	if err != nil {
		return ctx, nil, err
	}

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

	var client otlptrace.Client

	if common.IsOtlpProtocolGrpc("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL") {
		// Configure gRPC dial options to use the custom TLS configuration
		grpcOpts := []grpc.DialOption{
			grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
		}

		client = otlptracegrpc.NewClient(
			otlptracegrpc.WithDialOption(grpcOpts...),
		)
	} else {
		httpOpts := []otlptracehttp.Option{}
		if !common.IsInsecureHTTPEndpoint("TRACES") {
			httpOpts = append(httpOpts, otlptracehttp.WithTLSClientConfig(tlsConfig))
		}

		client = otlptracehttp.NewClient(httpOpts...)
	}

	exporter, err := otlptrace.New(ctx, client)
	if err != nil {
		return ctx, nil, err
	}

	// The code block is initializing a resource for OpenTelemetry tracing. The `resource.New()` function
	// is called with a context and a series of options (`resource.WithHost()`,
	// `resource.WithContainer()`, etc.) to configure the resource. These options specify the attributes
	// of the resource, such as the host, container, process, telemetry SDK, operating system, and
	// environment variables.
	res, err := resource.New(ctx,
		resource.WithHost(),
		resource.WithContainer(),
		resource.WithProcess(),
		resource.WithTelemetrySDK(),
		resource.WithOS(),
		// Before WithFromEnv, so OTEL_RESOURCE_ATTRIBUTES wins over this default.
		resource.WithAttributes(attribute.String("service.version", "v1.0.0")),
		resource.WithFromEnv(),
	)
	if err != nil {
		_ = exporter.Shutdown(context.WithoutCancel(ctx))
		return ctx, nil, err
	}

	// Host and runtime metrics follow the merged config, not the package defaults.
	// The providers are tied to the tracer provider returned below, see ShutdownMetrics.
	var metricProviders []*sdkmetric.MeterProvider
	shutdownMetrics := func() {
		for _, mp := range metricProviders {
			_ = mp.Shutdown(context.WithoutCancel(ctx))
		}
	}

	if localConfig.HostMetricsEnabled {
		mp, err := setupHostMetrics(ctx, res, localConfig.HostMetricsInterval, localConfig.TLS)
		if err != nil {
			_ = exporter.Shutdown(context.WithoutCancel(ctx))
			return ctx, nil, fmt.Errorf("failed to set up host metrics: %w", err)
		}
		metricProviders = append(metricProviders, mp)
	}

	if localConfig.RuntimeMetricsEnabled {
		mp, err := setupRuntimeMetrics(ctx, res, localConfig.RuntimeMetricsInterval, localConfig.TLS)
		if err != nil {
			shutdownMetrics()
			_ = exporter.Shutdown(context.WithoutCancel(ctx))
			return ctx, nil, fmt.Errorf("failed to set up runtime metrics: %w", err)
		}
		metricProviders = append(metricProviders, mp)
	}

	// Create the trace provider
	traceProvider := trace.NewTracerProvider(
		trace.WithBatcher(exporter),
		trace.WithResource(res),
	)

	registerMetricProviders(traceProvider, metricProviders)

	// Set the global trace provider
	otel.SetTracerProvider(traceProvider)

	// Set the propagator
	propagator := propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
	otel.SetTextMapPropagator(propagator)

	return ctx, traceProvider, nil
}

// Shutdown gracefully shuts down the tracer provider and flushes any pending spans.
// It also shuts down the host and runtime metric providers that Init started (see ShutdownMetrics).
// It should be called when the application is terminating to ensure all traces are exported.
//
// Parameters:
//   - ctx: The context for controlling shutdown timeout
//   - traceProvider: The provider instance to shut down
//
// Returns:
//   - error: Non-nil if shutdown fails, nil if traceProvider is nil
//
// Example:
//
//	ctx := context.Background()
//	ctx, provider, err := tracing.Init(ctx, tracing.Config{})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer tracing.Shutdown(ctx, provider)
func Shutdown(ctx context.Context, traceProvider *trace.TracerProvider) error {
	if traceProvider == nil {
		return nil
	}

	metricsErr := ShutdownMetrics(ctx, traceProvider)

	return errors.Join(traceProvider.Shutdown(ctx), metricsErr)
}

// providersByTracer holds the host and runtime metric providers that Init started, keyed by the tracer
// provider it returned. They have no other owner, so without this their readers would run until exit.
var (
	metricProvidersMu sync.Mutex
	providersByTracer = map[*trace.TracerProvider][]*sdkmetric.MeterProvider{}
)

func registerMetricProviders(traceProvider *trace.TracerProvider, providers []*sdkmetric.MeterProvider) {
	if len(providers) == 0 {
		return
	}

	metricProvidersMu.Lock()
	defer metricProvidersMu.Unlock()

	providersByTracer[traceProvider] = providers
}

// ShutdownMetrics shuts down the host and runtime metric providers that Init started for
// traceProvider and flushes their last readings. It does nothing when Init started none, when
// traceProvider is nil, or when they are already shut down, so it is safe to call more than once.
//
// Shutdown calls it for you. Call it directly only to stop the metrics while keeping the tracer provider.
//
// Parameters:
//   - ctx: The context for controlling shutdown timeout
//   - traceProvider: The provider returned by Init
//
// Returns:
//   - error: All shutdown errors joined, nil if there were none
func ShutdownMetrics(ctx context.Context, traceProvider *trace.TracerProvider) error {
	metricProvidersMu.Lock()
	providers := providersByTracer[traceProvider]
	delete(providersByTracer, traceProvider)
	metricProvidersMu.Unlock()

	var errs []error
	for _, mp := range providers {
		errs = append(errs, mp.Shutdown(ctx))
	}

	return errors.Join(errs...)
}
