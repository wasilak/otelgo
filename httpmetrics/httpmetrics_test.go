package httpmetrics_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wasilak/otelgo/httpmetrics"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// collect serves one request through the middleware and returns the histogram data points.
func collect(t *testing.T, method string, route string, handler http.HandlerFunc) []metricdata.HistogramDataPoint[float64] {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	mw := httpmetrics.Middleware(
		func(*http.Request) string { return route },
		httpmetrics.WithMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))),
	)

	req := httptest.NewRequestWithContext(t.Context(), method, "/anything", nil)
	mw(handler).ServeHTTP(httptest.NewRecorder(), req)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}

	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "http.server.request.duration" {
				continue
			}
			if m.Unit != "s" {
				t.Errorf("unit = %q, want s", m.Unit)
			}
			return m.Data.(metricdata.Histogram[float64]).DataPoints
		}
	}

	t.Fatal("http.server.request.duration was not recorded")
	return nil
}

func attr(set attribute.Set, key string) (attribute.Value, bool) {
	return set.Value(attribute.Key(key))
}

func TestRecordsMethodRouteAndStatus(t *testing.T) {
	points := collect(t, http.MethodGet, "/users/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	if len(points) != 1 || points[0].Count != 1 {
		t.Fatalf("data points = %+v", points)
	}

	set := points[0].Attributes
	if v, _ := attr(set, "http.request.method"); v.AsString() != "GET" {
		t.Errorf("method = %v", v)
	}
	if v, _ := attr(set, "http.route"); v.AsString() != "/users/{id}" {
		t.Errorf("route = %v", v)
	}
	if v, _ := attr(set, "http.response.status_code"); v.AsInt64() != http.StatusTeapot {
		t.Errorf("status = %v", v)
	}
}

func TestStatusDefaultsTo200(t *testing.T) {
	points := collect(t, http.MethodGet, "/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	if v, _ := attr(points[0].Attributes, "http.response.status_code"); v.AsInt64() != 200 {
		t.Errorf("status = %v, want 200", v)
	}
}

// http.route is left out when the router has no match: a raw path would make the cardinality unbounded.
func TestOmitsRouteWhenUnknown(t *testing.T) {
	points := collect(t, http.MethodGet, "", func(w http.ResponseWriter, _ *http.Request) {})

	if _, ok := attr(points[0].Attributes, "http.route"); ok {
		t.Error("http.route must be absent when the route is unknown")
	}
}

// Methods outside the standard set share one value, so a client cannot create unlimited series.
func TestUnknownMethodIsOther(t *testing.T) {
	points := collect(t, "FROBNICATE", "/", func(w http.ResponseWriter, _ *http.Request) {})

	if v, _ := attr(points[0].Attributes, "http.request.method"); v.AsString() != "_OTHER" {
		t.Errorf("method = %v, want _OTHER", v)
	}
}

func TestKeepsFlusher(t *testing.T) {
	mw := httpmetrics.Middleware(func(*http.Request) string { return "/" })
	var isFlusher bool
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, isFlusher = w.(http.Flusher)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	if !isFlusher {
		t.Error("the wrapped ResponseWriter lost http.Flusher")
	}
}

// Frameworks that keep the route in their own context call Record directly.
func TestRecorderRecordsWithoutNetHTTPMiddleware(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	rec := httpmetrics.NewRecorder(httpmetrics.WithMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))))

	rec.Record(t.Context(), "POST", "/orders", 201, 120*time.Millisecond)
	rec.Record(t.Context(), "BREW", "", 418, time.Millisecond)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}

	points := rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Histogram[float64]).DataPoints
	if len(points) != 2 {
		t.Fatalf("data points = %d, want 2 (one per attribute set)", len(points))
	}
}

func TestPatternRouteDropsTheMethod(t *testing.T) {
	cases := map[string]string{
		"GET /users/{id}": "/users/{id}",
		"/health":         "/health",
		"":                "",
		"POST /":          "/",
	}

	for pattern, want := range cases {
		req := &http.Request{Pattern: pattern}
		if got := httpmetrics.PatternRoute(req); got != want {
			t.Errorf("PatternRoute(%q) = %q, want %q", pattern, got, want)
		}
	}
}
