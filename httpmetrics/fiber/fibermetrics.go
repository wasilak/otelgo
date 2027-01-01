// Package fibermetrics records http.server.request.duration for Fiber v3 applications.
//
// It is a thin adapter over github.com/wasilak/otelgo/httpmetrics: the same metric, the
// same attributes, the route template taken from Fiber. It lives in its own module so that
// the core otelgo module does not depend on Fiber. For Fiber v2 use httpmetrics.Recorder
// directly (see docs/FRAMEWORKS.md).
//
//	app := fiber.New()
//	app.Use(fibermetrics.Middleware())
package fibermetrics

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/wasilak/otelgo/httpmetrics"
)

// Middleware records the duration of every request. http.route is Fiber's registered path
// (for example "/users/:id") and is left out when no route handled the request, so unknown
// paths do not create series. Options are those of the httpmetrics package, for example
// httpmetrics.WithMeterProvider.
//
// Register it before the routes it should measure.
func Middleware(opts ...httpmetrics.Option) fiber.Handler {
	recorder := httpmetrics.NewRecorder(opts...)

	return func(c fiber.Ctx) error {
		start := time.Now()

		err := c.Next()

		// When nothing matched, Fiber leaves the last middleware route in c.Route().
		route := ""
		if r := c.Route(); r != nil && !r.IsMiddleware() {
			route = r.Path
		}

		// Fiber reuses the request buffers, so the method must be copied before it is stored
		// in the metric attributes.
		recorder.Record(c.Context(), strings.Clone(c.Method()), route, status(c, err), time.Since(start))

		return err
	}
}

// status is the status code the client gets. Fiber's error handler runs after this middleware,
// so for a returned error the status comes from the error.
//
// shortcut: assumes the default error handler (a *fiber.Error keeps its code, any other error
// is 500). A custom fiber.Config.ErrorHandler that maps errors differently is not seen here;
// upgrade by reading the status after the handler, for example with a wrapper around ErrorHandler.
func status(c fiber.Ctx, err error) int {
	if err == nil {
		return c.Response().StatusCode()
	}

	var fe *fiber.Error
	if errors.As(err, &fe) {
		return fe.Code
	}

	return http.StatusInternalServerError
}
