// Package echometrics records http.server.request.duration for Echo v5 applications.
//
// It is a thin adapter over github.com/wasilak/otelgo/httpmetrics: the same metric, the
// same attributes, the route template taken from Echo. It lives in its own module so that
// the core otelgo module does not depend on Echo.
//
//	e := echo.New()
//	e.Use(echometrics.Middleware())
package echometrics

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/wasilak/otelgo/httpmetrics"
)

// Middleware records the duration of every request. http.route is Echo's registered path
// (for example "/users/:id") and is left out when no route matched. Options are those of
// the httpmetrics package, for example httpmetrics.WithMeterProvider.
func Middleware(opts ...httpmetrics.Option) echo.MiddlewareFunc {
	recorder := httpmetrics.NewRecorder(opts...)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()

			err := next(c)

			req := c.Request()
			recorder.Record(req.Context(), req.Method, c.Path(), status(c, err), time.Since(start))

			return err
		}
	}
}

// status is the status code the client gets. Echo's error handler runs after this middleware,
// so for a returned error that wrote nothing yet the status comes from the error.
func status(c *echo.Context, err error) int {
	resp, unwrapErr := echo.UnwrapResponse(c.Response())
	if unwrapErr == nil && resp.Committed {
		return resp.Status
	}

	if err != nil {
		var coder echo.HTTPStatusCoder
		if errors.As(err, &coder) {
			return coder.StatusCode()
		}

		return http.StatusInternalServerError
	}

	if unwrapErr == nil && resp.Status != 0 {
		return resp.Status
	}

	return http.StatusOK
}
