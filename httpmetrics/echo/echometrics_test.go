package echometrics_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/wasilak/otelgo/httpmetrics"
	echometrics "github.com/wasilak/otelgo/httpmetrics/echo"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// serve runs one request through an echo app that uses the middleware and returns the
// recorded data points of http.server.request.duration.
func serve(t *testing.T, method, target string) []metricdata.HistogramDataPoint[float64] {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	e := echo.New()
	e.Use(echometrics.Middleware(httpmetrics.WithMeterProvider(provider)))
	e.GET("/users/:id", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
	e.GET("/created", func(c *echo.Context) error { return c.String(http.StatusCreated, "made") })
	e.GET("/missing", func(c *echo.Context) error { return echo.NewHTTPError(http.StatusNotFound, "no") })
	e.GET("/wrote-then-failed", func(c *echo.Context) error {
		_ = c.String(http.StatusAccepted, "sent")
		return echo.NewHTTPError(http.StatusBadGateway, "late error")
	})
	e.GET("/boom", func(c *echo.Context) error { return http.ErrAbortHandler })

	e.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, target, nil))

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "http.server.request.duration" {
				continue
			}
			return m.Data.(metricdata.Histogram[float64]).DataPoints
		}
	}
	return nil
}

func attr(dp metricdata.HistogramDataPoint[float64], key string) (attribute.Value, bool) {
	return dp.Attributes.Value(attribute.Key(key))
}

func TestRecordsRouteTemplateMethodAndStatus(t *testing.T) {
	dps := serve(t, http.MethodGet, "/users/42")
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

func TestStatusOfCommittedResponse(t *testing.T) {
	dps := serve(t, http.MethodGet, "/created")
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 201 {
		t.Errorf("status = %d, want 201", v.AsInt64())
	}
}

// A handler that already sent its response and then returned an error: the client saw 202,
// so 202 is what is recorded, not the error's 502.
func TestCommittedResponseWinsOverLateError(t *testing.T) {
	dps := serve(t, http.MethodGet, "/wrote-then-failed")
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 202 {
		t.Errorf("status = %d, want 202 (what the client received)", v.AsInt64())
	}
}

func TestStatusFromReturnedError(t *testing.T) {
	// The error handler runs after the middleware, so the status comes from the error.
	dps := serve(t, http.MethodGet, "/missing")
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 404 {
		t.Errorf("status = %d, want 404 from echo.NewHTTPError", v.AsInt64())
	}
	dps = serve(t, http.MethodGet, "/boom")
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 500 {
		t.Errorf("status = %d, want 500 for a plain error", v.AsInt64())
	}
}

func TestUnmatchedRouteHasNoRouteAttribute(t *testing.T) {
	dps := serve(t, http.MethodGet, "/no/such/path")
	if len(dps) != 1 {
		t.Fatalf("got %d data points, want 1", len(dps))
	}
	if _, ok := attr(dps[0], "http.route"); ok {
		t.Error("http.route set for an unmatched request; the raw path would make series unbounded")
	}
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 404 {
		t.Errorf("status = %d, want 404", v.AsInt64())
	}
}
