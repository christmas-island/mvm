//go:build !wasm

package memprobe

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/mvm-sh/mvm/interp"
	"github.com/mvm-sh/mvm/lang/golang"
	"github.com/mvm-sh/mvm/stdlib"
)

// A method-bearing type makes the interpreter acquire stub-pool slots whose handler
// captures its *Machine, pinning a dropped interpreter (~1MB each on native).
// Interp.Close nils them so per-interp heap stays bounded. (Native only.)
func TestInterpCloseReleasesSynthMethods(t *testing.T) {
	prog := func(n int) string {
		return fmt.Sprintf("package main\ntype T%d struct{ a, b int }\n"+
			"func (t T%d) Sum() int { return t.a + t.b }\n"+
			"func (t T%d) Mul() int { return t.a * t.b }\n"+
			"func main() { t := T%d{2, 3}; _ = t.Sum() + t.Mul() }\n", n, n, n, n)
	}
	run := func(base, n int) {
		for k := base; k < base+n; k++ {
			i := interp.NewInterpreter(golang.GoSpec)
			i.ImportPackageValues(stdlib.Values)
			if _, err := i.Eval("p.go", prog(k)); err != nil {
				t.Fatalf("eval %d: %v", k, err)
			}
			i.Close()
		}
	}
	heap := func() float64 {
		var ms runtime.MemStats
		for i := 0; i < 4; i++ {
			runtime.GC()
		}
		runtime.ReadMemStats(&ms)
		return float64(ms.HeapInuse) / 1e6
	}
	run(0, 5) // warm one-time pool/global init out of the measurement
	const N = 40
	base := heap()
	run(1000, N)
	perInterp := (heap() - base) / N
	t.Logf("Close: %.3f MB/interp retained (leak without Close is ~1MB/interp)", perInterp)
	// Generous bound: the leak is ~1MB/interp, the fix retains ~0.03MB/interp.
	if perInterp > 0.3 {
		t.Errorf("Close did not bound per-interp heap: %.3f MB/interp (want < 0.3)", perInterp)
	}
}
