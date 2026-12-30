package common_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The TLS config types in the public API must be usable from another module.
// A type from an `internal` package compiles inside this module, so only a
// separate module with a replace directive proves it.
func TestPublicTLSAPIUsableFromExternalModule(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go binary not found")
	}

	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	gomod := "module example.com/ext\n\ngo 1.27.5\n\nrequire github.com/wasilak/otelgo v0.0.0\n\nreplace github.com/wasilak/otelgo => " + root + "\n"
	src := `package main

import (
	"github.com/wasilak/otelgo/common"
	"github.com/wasilak/otelgo/logs"
	"github.com/wasilak/otelgo/metrics"
	"github.com/wasilak/otelgo/tracing"
)

func main() {
	tls := &common.TLSConfig{Insecure: true, CACertPath: "ca.pem"}
	_ = tracing.Config{TLS: tls}
	_ = logs.OtelGoLogsConfig{TLS: tls}
	_ = metrics.OtelGoMetricsConfig{TLS: tls}
	_ = tracing.NewBuilder().WithTLS(tls)
	_ = logs.NewBuilder().WithTLS(tls)
	_ = metrics.NewBuilder().WithTLS(tls)
}
`
	for name, content := range map[string]string{"go.mod": gomod, "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.Command(goBin, "build", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("external module does not compile: %v\n%s", err, out)
	}
}
