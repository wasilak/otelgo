package common

import (
	"os"
	"testing"
)

func TestIsOtlpProtocolGrpc(t *testing.T) {
	tests := []struct {
		name           string
		dataType       string
		envValue       string
		globalEnvValue string
		expectedResult bool
		cleanup        func()
	}{
		{
			name:           "specific protocol set to grpc",
			dataType:       "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
			envValue:       "grpc",
			expectedResult: true,
			cleanup: func() {
				os.Unsetenv("OTEL_EXPORTER_OTLP_LOGS_PROTOCOL")
			},
		},
		{
			name:           "specific protocol set to http",
			dataType:       "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
			envValue:       "http",
			expectedResult: false,
			cleanup: func() {
				os.Unsetenv("OTEL_EXPORTER_OTLP_LOGS_PROTOCOL")
			},
		},
		{
			name:           "specific protocol not set, global set to grpc",
			dataType:       "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
			globalEnvValue: "grpc",
			expectedResult: true,
			cleanup: func() {
				os.Unsetenv("OTEL_EXPORTER_OTLP_PROTOCOL")
			},
		},
		{
			name:           "specific protocol not set, global set to http",
			dataType:       "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
			globalEnvValue: "http",
			expectedResult: false,
			cleanup: func() {
				os.Unsetenv("OTEL_EXPORTER_OTLP_PROTOCOL")
			},
		},
		{
			name:           "neither specific nor global protocol set",
			dataType:       "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
			expectedResult: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.cleanup != nil {
				defer tt.cleanup()
			}

			if tt.envValue != "" {
				os.Setenv(tt.dataType, tt.envValue)
			}
			if tt.globalEnvValue != "" {
				os.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", tt.globalEnvValue)
			}

			result := IsOtlpProtocolGrpc(tt.dataType)
			if result != tt.expectedResult {
				t.Errorf("IsOtlpProtocolGrpc(%q) = %v, want %v", tt.dataType, result, tt.expectedResult)
			}
		})
	}
}

func TestIsInsecureHTTPEndpoint(t *testing.T) {
	tests := []struct {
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
		{"insecure flag", map[string]string{"OTEL_EXPORTER_OTLP_INSECURE": "true"}, true},
		{"signal insecure flag overrides general", map[string]string{
			"OTEL_EXPORTER_OTLP_INSECURE":      "true",
			"OTEL_EXPORTER_OTLP_LOGS_INSECURE": "false",
		}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range []string{
				"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
				"OTEL_EXPORTER_OTLP_INSECURE", "OTEL_EXPORTER_OTLP_LOGS_INSECURE",
			} {
				t.Setenv(k, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := IsInsecureHTTPEndpoint("LOGS"); got != tt.want {
				t.Errorf("IsInsecureHTTPEndpoint() = %v, want %v", got, tt.want)
			}
		})
	}
}
