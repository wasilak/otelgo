package tracing

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wasilak/otelgo/internal"
	"github.com/wasilak/otelgo/internal/testcollector"
)

func TestInit(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	// Metrics are started too when enabled, so they need an endpoint to export to.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{
			name: "basic initialization",
			config: Config{
				HostMetricsEnabled:     false,
				RuntimeMetricsEnabled:  false,
				HostMetricsInterval:    2 * time.Second,
				RuntimeMetricsInterval: 2 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "with host metrics enabled",
			config: Config{
				HostMetricsEnabled:     true,
				RuntimeMetricsEnabled:  false,
				HostMetricsInterval:    2 * time.Second,
				RuntimeMetricsInterval: 2 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "with runtime metrics enabled",
			config: Config{
				HostMetricsEnabled:     false,
				RuntimeMetricsEnabled:  true,
				HostMetricsInterval:    2 * time.Second,
				RuntimeMetricsInterval: 2 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "with both metrics enabled",
			config: Config{
				HostMetricsEnabled:     true,
				RuntimeMetricsEnabled:  true,
				HostMetricsInterval:    2 * time.Second,
				RuntimeMetricsInterval: 2 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "with custom intervals",
			config: Config{
				HostMetricsEnabled:     true,
				RuntimeMetricsEnabled:  true,
				HostMetricsInterval:    5 * time.Second,
				RuntimeMetricsInterval: 10 * time.Second,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			ctx, provider, err := Init(ctx, tt.config)

			if (err != nil) != tt.wantErr {
				t.Errorf("Init() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && provider == nil {
				t.Error("Init() returned nil provider but no error")
			}

			if provider != nil {
				err = Shutdown(ctx, provider)
				if err != nil {
					t.Errorf("Shutdown() error = %v", err)
				}
			}
		})
	}
}

func TestShutdown(t *testing.T) {
	ctx := t.Context()
	config := Config{
		HostMetricsEnabled:     false,
		RuntimeMetricsEnabled:  false,
		HostMetricsInterval:    2 * time.Second,
		RuntimeMetricsInterval: 2 * time.Second,
	}

	// Initialize a provider for shutdown testing
	_, provider, err := Init(ctx, config)
	if err != nil {
		t.Fatalf("Failed to initialize provider for shutdown test: %v", err)
	}

	// Test first shutdown - should succeed
	err = Shutdown(ctx, provider)
	if err != nil {
		t.Errorf("First Shutdown() error = %v", err)
	}
}

func TestInitWithTLSValidation(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	// Metrics are started too when enabled, so they need an endpoint to export to.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	tests := []struct {
		name    string
		config  Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "conflicting insecure and CA cert",
			config: Config{
				TLS: &internal.TLSConfig{
					Insecure:   true,
					CACertPath: "/path/to/ca.pem",
				},
			},
			wantErr: true,
			errMsg:  "invalid TLS configuration",
		},
		{
			name: "missing client key",
			config: Config{
				TLS: &internal.TLSConfig{
					ClientCertPath: "/path/to/cert.pem",
				},
			},
			wantErr: true,
			errMsg:  "invalid TLS configuration",
		},
		{
			name: "invalid CA cert path",
			config: Config{
				TLS: &internal.TLSConfig{
					CACertPath: "/nonexistent/path/ca.pem",
				},
			},
			wantErr: true,
			errMsg:  "failed to build TLS config",
		},
		{
			name: "valid insecure config",
			config: Config{
				TLS: &internal.TLSConfig{
					Insecure: true,
				},
			},
			wantErr: false,
		},
		{
			name: "valid config with both metrics enabled",
			config: Config{
				HostMetricsEnabled:     true,
				RuntimeMetricsEnabled:  true,
				HostMetricsInterval:    5 * time.Second,
				RuntimeMetricsInterval: 10 * time.Second,
				TLS: &internal.TLSConfig{
					Insecure: true,
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			_, provider, err := Init(ctx, tt.config)

			if (err != nil) != tt.wantErr {
				t.Errorf("Init() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantErr && err != nil {
				if tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Init() error message should contain '%s', got '%v'", tt.errMsg, err)
				}
			}

			if provider != nil {
				err = Shutdown(ctx, provider)
				if err != nil {
					t.Errorf("Shutdown() error = %v", err)
				}
			}
		})
	}
}

func TestInitBackwardCompatibility(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	// Metrics are started too when enabled, so they need an endpoint to export to.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	ctx := t.Context()
	config := Config{
		HostMetricsEnabled:     true,
		RuntimeMetricsEnabled:  false,
		HostMetricsInterval:    2 * time.Second,
		RuntimeMetricsInterval: 2 * time.Second,
	}

	// Initialize without TLS config for backward compatibility
	_, provider, err := Init(ctx, config)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if provider == nil {
		t.Error("Init() returned nil provider but no error")
	}

	if provider != nil {
		err = Shutdown(ctx, provider)
		if err != nil {
			t.Errorf("Shutdown() error = %v", err)
		}
	}
}

func TestInitWithErrorScenarios(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "error-test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	ctx := t.Context()

	scenarios := []struct {
		name          string
		config        Config
		expectError   bool
		errorContains string
	}{
		{
			name: "valid config",
			config: Config{
				HostMetricsEnabled:     false,
				RuntimeMetricsEnabled:  false,
				HostMetricsInterval:    2 * time.Second,
				RuntimeMetricsInterval: 2 * time.Second,
			},
			expectError: false,
		},
		{
			name: "invalid TLS config - conflicting settings",
			config: Config{
				TLS: &internal.TLSConfig{
					Insecure:   true,
					CACertPath: "/nonexistent/ca.pem", // Can't have both Insecure and CA cert
				},
			},
			expectError:   true,
			errorContains: "cannot specify both Insecure=true and CACertPath",
		},
		{
			name: "invalid TLS config - missing client key",
			config: Config{
				TLS: &internal.TLSConfig{
					ClientCertPath: "/path/to/cert.pem",
					// Missing ClientKeyPath
				},
			},
			expectError:   true,
			errorContains: "invalid TLS configuration",
		},
		{
			name: "invalid TLS config - invalid CA path",
			config: Config{
				TLS: &internal.TLSConfig{
					CACertPath: "/definitely/nonexistent/ca.pem",
				},
			},
			expectError:   true,
			errorContains: "failed to read CA certificate",
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			_, provider, err := Init(ctx, scenario.config)

			if (err != nil) != scenario.expectError {
				t.Errorf("Init() error = %v, expectError %v", err, scenario.expectError)
			}

			if scenario.expectError && err != nil {
				if scenario.errorContains != "" && !strings.Contains(err.Error(), scenario.errorContains) {
					t.Errorf("Expected error to contain '%s', but got: %v", scenario.errorContains, err)
				}
			}

			if provider != nil {
				_ = Shutdown(ctx, provider)
			}
		})
	}
}

func TestInitWithInvalidEndpoint(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "invalid-endpoint-test")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")

	ctx := t.Context()

	// Test with an invalid endpoint - this will cause errors during actual export attempts
	// but Init should still succeed if the configuration is valid
	config := Config{
		TLS: &internal.TLSConfig{
			Insecure: true, // Use insecure to avoid certificate validation issues
		},
	}

	_, provider, err := Init(ctx, config)
	if err != nil {
		// This might fail depending on network connectivity, which is okay for this test
		t.Logf("Init with invalid endpoint returned error (could happen): %v", err)
	} else {
		// If initialization succeeded, we should still be able to shutdown properly
		if provider != nil {
			_ = Shutdown(ctx, provider)
		}
	}
}

func TestInitConcurrency(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	ctx := t.Context()
	var wg sync.WaitGroup
	const numGoroutines = 50

	// Test concurrent initialization
	for i := range numGoroutines {
		wg.Go(func() {
			// Each goroutine gets its own config to test isolation
			config := Config{
				HostMetricsEnabled:     false,
				RuntimeMetricsEnabled:  false,
				HostMetricsInterval:    2 * time.Second,
				RuntimeMetricsInterval: 2 * time.Second,
			}
			_, provider, err := Init(ctx, config)
			if err != nil {
				t.Errorf("Tracing Init failed for goroutine %d: %v", i, err)
				return
			}
			if provider != nil {
				_ = Shutdown(ctx, provider)
			}
		})
	}

	wg.Wait()
}

func TestInitErrorPaths(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{
			name: "invalid TLS config - conflicting insecure and CA cert",
			config: Config{
				TLS: &internal.TLSConfig{
					Insecure:   true,
					CACertPath: "/path/to/ca.pem",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid TLS config - missing client key",
			config: Config{
				TLS: &internal.TLSConfig{
					ClientCertPath: "/path/to/cert.pem",
				},
			},
			wantErr: true,
		},
		{
			name: "invalid TLS config - invalid CA cert path",
			config: Config{
				TLS: &internal.TLSConfig{
					CACertPath: "/nonexistent/path/ca.pem",
				},
			},
			wantErr: true,
		},
		{
			name: "valid config with host metrics enabled",
			config: Config{
				HostMetricsEnabled: true,
			},
			wantErr: false,
		},
		{
			name: "valid config with runtime metrics enabled",
			config: Config{
				RuntimeMetricsEnabled: true,
			},
			wantErr: false,
		},
		{
			name: "valid config with both metrics enabled",
			config: Config{
				HostMetricsEnabled:    true,
				RuntimeMetricsEnabled: true,
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			_, provider, err := Init(ctx, tt.config)

			if (err != nil) != tt.wantErr {
				t.Errorf("Init() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if provider != nil {
				_ = Shutdown(ctx, provider)
			}
		})
	}
}

func countGoroutines() int {
	return runtime.NumGoroutine()
}

func TestGoroutineLeak(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	collector := testcollector.NewHTTP(t, false)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL)

	baseGoroutines := countGoroutines()

	ctx := t.Context()

	// Initialize tracing provider
	_, provider, err := Init(ctx, Config{})
	if err != nil {
		t.Fatalf("Failed to initialize tracing: %v", err)
	}

	// Shutdown tracing provider
	if err := Shutdown(ctx, provider); err != nil {
		t.Errorf("Failed to shutdown tracing provider: %v", err)
	}

	// Drop the keep-alive connection to the collector, it is not an Init leak.
	collector.CloseClientConnections()

	// Allow background goroutines to wind down (bounded wait, no fixed sleep).
	for deadline := time.Now().Add(2 * time.Second); countGoroutines() > baseGoroutines && time.Now().Before(deadline); {
		runtime.Gosched()
		time.Sleep(5 * time.Millisecond)
	}

	finalGoroutines := countGoroutines()

	// Everything Init started must be gone once Shutdown returned and the wait above settled.
	if finalGoroutines > baseGoroutines {
		t.Errorf("Potential goroutine leak detected: started with %d goroutines, ended with %d", baseGoroutines, finalGoroutines)
	}
}

func TestContextCancellation(t *testing.T) {
	// Set test environment
	t.Setenv("OTEL_SERVICE_NAME", "test-service")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "http")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", testcollector.NewHTTP(t, false).URL)

	// Create a context with timeout
	ctx, cancel := context.WithTimeout(t.Context(), 1*time.Second)
	defer cancel()

	// Initialize tracing provider
	_, provider, err := Init(ctx, Config{})
	if err != nil {
		t.Fatalf("Failed to initialize tracing: %v", err)
	}

	// Shutdown tracing provider with the same context
	if err := Shutdown(ctx, provider); err != nil {
		// For this test, we expect potential errors due to the connection attempt
		// The important thing is that it doesn't hang
		t.Logf("Shutdown returned error (expected): %v", err)
	}

	// Check that context is still valid (not cancelled by the test operations)
	if ctx.Err() != nil {
		t.Errorf("Context was unexpectedly cancelled: %v", ctx.Err())
	}
}

func TestConfigurationValidation(t *testing.T) {
	// Test default configuration values
	t.Setenv("OTEL_SERVICE_NAME", "test-default-service")

	ctx := t.Context()

	// Test with empty config to ensure defaults work
	config := Config{}
	_, provider, err := Init(ctx, config)
	if err != nil {
		t.Errorf("Init with empty config should succeed: %v", err)
	}
	if provider == nil {
		t.Error("Provider should not be nil with empty config")
	}
	if err := Shutdown(ctx, provider); err != nil {
		t.Logf("Shutdown error (expected): %v", err)
	}

	// Test with custom config to ensure defaults are properly preserved
	configWithMetrics := Config{
		HostMetricsEnabled: true,
	}
	_, provider2, err := Init(ctx, configWithMetrics)
	if err != nil {
		t.Errorf("Init with custom config should succeed: %v", err)
	}
	if provider2 == nil {
		t.Error("Provider should not be nil with custom config")
	}
	if err := Shutdown(ctx, provider2); err != nil {
		t.Logf("Shutdown error (expected): %v", err)
	}
}
