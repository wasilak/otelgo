package fibermetrics_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/wasilak/otelgo/httpmetrics"
	fibermetrics "github.com/wasilak/otelgo/httpmetrics/fiber"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func serve(t *testing.T, target string) []metricdata.HistogramDataPoint[float64] {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	app := fiber.New()
	app.Use(fibermetrics.Middleware(httpmetrics.WithMeterProvider(provider)))
	app.Get("/", func(c fiber.Ctx) error { return c.SendString("root") })
	app.Get("/users/:id", func(c fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/created", func(c fiber.Ctx) error { return c.Status(http.StatusCreated).SendString("made") })
	app.Get("/teapot", func(c fiber.Ctx) error { return fiber.NewError(http.StatusTeapot, "tea") })
	app.Get("/boom", func(c fiber.Ctx) error { return errors.New("plain") })
	app.Get("/gone", func(c fiber.Ctx) error { return fiber.ErrNotFound }) // a handler's own 404
	app.Use("/api", func(c fiber.Ctx) error { return c.Next() })

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, target, nil))
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	_ = resp.Body.Close()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "http.server.request.duration" {
				return m.Data.(metricdata.Histogram[float64]).DataPoints
			}
		}
	}
	return nil
}

func attr(dp metricdata.HistogramDataPoint[float64], key string) (attribute.Value, bool) {
	return dp.Attributes.Value(attribute.Key(key))
}

func TestRecordsRouteTemplateMethodAndStatus(t *testing.T) {
	dps := serve(t, "/users/42")
	if len(dps) != 1 {
		t.Fatalf("got %d data points, want 1", len(dps))
	}
	if v, _ := attr(dps[0], "http.route"); v.AsString() != "/users/:id" {
		t.Errorf("http.route = %q, want the template /users/:id (not the raw path)", v.AsString())
	}
	if v, _ := attr(dps[0], "http.request.method"); v.AsString() != "GET" {
		t.Errorf("method = %q", v.AsString())
	}
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 200 {
		t.Errorf("status = %d, want 200", v.AsInt64())
	}
}

func TestRootRouteIsRecorded(t *testing.T) {
	dps := serve(t, "/")
	if v, ok := attr(dps[0], "http.route"); !ok || v.AsString() != "/" {
		t.Errorf("http.route = %q (set=%v), want /", v.AsString(), ok)
	}
}

func TestStatusSetByHandler(t *testing.T) {
	if v, _ := attr(serve(t, "/created")[0], "http.response.status_code"); v.AsInt64() != 201 {
		t.Errorf("status = %d, want 201", v.AsInt64())
	}
}

func TestStatusFromReturnedError(t *testing.T) {
	// Fiber's error handler runs after the middleware, so the status comes from the error.
	if v, _ := attr(serve(t, "/teapot")[0], "http.response.status_code"); v.AsInt64() != 418 {
		t.Errorf("status = %d, want 418 from fiber.NewError", v.AsInt64())
	}
	if v, _ := attr(serve(t, "/boom")[0], "http.response.status_code"); v.AsInt64() != 500 {
		t.Errorf("status = %d, want 500 for a plain error", v.AsInt64())
	}
}

func TestHandlerOwn404KeepsItsRoute(t *testing.T) {
	dps := serve(t, "/gone")
	if v, ok := attr(dps[0], "http.route"); !ok || v.AsString() != "/gone" {
		t.Errorf("http.route = %q (set=%v), want /gone: a 404 from a matched handler is not an unmatched request", v.AsString(), ok)
	}
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 404 {
		t.Errorf("status = %d, want 404", v.AsInt64())
	}
}

func TestUnmatchedRouteHasNoRouteAttribute(t *testing.T) {
	for _, target := range []string{"/no/such/path", "/api/unknown"} {
		dps := serve(t, target)
		if len(dps) != 1 {
			t.Fatalf("%s: got %d data points, want 1", target, len(dps))
		}
		if _, ok := attr(dps[0], "http.route"); ok {
			t.Errorf("%s: http.route set for an unmatched request; the raw path would make series unbounded", target)
		}
		if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 404 {
			t.Errorf("%s: status = %d, want 404", target, v.AsInt64())
		}
	}
}
