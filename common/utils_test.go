package common

import "testing"

func TestIsOtlpProtocolGrpc(t *testing.T) {
	const specific = "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL"

	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set", nil, false},
		{"specific grpc", map[string]string{specific: "grpc"}, true},
		{"specific http", map[string]string{specific: "http"}, false},
		{"general grpc", map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, true},
		{"general http", map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "http"}, false},
		{"specific http does not mask general grpc", map[string]string{specific: "http", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc"}, true},
		{"unknown protocol is not grpc", map[string]string{specific: "none"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(specific, "")
			t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			if got := IsOtlpProtocolGrpc(specific); got != tt.want {
				t.Errorf("IsOtlpProtocolGrpc(%q) = %v, want %v", specific, got, tt.want)
			}
		})
	}

	t.Run("data type is upper-cased", func(t *testing.T) {
		t.Setenv(specific, "grpc")
		if !IsOtlpProtocolGrpc("otel_exporter_otlp_logs_protocol") {
			t.Error("lower-case data type should resolve to the upper-case variable")
		}
	})
}

func TestIsInsecureHTTPEndpoint(t *testing.T) {
	for _, tt := range insecureEndpointCases {
		t.Run(tt.name, func(t *testing.T) {
			setInsecureEnv(t, tt.env)

			if got := IsInsecureHTTPEndpoint("LOGS"); got != tt.want {
				t.Errorf("IsInsecureHTTPEndpoint() = %v, want %v", got, tt.want)
			}
		})
	}
}

var insecureEndpointCases = []struct {
	name string
	env  map[string]string
	want bool
}{
	{"nothing set", nil, false},
	{"http general endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318"}, true},
	{"https general endpoint", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector:4318"}, false},
	{"signal endpoint overrides general", map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":      "http://localhost:4318",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "https://collector:4318",
	}, false},
	{"insecure flag without endpoint", map[string]string{"OTEL_EXPORTER_OTLP_INSECURE": "true"}, true},
	{"insecure flag with scheme-less endpoint", map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "collector:4318", "OTEL_EXPORTER_OTLP_INSECURE": "true",
	}, true},
	{"https endpoint wins over insecure flag", map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector:4318", "OTEL_EXPORTER_OTLP_INSECURE": "true",
	}, false},
	{"http endpoint wins over insecure=false", map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318", "OTEL_EXPORTER_OTLP_INSECURE": "false",
	}, true},
	{"signal insecure flag overrides general", map[string]string{
		"OTEL_EXPORTER_OTLP_INSECURE": "true", "OTEL_EXPORTER_OTLP_LOGS_INSECURE": "false",
	}, false},
	{"invalid insecure value is ignored", map[string]string{"OTEL_EXPORTER_OTLP_INSECURE": "1"}, false},
	{"unix scheme is insecure", map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "unix:///tmp/otlp.sock"}, true},
}

func setInsecureEnv(t *testing.T, env map[string]string) {
	t.Helper()

	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_INSECURE", "OTEL_EXPORTER_OTLP_LOGS_INSECURE",
	} {
		t.Setenv(k, "")
	}

	for k, v := range env {
		t.Setenv(k, v)
	}
}
