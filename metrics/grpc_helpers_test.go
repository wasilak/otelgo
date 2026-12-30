package metrics

import (
	"net/http/httptest"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/encoding/proto"
	"google.golang.org/grpc/mem"
)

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

// fakeGRPCCollector is a local TLS OTLP/gRPC endpoint that accepts every call and records the methods it saw.
type fakeGRPCCollector struct {
	*httptest.Server

	mu      sync.Mutex
	methods []string
}

func newFakeGRPCCollector(t testing.TB) *fakeGRPCCollector {
	t.Helper()

	c := &fakeGRPCCollector{}
	srv := grpc.NewServer(
		grpc.ForceServerCodecV2(rawCodec{}),
		grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
			method, _ := grpc.MethodFromServerStream(stream)

			var req []byte
			if err := stream.RecvMsg(&req); err != nil {
				return err
			}

			c.mu.Lock()
			c.methods = append(c.methods, method)
			c.mu.Unlock()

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

// seen reports whether the given full gRPC method was called.
func (c *fakeGRPCCollector) seen(method string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, m := range c.methods {
		if m == method {
			return true
		}
	}

	return false
}
