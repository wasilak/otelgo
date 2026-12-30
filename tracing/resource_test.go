package tracing

import (
	"bytes"
	"context"
	"testing"

	"github.com/wasilak/otelgo/internal/testcollector"
)

// exportedBody runs Init with cfg against a fake collector and returns what was sent to /v1/traces.
func exportedBody(t *testing.T, cfg Config) []byte {
	t.Helper()

	c := testcollector.NewHTTP(t, false)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http/protobuf")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", c.URL+"/v1/traces")

	emitAndShutdown(t, context.Background(), cfg)

	return c.Body("/v1/traces")
}

func TestResourceFromEnvWinsOverDefaults(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "late-service")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.version=9.9.9")

	body := exportedBody(t, Config{})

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

	if body := exportedBody(t, Config{}); !bytes.Contains(body, []byte("v1.0.0")) {
		t.Error("default service.version is gone when the environment sets none")
	}
}
