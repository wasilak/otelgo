package common

import (
	"os"
	"strings"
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
// The result follows the exporter's own rules: the signal specific *_INSECURE variable wins
// over OTEL_EXPORTER_OTLP_INSECURE; otherwise the scheme of the signal specific endpoint wins
// over the scheme of OTEL_EXPORTER_OTLP_ENDPOINT.
func IsInsecureHTTPEndpoint(signal string) bool {
	signal = strings.ToUpper(signal)

	for _, name := range []string{"OTEL_EXPORTER_OTLP_" + signal + "_INSECURE", "OTEL_EXPORTER_OTLP_INSECURE"} {
		if v := os.Getenv(name); v != "" {
			return strings.EqualFold(v, "true")
		}
	}

	for _, name := range []string{"OTEL_EXPORTER_OTLP_" + signal + "_ENDPOINT", "OTEL_EXPORTER_OTLP_ENDPOINT"} {
		if v := os.Getenv(name); v != "" {
			return strings.HasPrefix(strings.ToLower(v), "http://")
		}
	}

	return false
}
