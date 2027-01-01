# Web frameworks

`httpmetrics` records the OpenTelemetry metric `http.server.request.duration` (seconds, with `http.request.method`, `http.route` and `http.response.status_code`). It has two parts:

- `httpmetrics.Middleware(route)` is plain `net/http` middleware. Use it where the router exposes the route template through `*http.Request`.
- `httpmetrics.NewRecorder()` and `Record(...)` are for frameworks that keep the route in their own context. You write a short middleware that calls `Record`.

Both use the global meter provider, which `metrics.Init` installs. Pass `httpmetrics.WithMeterProvider(...)` to use another.

`http.route` is the route **template** (`/users/{id}`), never the raw path. A request that matches no route has no `http.route` attribute. Methods outside the standard set are recorded as `_OTHER`. Both keep the number of series bounded.

Set up the providers once, and shut them down at exit (see the [README](../README.md)):

```go
_, meterProvider, _ := metrics.NewBuilder().Build(ctx)
defer metrics.Shutdown(ctx, meterProvider)
```

The snippets below compile against these versions: gin 1.x, echo v4, chi v5, gorilla/mux 1.x, fiber v2. Echo v5, gin and Fiber v3 have ready adapter modules (see below).

## net/http (Go 1.23+)

```go
handler := httpmetrics.Middleware(httpmetrics.PatternRoute)(mux)
```

Runnable: [`examples/http-metrics`](../examples/http-metrics).

## chi

```go
func chiRoute(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		return rc.RoutePattern() // read after the handler ran, so the match is known
	}
	return ""
}

r := chi.NewRouter()
r.Use(httpmetrics.Middleware(chiRoute))
```

## gorilla/mux

```go
func gorillaRoute(r *http.Request) string {
	if route := mux.CurrentRoute(r); route != nil {
		tmpl, _ := route.GetPathTemplate()
		return tmpl
	}
	return ""
}

r := mux.NewRouter()
r.Use(httpmetrics.Middleware(gorillaRoute))
```

## gin

Gin has a ready adapter in its own module, so the core module does not depend on Gin:

```sh
go get github.com/wasilak/otelgo/httpmetrics/gin
```

```go
import ginmetrics "github.com/wasilak/otelgo/httpmetrics/gin"

r := gin.New()
r.Use(ginmetrics.Middleware())
```

`http.route` is Gin's registered path (`/users/:id`) and is left out when nothing matched. It accepts the `httpmetrics` options, for example `httpmetrics.WithMeterProvider`. Without the module, the same with a `Recorder`:

```go
rec := httpmetrics.NewRecorder()

r := gin.New()
r.Use(func(c *gin.Context) {
	start := time.Now()
	c.Next()
	rec.Record(c.Request.Context(), c.Request.Method, c.FullPath(), c.Writer.Status(), time.Since(start))
})
```

`c.FullPath()` is empty for an unmatched request, which is what `Record` expects.

## echo (v5)

Echo v5 has a ready adapter in its own module, so the core module does not depend on Echo:

```sh
go get github.com/wasilak/otelgo/httpmetrics/echo
```

```go
import echometrics "github.com/wasilak/otelgo/httpmetrics/echo"

e := echo.New()
e.Use(echometrics.Middleware())
```

`http.route` is Echo's registered path (`/users/:id`) and is left out when nothing matched. The status is the one the client receives, also for a handler that returns an error. It accepts the `httpmetrics` options, for example `httpmetrics.WithMeterProvider`.

## echo (v4)

```go
rec := httpmetrics.NewRecorder()

e := echo.New()
e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		start := time.Now()
		err := next(c)
		if err != nil {
			c.Error(err) // echo sets the status of a failed request here, so read it after
		}
		rec.Record(c.Request().Context(), c.Request().Method, c.Path(), c.Response().Status, time.Since(start))
		return nil
	}
})
```

## fiber (v3)

Fiber v3 has a ready adapter in its own module, so the core module does not depend on Fiber:

```sh
go get github.com/wasilak/otelgo/httpmetrics/fiber
```

```go
import fibermetrics "github.com/wasilak/otelgo/httpmetrics/fiber"

app := fiber.New()
app.Use(fibermetrics.Middleware()) // register it before the routes
```

`http.route` is Fiber's registered path (`/users/:id`) and is left out when no route handled the request. The status of a returned error is read from the error (`*fiber.Error` keeps its code, any other error is 500), which assumes the default error handler.

## fiber (v2)

```go
rec := httpmetrics.NewRecorder()

app := fiber.New()
app.Use(func(c *fiber.Ctx) error {
	start := time.Now()
	err := c.Next()

	status := c.Response().StatusCode()
	if err != nil { // fiber sets the status of a failed request after the middleware
		status = fiber.StatusInternalServerError
		var fe *fiber.Error
		if errors.As(err, &fe) {
			status = fe.Code
		}
	}

	rec.Record(c.UserContext(), c.Method(), c.Route().Path, status, time.Since(start))
	return err
})
```

All five run together, with the same routes, in [go-hello-world](https://github.com/wasilak/go-hello-world).

## Tracing

Traces need a middleware per framework as well. The OpenTelemetry contrib packages `otelgin`, `otelecho`, `otelmux`, `otelchi` and `otelfiber` do that. They use the global tracer provider that `tracing.Init` installs.
