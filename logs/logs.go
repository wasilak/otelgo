// Shutdown gracefully shuts down the logger provider, ensuring all logs are flushed.
//
// ✅ Proper usage pattern:
//   1. Initialize the logger via Init()
//   2. Defer Shutdown() with the provider as an argument
//   3. Ensure the context is valid for the duration of the program
//
// Example:
//   ctx := context.Background()
//   provider, _ := logs.Init(ctx, logs.OtelGoLogsConfig{
//       Attributes: []attribute.KeyValue{
//           attribute.String("service.name", "my-service"),
//           attribute.String("service.version", "1.0.0"),
//       },
//   })
//   defer logs.Shutdown(ctx, provider) // Ensures shutdown happens on exit
//
// ⚠️ Critical: Always call Shutdown() when your application is exiting to prevent data loss
//              Defer ensures this happens even if the program terminates unexpectedly

package logs

import (
	"context"
	"fmt"

	"github.com/wasilak/otelgo/common"
	"github.com/wasilak/otelgo/internal"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/log/global"
	sdk "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// OtelGoLogsConfig specifies the configuration for the OpenTelemetry logs.
type OtelGoLogsConfig struct {
	Attributes []attribute.KeyValue `json:"attributes"` // Attributes specifies the attributes to be added to the logger resource. Default is an empty slice.
	TLS        *common.TLSConfig
}

// defaultConfig specifies the default configuration. service.name is not listed: the resource reads it
// from OTEL_SERVICE_NAME at Init. The defaults apply only when the config has no attributes, and the
// environment (OTEL_RESOURCE_ATTRIBUTES) overrides them; attributes set in the config override the environment. for the OpenTelemetry logs.
var defaultConfig = OtelGoLogsConfig{
	Attributes: []attribute.KeyValue{
		attribute.String("service.version", "v1.0.0"),
	},
}

// Init initializes the OpenTelemetry logger provider with the specified configuration.
// It sets up a log pipeline by configuring exporters and resource attributes.
//
// The function automatically merges provided configuration with defaults and sets up
// appropriate OTLP exporters based on the environment configuration.
//
// Parameters:
//   - ctx: The context for controlling logger initialization lifetime
//   - config: The configuration containing logger setup options and attributes
//
// Returns:
//   - context.Context: Updated context with logger provider
//   - *sdk.LoggerProvider: Configured logger provider for emitting logs
//   - error: Non-nil if initialization fails
//
// Example:
//
//	config := logs.OtelGoLogsConfig{
//	    Attributes: []attribute.KeyValue{
//	        attribute.String("service.name", "my-service"),
//	    },
//	}
//	ctx, provider, err := logs.Init(context.Background(), config)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer func() {
//	    if err := provider.Shutdown(ctx); err != nil {
//	        log.Printf("failed to shutdown provider: %v", err)
//	    }
//	}()
func Init(ctx context.Context, config OtelGoLogsConfig) (context.Context, *sdk.LoggerProvider, error) {
	localConfig := OtelGoLogsConfig{TLS: config.TLS}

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

	if common.IsOtlpProtocolGrpc("OTEL_EXPORTER_OTLP_LOGS_PROTOCOL") {
		grpcOpts := []grpc.DialOption{
			grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
		}

		exporter, err = otlploggrpc.New(ctx, otlploggrpc.WithDialOption(grpcOpts...))
		if err != nil {
			return ctx, nil, fmt.Errorf("failed to create gRPC log exporter: %w", err)
		}
	} else {
		httpOpts := []otlploghttp.Option{}
		if !common.IsInsecureHTTPEndpoint("LOGS") {
			httpOpts = append(httpOpts, otlploghttp.WithTLSClientConfig(tlsConfig))
		}

		exporter, err = otlploghttp.New(ctx, httpOpts...)
		if err != nil {
			return ctx, nil, fmt.Errorf("failed to create HTTP log exporter: %w", err)
		}
	}

	processor := sdk.NewBatchProcessor(exporter)

	logProvider := sdk.NewLoggerProvider(
		sdk.WithResource(res),
		sdk.WithProcessor(processor),
	)

	global.SetLoggerProvider(logProvider)

	return ctx, logProvider, nil
}

// Shutdown gracefully shuts down the logger provider and flushes any pending logs.
// It should be called when the application is terminating to ensure all logs are exported.
//
// Parameters:
//   - ctx: The context for controlling shutdown timeout
//   - logProvider: The provider instance to shut down
//
// Returns:
//   - error: Non-nil if shutdown fails
//
// Example:
//
//	ctx := context.Background()
//	ctx, provider, err := logs.Init(ctx, logs.OtelGoLogsConfig{})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer logs.Shutdown(ctx, provider)
func Shutdown(ctx context.Context, logProvider *sdk.LoggerProvider) error {
	if logProvider == nil {
		return nil
	}

	return logProvider.Shutdown(ctx)
}
