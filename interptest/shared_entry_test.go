package interptest

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/mvm-sh/mvm/interp"
	"github.com/mvm-sh/mvm/lang/golang"
	"github.com/mvm-sh/mvm/stdlib"
	_ "github.com/mvm-sh/mvm/stdlib/all"
)

// Tests for the shared shape-independent fallback dispatch (ADR-022,
// "Shared-entry fallback"): methods whose signatures have neither a typed
// shape nor a word-shape pool -- arrays of length > 1 (stack-passed on the
// register ABI) and signatures over the arch's argument-register budget --
// attach through a per-slot makeFuncStub-frame trampoline instead of dropping.
//
// The two Wide shapes below were RED before the fallback: the method dropped
// and the itab call panicked (reflect: Call using mvm.T as type ...Wide).
// The pooled controls dispatch through the word pools; they pin the fallback
// as an ADD-ONLY mechanism (existing paths untouched).

const sharedEntrySrc = `package main

import (
	"host"
	"strconv"
)

type T struct{ n int }

func (t T) WideSum(x [12]int) int {
	s := t.n
	for _, v := range x {
		s += v
	}
	return s
}

func (t T) WideP(x [8]string) [8]string {
	out := [8]string{}
	for i, s := range x {
		out[i] = s + "|" + strconv.Itoa(t.n)
	}
	return out
}

func (t T) PooledSum(w, x, y int) int { return t.n + w + x + y }

func main() {
	println(host.UseWide(T{n: 1000}))
	p := host.UseWideP(T{n: 7})
	for _, s := range p {
		print(s, " ")
	}
	println()
	println(host.UsePooled(T{n: 5}))
}
`

// runSharedEntrySrc evals sharedEntrySrc with the host funcs that take the
// interface values (Wide/WideP/pooled). It runs the full pipeline on every
// arch; only the fallback-attached methods depend on the per-arch asm.
func runSharedEntrySrc(t *testing.T) (string, error, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	i := interp.NewInterpreter(golang.GoSpec)
	releaseAtEnd(t, i)
	i.ImportPackageValues(stdlib.Values)
	i.ImportPackageValues(map[string]map[string]reflect.Value{"host": {
		"UseWide": reflect.ValueOf(func(w Wide) int {
			return w.WideSum([12]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
		}),
		"UseWideP": reflect.ValueOf(func(w WideP) [8]string {
			return w.WideP([8]string{"v0", "v1", "v2", "v3", "v4", "v5", "v6", "v7"})
		}),
		"UsePooled": reflect.ValueOf(func(w Pooled) int {
			return w.PooledSum(10, 20, 30)
		}),
	}})
	i.SetIO(nil, &stdout, &stderr)
	_, err := i.Eval("shared_entry_test.go", sharedEntrySrc)
	return stdout.String(), err, stderr.String()
}

type Wide interface{ WideSum(x [12]int) int }

type WideP interface{ WideP(x [8]string) [8]string }

type Pooled interface{ PooledSum(w, x, y int) int }

func TestSharedEntryFallbackDispatch(t *testing.T) {
	if runtime.GOARCH == "wasm" {
		t.Skip("the fallback needs the per-arch makeFuncStub trampolines; wasm keeps its own path")
	}
	stdout, err, stderr := runSharedEntrySrc(t)
	if err != nil {
		t.Fatalf("Eval: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	want := "1078\n" +
		"v0|7 v1|7 v2|7 v3|7 v4|7 v5|7 v6|7 v7|7 \n" +
		"65\n"
	if stdout != want {
		t.Errorf("stdout: got %q, want %q", stdout, want)
	}
}

func TestSharedEntryFallbackPooledControls(t *testing.T) {
	// The pooled control dispatches through the word pool, not the fallback;
	// pin it on every arch including wasm: the fallback must not disturb the
	// existing paths.
	stdout, err, stderr := runSharedEntrySrc(t)
	if err != nil {
		t.Fatalf("Eval: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if got, want := strings.Fields(stdout), []string{"1078", "v0|7", "65"}; !strings.Contains(stdout, want[2]) || got[0] != want[0] {
		t.Errorf("stdout: got %q, want leading %v with pooled sum %q", stdout, want[:2], want[2])
	}
}

type WideRet interface{ WideRet() [8]string }

func TestSharedEntryDirectIfaceValueReceiver(t *testing.T) {
	if runtime.GOARCH == "wasm" {
		t.Skip("the fallback needs the per-arch makeFuncStub trampolines; wasm keeps its own path")
	}
	const src = `package main

import (
	"host"
	"strconv"
)

// Box is a direct-iface struct (single pointer field -> recvWord on value receiver).
type Box struct{ p *int }

func (b Box) WideSum(x [12]int) int {
	s := *b.p
	for _, v := range x {
		s += v
	}
	return s
}

func (b Box) WideRet() [8]string {
	var out [8]string
	for i := range out {
		out[i] = strconv.Itoa(*b.p + i)
	}
	return out
}

// M is a direct-iface map (recvWord on value receiver).
type M map[string]int

func (m M) WideSum(x [12]int) int {
	s := m["base"]
	for _, v := range x {
		s += v
	}
	return s
}

// Arr1 is a direct-iface 1-element array (recvWord on value receiver).
type Arr1 [1]*int

func (a Arr1) WideSum(x [12]int) int {
	s := *a[0]
	for _, v := range x {
		s += v
	}
	return s
}

// Fn is a direct-iface func (recvWord on value receiver).
type Fn func() int

func (f Fn) WideSum(x [12]int) int {
	s := f()
	for _, v := range x {
		s += v
	}
	return s
}

func main() {
	n := 100
	println(host.UseWide(Box{p: &n}))
	r := host.UseWideRet(Box{p: &n})
	println(r[0], r[7])
	println(host.UseWide(M{"base": 200}))
	println(host.UseWide(Arr1{&n}))
	println(host.UseWide(Fn(func() int { return 300 })))
}
`
	var stdout, stderr strings.Builder
	i := interp.NewInterpreter(golang.GoSpec)
	releaseAtEnd(t, i)
	i.ImportPackageValues(stdlib.Values)
	i.ImportPackageValues(map[string]map[string]reflect.Value{"host": {
		"UseWide": reflect.ValueOf(func(w Wide) int {
			return w.WideSum([12]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
		}),
		"UseWideRet": reflect.ValueOf(func(w WideRet) [8]string {
			return w.WideRet()
		}),
	}})
	i.SetIO(nil, &stdout, &stderr)
	if _, err := i.Eval("shared_entry_recvword_test.go", src); err != nil {
		t.Fatalf("Eval: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	want := "178\n100 107\n278\n178\n378\n"
	if stdout.String() != want {
		t.Errorf("stdout: got %q, want %q", stdout.String(), want)
	}
}
