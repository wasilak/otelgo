// Package ginmetrics records http.server.request.duration for Gin applications.
//
// It is a thin adapter over github.com/wasilak/otelgo/httpmetrics: the same metric, the
// same attributes, the route template taken from Gin. It lives in its own module so that
// the core otelgo module does not depend on Gin.
//
//	r := gin.New()
//	r.Use(ginmetrics.Middleware())
package ginmetrics

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wasilak/otelgo/httpmetrics"
)

// Middleware records the duration of every request. http.route is Gin's registered path
// (for example "/users/:id") and is left out when no route matched. Options are those of
// the httpmetrics package, for example httpmetrics.WithMeterProvider.
func Middleware(opts ...httpmetrics.Option) gin.HandlerFunc {
	recorder := httpmetrics.NewRecorder(opts...)

	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		// FullPath is empty for an unmatched request, which Record leaves out of the attributes.
		recorder.Record(c.Request.Context(), c.Request.Method, c.FullPath(), c.Writer.Status(), time.Since(start))
	}
}
