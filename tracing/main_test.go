package tracing

import (
	"os"
	"testing"
)

// mainCleanup lets collectors outlive single tests: Init starts metric readers that cannot be shut down
// (Init does not return them), so the collectors they export to are closed only after the whole run.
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
