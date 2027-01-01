package ginmetrics_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/wasilak/otelgo/httpmetrics"
	ginmetrics "github.com/wasilak/otelgo/httpmetrics/gin"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func serve(t *testing.T, target string) []metricdata.HistogramDataPoint[float64] {
	t.Helper()
	gin.SetMode(gin.TestMode)

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	r := gin.New()
	r.Use(ginmetrics.Middleware(httpmetrics.WithMeterProvider(provider)))
	r.GET("/users/:id", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/teapot", func(c *gin.Context) { c.String(http.StatusTeapot, "tea") })
	r.GET("/silent", func(c *gin.Context) {})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))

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
		t.Errorf("http.route = %q, want the template /users/:id", v.AsString())
	}
	if v, _ := attr(dps[0], "http.request.method"); v.AsString() != "GET" {
		t.Errorf("method = %q", v.AsString())
	}
	if v, _ := attr(dps[0], "http.response.status_code"); v.AsInt64() != 200 {
		t.Errorf("status = %d, want 200", v.AsInt64())
	}
}

func TestRecordsHandlerStatus(t *testing.T) {
	if v, _ := attr(serve(t, "/teapot")[0], "http.response.status_code"); v.AsInt64() != 418 {
		t.Errorf("status = %d, want 418", v.AsInt64())
	}
}

func TestHandlerThatWritesNothingIs200(t *testing.T) {
	if v, _ := attr(serve(t, "/silent")[0], "http.response.status_code"); v.AsInt64() != 200 {
		t.Errorf("status = %d, want 200 (what net/http sends)", v.AsInt64())
	}
}

func TestUnmatchedRouteHasNoRouteAttribute(t *testing.T) {
	dps := serve(t, "/no/such/path")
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
