package interptest

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/mvm-sh/mvm/interp"
	"github.com/mvm-sh/mvm/lang/golang"
	"github.com/mvm-sh/mvm/stdlib"
	_ "github.com/mvm-sh/mvm/stdlib/all"
)

// releaseAtEnd gives i's stub slots back when t ends, so the suite's many
// interpreters do not use up the process's stub pools. A goroutine of i that
// does not stop (parked in native code) rules out CloseAndRelease: Close then
// only parks the slots. A test must not leave i's values where a later test
// calls their methods.
func releaseAtEnd(t testing.TB, i *interp.Interp) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := i.Stop(ctx); err != nil {
			t.Logf("interpreter closed without releasing its slots: %v", err)
			i.Close()
			return
		}
		i.CloseAndRelease()
	})
}

// evalOut evaluates src and returns its stdout, failing on any eval error.
// Used by tests that assert on printed output rather than the result value.
func evalOut(t *testing.T, name, src string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	i := interp.NewInterpreter(golang.GoSpec)
	releaseAtEnd(t, i)
	i.ImportPackageValues(stdlib.Values)
	i.ImportPackageConsts(stdlib.ConstValues)
	i.SetIO(os.Stdin, &stdout, &stderr)
	if _, err := i.Eval(name, src); err != nil {
		t.Fatalf("Eval: %v\nstderr: %s", err, stderr.String())
	}
	return stdout.String()
}
