package tracing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace"
)

// initWithMetrics runs Init with host and runtime metrics against a local endpoint that counts
// metric exports, and waits until the first export arrives.
func initWithMetrics(t *testing.T) (context.Context, *trace.TracerProvider, *atomic.Int64) {
	t.Helper()

	hits := &atomic.Int64{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/metrics" {
			hits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", srv.URL+"/v1/metrics")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", srv.URL+"/v1/traces")

	ctx, tp, err := Init(t.Context(), Config{
		HostMetricsEnabled:     true,
		HostMetricsInterval:    20 * time.Millisecond,
		RuntimeMetricsEnabled:  true,
		RuntimeMetricsInterval: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	eventually(t, func() bool { return hits.Load() > 0 }, "no metrics were exported")

	return ctx, tp, hits
}

// assertExportsStopped checks that no metric export arrives after shutdown returned.
func assertExportsStopped(t *testing.T, hits *atomic.Int64) {
	t.Helper()

	after := hits.Load()
	time.Sleep(200 * time.Millisecond) // ten intervals
	if got := hits.Load(); got != after {
		t.Errorf("metrics are still exported after shutdown: %d new exports", got-after)
	}
}

func TestShutdownMetricsStopsExports(t *testing.T) {
	ctx, tp, hits := initWithMetrics(t)
	t.Cleanup(func() { _ = tp.Shutdown(context.WithoutCancel(ctx)) })

	if err := ShutdownMetrics(ctx, tp); err != nil {
		t.Fatalf("ShutdownMetrics() error = %v", err)
	}

	assertExportsStopped(t, hits)
}

// Shutdown is what callers already defer, so it must clean up the metric readers too.
func TestShutdownAlsoStopsMetrics(t *testing.T) {
	ctx, tp, hits := initWithMetrics(t)

	if err := Shutdown(ctx, tp); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}

	assertExportsStopped(t, hits)
}

func TestShutdownMetricsIsIdempotent(t *testing.T) {
	ctx, tp, _ := initWithMetrics(t)
	t.Cleanup(func() { _ = tp.Shutdown(context.WithoutCancel(ctx)) })

	for range 2 {
		if err := ShutdownMetrics(ctx, tp); err != nil {
			t.Fatalf("ShutdownMetrics() error = %v", err)
		}
	}
}

func TestShutdownMetricsWithoutMetrics(t *testing.T) {
	if err := ShutdownMetrics(t.Context(), nil); err != nil {
		t.Errorf("ShutdownMetrics(nil) error = %v", err)
	}

	ctx, tp, err := Init(t.Context(), Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tp.Shutdown(context.WithoutCancel(ctx)) })

	if err := ShutdownMetrics(ctx, tp); err != nil {
		t.Errorf("ShutdownMetrics() with no metrics error = %v", err)
	}
}

// Providers belong to the tracer provider Init returned, so one shutdown must not touch another Init.
func TestShutdownMetricsIsPerProvider(t *testing.T) {
	ctxA, tpA, hitsA := initWithMetrics(t)
	t.Cleanup(func() { _ = tpA.Shutdown(context.WithoutCancel(ctxA)) })

	ctxB, tpB, hitsB := initWithMetrics(t)
	t.Cleanup(func() { _ = tpB.Shutdown(context.WithoutCancel(ctxB)) })

	if err := ShutdownMetrics(ctxA, tpA); err != nil {
		t.Fatal(err)
	}
	assertExportsStopped(t, hitsA)

	// B reads its own endpoint, which is still being exported to.
	before := hitsB.Load()
	eventually(t, func() bool { return hitsB.Load() > before }, "ShutdownMetrics of one Init stopped another Init")
}
