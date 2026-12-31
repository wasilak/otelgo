// Package httpmetrics records server-side HTTP request duration as an OpenTelemetry histogram.
//
// It is plain net/http middleware, so it needs no framework package. Use it directly with
// net/http, chi and gorilla/mux. For echo, gin and fiber wrap it with their standard adapters
// (see the docs/FRAMEWORKS.md guide).
//
// The metric follows the OpenTelemetry HTTP semantic conventions:
// "http.server.request.duration" in seconds, with the attributes http.request.method,
// http.route (when known) and http.response.status_code.
package httpmetrics

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const instrumentation = "github.com/wasilak/otelgo/httpmetrics"

// durationBuckets are the bucket boundaries advised by the semantic conventions, in seconds.
var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}

// knownMethods are the methods kept as they are. Others become "_OTHER", so a client cannot
// create an unlimited number of series with made-up methods.
var knownMethods = map[string]struct{}{
	http.MethodGet: {}, http.MethodHead: {}, http.MethodPost: {}, http.MethodPut: {},
	http.MethodDelete: {}, http.MethodConnect: {}, http.MethodOptions: {},
	http.MethodTrace: {}, http.MethodPatch: {},
}

// Option changes how Middleware records.
type Option func(*config)

type config struct {
	provider metric.MeterProvider
}

// WithMeterProvider sets the meter provider. The default is the global one, which
// metrics.Init from this module installs.
func WithMeterProvider(provider metric.MeterProvider) Option {
	return func(c *config) { c.provider = provider }
}

// Recorder records request durations. Use Middleware for net/http handlers. Use a Recorder
// directly in a framework that keeps the route in its own context, such as echo, gin or fiber.
type Recorder struct {
	duration metric.Float64Histogram
}

// NewRecorder creates the histogram on the meter provider (the global one by default).
func NewRecorder(opts ...Option) *Recorder {
	cfg := config{provider: otel.GetMeterProvider()}
	for _, opt := range opts {
		opt(&cfg)
	}

	// An error here means an invalid instrument name. This one is valid.
	duration, _ := cfg.provider.Meter(instrumentation).Float64Histogram(
		"http.server.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of HTTP server requests."),
		metric.WithExplicitBucketBoundaries(durationBuckets...),
	)

	return &Recorder{duration: duration}
}

// Record adds one request. route is the route template, for example "/users/{id}". Pass ""
// when there is no match: http.route is then left out, because the raw path would make the
// number of series unbounded.
func (r *Recorder) Record(ctx context.Context, method, route string, status int, elapsed time.Duration) {
	if _, ok := knownMethods[method]; !ok {
		method = "_OTHER"
	}

	attrs := []attribute.KeyValue{
		attribute.String("http.request.method", method),
		attribute.Int("http.response.status_code", status),
	}
	if route != "" {
		attrs = append(attrs, attribute.String("http.route", route))
	}

	r.duration.Record(ctx, elapsed.Seconds(), metric.WithAttributes(attrs...))
}

// Middleware records the duration of every request. route returns the route template of the
// request (for example "/users/{id}"). It runs after the handler, when routers know the match.
func Middleware(route func(*http.Request) string, opts ...Option) func(http.Handler) http.Handler {
	recorder := NewRecorder(opts...)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

			next.ServeHTTP(rec, r)

			recorder.Record(r.Context(), r.Method, route(r), rec.status, time.Since(start))
		})
	}
}

// statusRecorder captures the status code. Unwrap keeps http.ResponseController (Hijack,
// deadlines) working, and Flush keeps the http.Flusher assertion working.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Flush() { _ = http.NewResponseController(s.ResponseWriter).Flush() }

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// PatternRoute returns the route template of a request routed by the standard http.ServeMux
// (Go 1.23+), without the method: "GET /users/{id}" gives "/users/{id}". Use it as the route
// function of Middleware. It returns "" for an unmatched request.
//
// shortcut: a pattern with a host ("example.com/path") is returned with the host. Upgrade to
// cutting the host if you register host patterns.
func PatternRoute(r *http.Request) string {
	if _, path, found := strings.Cut(r.Pattern, " "); found {
		return path
	}

	return r.Pattern
}
