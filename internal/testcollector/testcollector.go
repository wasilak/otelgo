// Package testcollector provides fake OTLP collectors for tests. It must only be imported from _test.go files.
package testcollector

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/encoding/proto"
	"google.golang.org/grpc/mem"
)

// TB is the part of testing.TB the collectors need, so a TestMain can own a collector's lifetime too.
type TB interface {
	Helper()
	Cleanup(func())
}

// maxDistinct bounds how many distinct paths or methods a collector remembers.
const maxDistinct = 256

// seenSet records distinct strings, up to maxDistinct.
type seenSet struct {
	mu sync.Mutex
	m  map[string]struct{}
}

func (s *seenSet) add(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.m == nil {
		s.m = map[string]struct{}{}
	}
	if len(s.m) < maxDistinct {
		s.m[v] = struct{}{}
	}
}

func (s *seenSet) has(v string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.m[v]

	return ok
}

// HTTP is a local OTLP/HTTP endpoint that accepts every request and records the distinct paths it saw.
type HTTP struct {
	*httptest.Server

	paths seenSet

	mu     sync.Mutex
	bodies map[string][]byte
}

// NewHTTP starts an HTTP (or HTTPS when tls is true) collector that is closed by t.Cleanup.
func NewHTTP(t TB, tls bool) *HTTP {
	t.Helper()

	c := &HTTP{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.paths.add(r.URL.Path)
		if body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil {
			c.mu.Lock()
			if c.bodies == nil {
				c.bodies = map[string][]byte{}
			}
			c.bodies[r.URL.Path] = append(c.bodies[r.URL.Path], body...)
			c.mu.Unlock()
		}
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

// Seen reports whether a request for the given path reached the collector.
func (c *HTTP) Seen(path string) bool { return c.paths.has(path) }

// Body returns all request bodies received for the given path, concatenated. OTLP/HTTP protobuf keeps
// string attribute values as plain bytes, so tests can search it for a resource attribute value.
func (c *HTTP) Body(path string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]byte(nil), c.bodies[path]...)
}

// rawCodec lets the fake collector accept OTLP protobuf payloads without decoding them.
type rawCodec struct{}

func (rawCodec) Marshal(v any) (mem.BufferSlice, error) {
	return mem.BufferSlice{mem.SliceBuffer(*v.(*[]byte))}, nil
}

func (rawCodec) Unmarshal(data mem.BufferSlice, v any) error {
	*v.(*[]byte) = data.Materialize()
	return nil
}

func (rawCodec) Name() string { return proto.Name }

// GRPC is a local TLS OTLP/gRPC endpoint that accepts every call and records the distinct methods it saw.
type GRPC struct {
	*httptest.Server

	methods seenSet
}

// NewGRPC starts a gRPC collector that is stopped by t.Cleanup.
func NewGRPC(t TB) *GRPC {
	t.Helper()

	c := &GRPC{}
	srv := grpc.NewServer(
		grpc.ForceServerCodecV2(rawCodec{}),
		grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
			method, _ := grpc.MethodFromServerStream(stream)

			var req []byte
			if err := stream.RecvMsg(&req); err != nil {
				return err
			}

			c.methods.add(method)

			resp := []byte{}
			return stream.SendMsg(&resp)
		}),
	)

	c.Server = httptest.NewUnstartedServer(srv)
	c.EnableHTTP2 = true
	c.StartTLS()
	t.Cleanup(func() {
		srv.Stop()
		c.Close()
	})

	return c
}

// Seen reports whether the given full gRPC method was called.
func (c *GRPC) Seen(method string) bool { return c.methods.has(method) }
