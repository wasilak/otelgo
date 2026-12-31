// Request duration metrics for a net/http service, printed instead of exported.
// In a real service, build the meter provider with metrics.NewBuilder() and leave out
// WithMeterProvider: the middleware then uses the global provider that metrics.Init installs.
//
//	go run ./examples/http-metrics
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/wasilak/otelgo/httpmetrics"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func main() {
	ctx := context.Background()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer provider.Shutdown(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "user %s", r.PathValue("id"))
	})

	// Go 1.23+ fills r.Pattern after routing, so PatternRoute gives the route template.
	// Many different ids give one series: "/users/{id}", not one per id.
	handler := httpmetrics.Middleware(
		httpmetrics.PatternRoute,
		httpmetrics.WithMeterProvider(provider),
	)(mux)

	for _, path := range []string{"/users/1", "/users/2", "/missing"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		panic(err)
	}

	for _, point := range rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Histogram[float64]).DataPoints {
		route, _ := point.Attributes.Value("http.route")
		status, _ := point.Attributes.Value("http.response.status_code")
		fmt.Printf("route=%q status=%d requests=%d\n", route.AsString(), status.AsInt64(), point.Count)
	}
}
