package slog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func newRecordedLogger(t *testing.T, level slog.Level) (*slog.Logger, *bytes.Buffer) {
	t.Helper()

	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: level})

	return slog.New(NewTracingHandler(base)), &buf
}

func newTestTracer(t *testing.T) (trace.Tracer, *tracetest.SpanRecorder) {
	t.Helper()

	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = tp.Shutdown(context.WithoutCancel(t.Context())) })

	return tp.Tracer("test-scope", trace.WithInstrumentationVersion("1.2.3")), recorder
}

func decode(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("log output is not JSON: %v\n%s", err, buf)
	}

	return out
}

func TestHandleWithRecordingSDKSpan(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelDebug)
	tracer, _ := newTestTracer(t)

	ctx, span := tracer.Start(t.Context(), "my-span",
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.method", "GET"), attribute.Int("http.status", 200)),
	)
	defer span.End()

	logger.InfoContext(ctx, "hello", "user", "alice")

	got := decode(t, buf)
	sc := span.SpanContext()

	want := map[string]any{
		"msg":            "hello",
		"user":           "alice",
		"TraceId":        sc.TraceID().String(),
		"SpanId":         sc.SpanID().String(),
		"TraceFlags":     sc.TraceFlags().String(),
		"SpanName":       "my-span",
		"SpanKind":       "server",
		"SeverityText":   "INFO",
		"SeverityNumber": float64(9), // OTel INFO
		"Body":           "hello",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}

	attrs, ok := got["Attributes"].(map[string]any)
	if !ok {
		t.Fatalf("Attributes group missing: %v", got)
	}
	if attrs["http.method"] != "GET" || attrs["http.status"] != "200" {
		t.Errorf("Attributes = %v", attrs)
	}

	scope, ok := got["InstrumentationScope"].(map[string]any)
	if !ok {
		t.Fatalf("InstrumentationScope group missing: %v", got)
	}
	if scope["Name"] != "test-scope" || scope["Version"] != "1.2.3" {
		t.Errorf("InstrumentationScope = %v", scope)
	}

	for _, k := range []string{"Resource", "Timestamp", "ObservedTimestamp"} {
		if s, _ := got[k].(string); s == "" {
			t.Errorf("%s missing or empty", k)
		}
	}
}

func TestHandleSeverityMapping(t *testing.T) {
	tests := []struct {
		level slog.Level
		text  string
		num   float64
	}{
		{slog.LevelDebug, "DEBUG", 5},
		{slog.LevelInfo, "INFO", 9},
		{slog.LevelWarn, "WARN", 13},
		{slog.LevelError, "ERROR", 17},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			logger, buf := newRecordedLogger(t, slog.LevelDebug)
			tracer, _ := newTestTracer(t)
			ctx, span := tracer.Start(t.Context(), "s")
			defer span.End()

			logger.Log(ctx, tt.level, "m")

			got := decode(t, buf)
			if got["SeverityText"] != tt.text || got["SeverityNumber"] != tt.num {
				t.Errorf("severity = %v/%v, want %v/%v", got["SeverityText"], got["SeverityNumber"], tt.text, tt.num)
			}
		})
	}
}

func TestHandleErrorMarksSpan(t *testing.T) {
	logger, _ := newRecordedLogger(t, slog.LevelDebug)
	tracer, recorder := newTestTracer(t)

	tests := []struct {
		level slog.Level
		want  codes.Code
	}{
		{slog.LevelInfo, codes.Unset},
		{slog.LevelWarn, codes.Unset},
		{slog.LevelError, codes.Error},
	}

	for _, tt := range tests {
		t.Run(tt.level.String(), func(t *testing.T) {
			ctx, span := tracer.Start(t.Context(), "span-"+tt.level.String())
			logger.Log(ctx, tt.level, "boom")
			span.End()

			var found bool
			for _, ended := range recorder.Ended() {
				if ended.Name() == "span-"+tt.level.String() {
					found = true
					if ended.Status().Code != tt.want {
						t.Errorf("status = %v, want %v", ended.Status().Code, tt.want)
					}
					if tt.want == codes.Error && ended.Status().Description != "boom" {
						t.Errorf("status description = %q, want boom", ended.Status().Description)
					}
				}
			}
			if !found {
				t.Error("span not recorded")
			}
		})
	}
}

func TestHandleWithoutRecordingSpanLeavesRecordUntouched(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelInfo)

	tests := []struct {
		name string
		ctx  context.Context
	}{
		{"no span in context", t.Context()},
		{"non-recording span", trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled,
		}))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			logger.InfoContext(tt.ctx, "plain")

			got := decode(t, buf)
			if _, ok := got["TraceId"]; ok {
				t.Errorf("unexpected OTel fields added: %v", got)
			}
		})
	}
}

func TestEnabledRespectsUnderlyingLevel(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelError)

	logger.Info("dropped")
	if buf.Len() != 0 {
		t.Errorf("record below level was written: %s", buf)
	}
	if !logger.Enabled(t.Context(), slog.LevelError) {
		t.Error("error level should be enabled")
	}
}

func TestWithAttrsAndGroupKeepTracing(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelInfo)
	tracer, _ := newTestTracer(t)
	ctx, span := tracer.Start(t.Context(), "s")
	defer span.End()

	logger.With("svc", "api").WithGroup("req").InfoContext(ctx, "m", "id", 7)

	got := decode(t, buf)
	if got["svc"] != "api" {
		t.Errorf("With attr lost: %v", got)
	}
	// Attributes added after WithGroup land inside the group, the handler does not change that.
	req, ok := got["req"].(map[string]any)
	if !ok || req["id"] != float64(7) {
		t.Errorf("group attrs wrong: %v", got["req"])
	}
	if req["TraceId"] != span.SpanContext().TraceID().String() {
		t.Errorf("trace id not added to record: %v", req)
	}
}

func TestNewTracingHandlerDoesNotNest(t *testing.T) {
	base := slog.NewJSONHandler(&bytes.Buffer{}, nil)
	once := NewTracingHandler(base)
	twice := NewTracingHandler(once)

	if twice == once {
		t.Error("expected a new wrapper")
	}
	if twice.Handler() != slog.Handler(base) {
		t.Errorf("Handler() = %T, want the original base handler", twice.Handler())
	}
}

func TestAlignWithOTELSpecsWritesNothingToStdout(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = orig })

	// mockSpan is not a sdktrace.ReadOnlySpan.
	span := &mockSpan{isRecording: true, traceID: trace.TraceID{1}, spanID: trace.SpanID{1}, traceFlags: trace.FlagsSampled}
	out := alignWithOTELSpecs(slog.NewRecord(time.Now(), slog.LevelInfo, "m", 0), span)

	os.Stdout = orig
	_ = w.Close()
	written, _ := io.ReadAll(r)
	if len(written) != 0 {
		t.Errorf("wrote to stdout: %q", written)
	}

	// The non-span fields are still added.
	var names []string
	out.Attrs(func(a slog.Attr) bool { names = append(names, a.Key); return true })
	for _, want := range []string{"TraceId", "SeverityText", "Body"} {
		if !strings.Contains(strings.Join(names, ","), want) {
			t.Errorf("%s missing from %v", want, names)
		}
	}
}

// parseTimeString parses the output of time.Time.String(), ignoring the monotonic suffix.
func parseTimeString(t *testing.T, s string) time.Time {
	t.Helper()

	s, _, _ = strings.Cut(s, " m=")
	parsed, err := time.Parse("2006-01-02 15:04:05.999999999 -0700 MST", s)
	if err != nil {
		t.Fatalf("cannot parse %q: %v", s, err)
	}

	return parsed
}

func TestObservedTimestampIsNotSpanStartTime(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelInfo)
	tracer, _ := newTestTracer(t)
	ctx, span := tracer.Start(t.Context(), "s")
	defer span.End()

	time.Sleep(20 * time.Millisecond)
	logger.InfoContext(ctx, "m")

	got := decode(t, buf)
	start := span.(sdktrace.ReadOnlySpan).StartTime()
	observed := parseTimeString(t, got["ObservedTimestamp"].(string))
	if observed.Sub(start) < 10*time.Millisecond {
		t.Errorf("ObservedTimestamp %v is not later than span start %v", observed, start)
	}
}

func TestInvalidSpanContextOmitsTraceFields(t *testing.T) {
	span := &mockSpan{isRecording: true} // zero trace and span IDs

	out := alignWithOTELSpecs(slog.NewRecord(time.Now(), slog.LevelInfo, "m", 0), span)

	out.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "TraceId", "SpanId", "TraceFlags":
			t.Errorf("%s added for an invalid span context: %q", a.Key, a.Value)
		}
		return true
	})
}

// Timestamp is when the event occurred: the time of the slog record, not the span start.
func TestTimestampIsRecordTime(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelInfo)
	tracer, _ := newTestTracer(t)
	ctx, span := tracer.Start(t.Context(), "s")
	defer span.End()

	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	record := slog.NewRecord(want, slog.LevelInfo, "m", 0)
	if err := logger.Handler().Handle(ctx, record); err != nil {
		t.Fatal(err)
	}

	got := parseTimeString(t, decode(t, buf)["Timestamp"].(string))
	if !got.Equal(want) {
		t.Errorf("Timestamp = %v, want the record time %v", got, want)
	}
}

// slog allows a zero record time. Then the event time is not known, so use the current time.
func TestTimestampFallsBackToNowForZeroRecordTime(t *testing.T) {
	logger, buf := newRecordedLogger(t, slog.LevelInfo)
	tracer, _ := newTestTracer(t)
	ctx, span := tracer.Start(t.Context(), "s")
	defer span.End()

	before := time.Now().Add(-time.Second)
	if err := logger.Handler().Handle(ctx, slog.NewRecord(time.Time{}, slog.LevelInfo, "m", 0)); err != nil {
		t.Fatal(err)
	}

	got := parseTimeString(t, decode(t, buf)["Timestamp"].(string))
	if got.Before(before) {
		t.Errorf("Timestamp = %v, want about now", got)
	}
}

// Timestamp does not depend on the span, so spans that are not ReadOnlySpan get it too.
func TestTimestampPresentForNonReadOnlySpan(t *testing.T) {
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	span := &mockSpan{isRecording: true}

	out := alignWithOTELSpecs(slog.NewRecord(want, slog.LevelInfo, "m", 0), span)

	var found bool
	out.Attrs(func(a slog.Attr) bool {
		if a.Key == "Timestamp" {
			found = true
			if got := parseTimeString(t, a.Value.String()); !got.Equal(want) {
				t.Errorf("Timestamp = %v, want %v", got, want)
			}
		}
		return true
	})
	if !found {
		t.Error("Timestamp missing for a span that is not a ReadOnlySpan")
	}
}
