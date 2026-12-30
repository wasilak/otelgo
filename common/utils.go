package common

import (
	"os"
	"strings"

	"github.com/wasilak/otelgo/internal"
)

// IsOtlpProtocolGrpc determines if the OTLP protocol is set to gRPC for a given data type.
// It checks both the specific data type environment variable and the general OTLP protocol setting.
//
// Parameters:
//   - dataType: The type of data to check (e.g., "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL")
//
// Returns:
//   - bool: true if the protocol is set to "grpc", false otherwise
//
// The function first checks the specific data type environment variable.
// If not set to "grpc", it falls back to checking the general "OTEL_EXPORTER_OTLP_PROTOCOL".
func IsOtlpProtocolGrpc(dataType string) bool {

	if os.Getenv(strings.ToUpper(dataType)) == "grpc" {
		return true
	}

	return os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL") == "grpc"
}

// IsInsecureHTTPEndpoint reports whether the OTLP/HTTP exporter for the given signal
// ("LOGS", "METRICS" or "TRACES") will treat the endpoint as insecure (plain HTTP).
// Since OpenTelemetry Go v1.47 / log v0.22 an insecure endpoint cannot be combined with
// a TLS client configuration, so callers must skip the TLS option in that case.
//
// It follows the exporters' own rules: the scheme of the first non-empty endpoint variable
// (signal specific, then general) decides: "https" is secure, any other scheme is insecure.
// Only when the endpoint has no scheme, the *_INSECURE variables (signal specific, then general)
// are used. They accept only "true" and "false".
func IsInsecureHTTPEndpoint(signal string) bool {
	signal = strings.ToUpper(signal)

	for _, name := range []string{"OTEL_EXPORTER_OTLP_" + signal + "_ENDPOINT", "OTEL_EXPORTER_OTLP_ENDPOINT"} {
		if v := os.Getenv(name); v != "" {
			if scheme, _, ok := strings.Cut(v, "://"); ok {
				return !strings.EqualFold(scheme, "https")
			}

			break
		}
	}

	for _, name := range []string{"OTEL_EXPORTER_OTLP_" + signal + "_INSECURE", "OTEL_EXPORTER_OTLP_INSECURE"} {
		switch strings.ToLower(os.Getenv(name)) {
		case "true":
			return true
		case "false":
			return false
		}
	}

	return false
}

// TLSConfig is the TLS configuration accepted by tracing.Config, logs.OtelGoLogsConfig,
// metrics.OtelGoMetricsConfig and the WithTLS builder methods. It is an alias, so it can be
// named from outside this module, unlike the internal package that implements it.
type TLSConfig = internal.TLSConfig
