package tracing

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// fakeCollector is a local OTLP/HTTP endpoint that accepts every request and records the paths it saw.
type fakeCollector struct {
	*httptest.Server

	mu    sync.Mutex
	paths []string
}

func newFakeCollector(t testing.TB, tls bool) *fakeCollector {
	t.Helper()

	c := &fakeCollector{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.paths = append(c.paths, r.URL.Path)
		c.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})

	if tls {
		c.Server = httptest.NewTLSServer(h)
	} else {
		c.Server = httptest.NewServer(h)
	}
	t.Cleanup(c.Close)

	return c
}

// seen reports whether a request for the given path reached the collector.
func (c *fakeCollector) seen(path string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, p := range c.paths {
		if p == path {
			return true
		}
	}

	return false
}
