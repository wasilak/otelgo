package tracing

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/wasilak/otelgo/internal"
	"github.com/wasilak/otelgo/internal/testcollector"
)

func TestInitFailureDoesNotLeakGoroutines(t *testing.T) {
	c := testcollector.NewGRPC(t)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "grpc")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", c.URL)
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "bad")

	run := func() {
		if _, _, err := Init(context.Background(), Config{TLS: &internal.TLSConfig{Insecure: true}}); err == nil {
			t.Fatal("Init() with malformed OTEL_RESOURCE_ATTRIBUTES must fail")
		}
	}

	run() // warm up lazily started runtime goroutines
	settle := func() int {
		time.Sleep(200 * time.Millisecond)
		runtime.GC()
		return runtime.NumGoroutine()
	}
	before := settle()

	for range 20 {
		run()
	}

	if after := settle(); after > before+2 {
		t.Errorf("goroutines grew from %d to %d after 20 failed Init calls", before, after)
	}
}

func TestShutdownNilProvider(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Shutdown(ctx, nil) panicked: %v", r)
		}
	}()

	if err := Shutdown(context.Background(), nil); err != nil {
		t.Errorf("Shutdown(ctx, nil) = %v, want nil", err)
	}
}
