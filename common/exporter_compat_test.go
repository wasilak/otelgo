package common

import (
	"context"
	"crypto/tls"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
)

// The helper must agree with the real exporters: they reject a TLS client config exactly when
// they consider the endpoint insecure. This guards against the rules changing in a dependency update.
func TestIsInsecureHTTPEndpointMatchesExporters(t *testing.T) {
	exporters := map[string]func(context.Context) error{
		"LOGS": func(ctx context.Context) error {
			_, err := otlploghttp.New(ctx, otlploghttp.WithTLSClientConfig(&tls.Config{}))
			return err
		},
		"METRICS": func(ctx context.Context) error {
			_, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithTLSClientConfig(&tls.Config{}))
			return err
		},
		"TRACES": func(ctx context.Context) error {
			_, err := otlptracehttp.New(ctx, otlptracehttp.WithTLSClientConfig(&tls.Config{}))
			return err
		},
	}

	for signal, build := range exporters {
		for _, tt := range insecureEndpointCases {
			t.Run(signal+"/"+tt.name, func(t *testing.T) {
				env := make(map[string]string, len(tt.env))
				for k, v := range tt.env {
					env[strings.Replace(k, "_LOGS_", "_"+signal+"_", 1)] = v
				}

				for _, k := range []string{
					"OTEL_EXPORTER_OTLP_" + signal + "_ENDPOINT", "OTEL_EXPORTER_OTLP_" + signal + "_INSECURE",
				} {
					t.Setenv(k, "")
				}
				setInsecureEnv(t, env)

				exporterRejectsTLS := build(t.Context()) != nil
				if got := IsInsecureHTTPEndpoint(signal); got != exporterRejectsTLS {
					t.Errorf("helper says insecure=%v but exporter rejects TLS config=%v", got, exporterRejectsTLS)
				}
			})
		}
	}
}
