package metrics

import (
	"bytes"
	"context"
	"testing"

	"go.opentelemetry.io/otel/attribute"

	"github.com/wasilak/otelgo/internal/testcollector"
)

// exportedBody runs Init with cfg against a fake collector and returns what was sent to /v1/metrics.
func exportedBody(t *testing.T, cfg OtelGoMetricsConfig) []byte {
	t.Helper()

	c := testcollector.NewHTTP(t, false)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "http/protobuf")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", c.URL+"/v1/metrics")

	emitAndShutdown(t, context.Background(), cfg)

	return c.Body("/v1/metrics")
}

func TestResourceFromEnvWinsOverDefaults(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "late-service")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.version=9.9.9")

	body := exportedBody(t, OtelGoMetricsConfig{})

	for _, want := range []string{"late-service", "9.9.9"} {
		if !bytes.Contains(body, []byte(want)) {
			t.Errorf("exported resource lacks %q from the environment", want)
		}
	}
	if bytes.Contains(body, []byte("v1.0.0")) {
		t.Error("hardcoded default service.version overrode OTEL_RESOURCE_ATTRIBUTES")
	}
}

func TestResourceDefaultVersionWithoutEnv(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")

	if body := exportedBody(t, OtelGoMetricsConfig{}); !bytes.Contains(body, []byte("v1.0.0")) {
		t.Error("default service.version is gone when the environment sets none")
	}
}

func TestResourceExplicitConfigWinsOverEnv(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.version=9.9.9")

	body := exportedBody(t, OtelGoMetricsConfig{Attributes: []attribute.KeyValue{attribute.String("service.version", "explicit-1")}})

	if !bytes.Contains(body, []byte("explicit-1")) || bytes.Contains(body, []byte("9.9.9")) {
		t.Error("explicit config service.version must win over the environment")
	}
}
