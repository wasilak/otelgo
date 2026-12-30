package tracing

import (
	"os"
	"testing"
)

// mainCleanup lets collectors outlive single tests: Init starts metric readers that only Shutdown or
// ShutdownMetrics stop, so a test that skips them leaves a reader behind. The collectors those readers
// export to are therefore closed only after the whole run.
type mainCleanup struct{ fns []func() }

func (*mainCleanup) Helper()            {}
func (m *mainCleanup) Cleanup(f func()) { m.fns = append(m.fns, f) }

var runCleanup mainCleanup

func TestMain(m *testing.M) {
	code := m.Run()
	for _, f := range runCleanup.fns {
		f()
	}
	os.Exit(code)
}
