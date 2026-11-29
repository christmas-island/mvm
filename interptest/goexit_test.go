package interptest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mvm-sh/mvm/interp"
	"github.com/mvm-sh/mvm/lang/golang"
	"github.com/mvm-sh/mvm/stdlib"
)

// goexitHost is a native package whose functions call interpreted ones.
type goexitHost struct {
	log  []string
	kept func(int) bool
	str  fmt.Stringer
}

func (h *goexitHost) add(format string, args ...any) {
	h.log = append(h.log, fmt.Sprintf(format, args...))
}

func (h *goexitHost) values() map[string]map[string]reflect.Value {
	return map[string]map[string]reflect.Value{"example.com/host": {
		"Log":          reflect.ValueOf(func(s string) { h.add("%s", s) }),
		"Keep":         reflect.ValueOf(func(f func(int) bool) { h.kept = f }),
		"KeepStringer": reflect.ValueOf(func(s fmt.Stringer) { h.str = s }),
		// Call is a native caller: the result it gets must never be stale.
		"Call": reflect.ValueOf(func(f func(int) bool) {
			defer func() { h.add("native deferred") }()
			h.add("native got %v", f(7))
		}),
		// Swallow recovers whatever ends f and returns normally.
		"Swallow": reflect.ValueOf(func(f func()) {
			defer func() { _ = recover() }()
			f()
		}),
		// Rewrap recovers whatever ends f and panics with another value.
		"Rewrap": reflect.ValueOf(func(f func()) {
			defer func() {
				if r := recover(); r != nil {
					panic(fmt.Sprintf("wrapped: %v", r))
				}
			}()
			f()
		}),
		"NativeGoexit": reflect.ValueOf(func() { runtime.Goexit() }),
	}}
}

func newGoexitInterp(t *testing.T) (*interp.Interp, *goexitHost, *bytes.Buffer) {
	t.Helper()
	h := &goexitHost{}
	var out bytes.Buffer
	i := interp.NewInterpreter(golang.GoSpec)
	t.Cleanup(i.Close)
	i.ImportPackageValues(stdlib.Values)
	i.ImportPackageValues(h.values())
	i.SetIO(os.Stdin, &out, &out)
	return i, h, &out
}

const goexitPrelude = `package main

import (
	"example.com/host"
	"runtime"
)

func pred(n int) (ok bool) {
	x := 41 // the value a stale result slot would hold
	x++
	defer host.Log("interpreted deferred")
	runtime.Goexit()
	return x == n
}
`

// onGoroutine runs f on a goroutine of its own and reports whether it returned.
func onGoroutine(t *testing.T, f func()) (returned bool, recovered any) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { recovered = recover() }()
		f()
		returned = true
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("goroutine did not end")
	}
	return returned, recovered
}

func wantLog(t *testing.T, h *goexitHost, want string) {
	t.Helper()
	if got := strings.Join(h.log, ", "); got != want {
		t.Errorf("log %q, want %q", got, want)
	}
}

// A native caller of a bridged func value or method never sees a return: its
// goroutine ends.
func TestGoexitNativeCaller(t *testing.T) {
	i, h, _ := newGoexitInterp(t)
	if _, err := i.Eval("a.go", goexitPrelude+`
type S struct{ n int }

func (s S) String() string { defer host.Log("method deferred"); runtime.Goexit(); return "stale" }

type E struct{ S }

func main() {
	host.Keep(pred)
	host.KeepStringer(E{S{1}})
}
`); err != nil {
		t.Fatal(err)
	}
	for range 3 { // the pooled runner is reused
		h.log = nil
		returned, r := onGoroutine(t, func() { h.add("got %v", h.kept(1)) })
		if returned || r != nil {
			t.Errorf("func value: returned %v, recovered %v", returned, r)
		}
		wantLog(t, h, "interpreted deferred")

		h.log = nil
		returned, r = onGoroutine(t, func() { h.add("got %v", h.str.String()) })
		if returned || r != nil {
			t.Errorf("method: returned %v, recovered %v", returned, r)
		}
		wantLog(t, h, "method deferred")
	}
	if n := i.Running(); n != 0 {
		t.Errorf("%d goroutines still counted as running", n)
	}
}

// A run the embedder started returns ErrGoexit and no result, whether Goexit
// was called directly or beneath native code.
func TestGoexitEndsEval(t *testing.T) {
	for _, c := range []struct{ name, body, log string }{
		{"direct", `pred(1)`, "interpreted deferred, main deferred"},
		{"native caller", `host.Call(pred)`, "interpreted deferred, native deferred, main deferred"},
		{"native recover", `host.Swallow(func() { host.Call(pred) })`, "interpreted deferred, native deferred, main deferred"},
		{"native panic", `host.Rewrap(func() { host.Call(pred) })`, "interpreted deferred, native deferred, main deferred"},
		{"nested", `host.Call(func(int) bool { defer host.Log("outer"); host.Call(pred); return true })`,
			"interpreted deferred, native deferred, outer, native deferred, main deferred"},
		{"deferred", `defer host.Swallow(runtime.Goexit)`, "end, main deferred"},
		{"iterator", `for range func(yield func(int) bool) { defer host.Log("iter"); host.Call(pred) } {}`,
			"interpreted deferred, native deferred, iter, main deferred"},
		{"body", `for range func(yield func(int) bool) { defer host.Log("iter"); yield(1) } { host.Call(pred) }`,
			"interpreted deferred, native deferred, iter, main deferred"},
		{"panic", `defer func() { host.Log(recover().(string)) }()
	host.Call(func(int) bool { defer func() { panic("p") }(); runtime.Goexit(); return true })`,
			"native deferred, p, main deferred"},
		{"pending cleared", `defer func() {
		defer func() { recover(); host.Swallow(func() {}); host.Log("after") }()
		panic("q")
	}()
	host.Call(pred)`, "interpreted deferred, native deferred, after, main deferred"},
	} {
		t.Run(c.name, func(t *testing.T) {
			i, h, _ := newGoexitInterp(t)
			var v reflect.Value
			var err error
			returned, r := onGoroutine(t, func() {
				v, err = i.Eval("a.go", goexitPrelude+"\nfunc main() {\n\tdefer host.Log(\"main deferred\")\n\t"+c.body+"\n\thost.Log(\"end\")\n}\n")
			})
			if !returned || r != nil {
				t.Fatalf("Eval returned %v, recovered %v", returned, r)
			}
			if !errors.Is(err, interp.ErrGoexit) || v.IsValid() {
				t.Errorf("Eval = %v, %v; want no value and ErrGoexit", v, err)
			}
			wantLog(t, h, c.log)
			if n := i.Running(); n != 0 {
				t.Errorf("%d goroutines still counted as running", n)
			}
		})
	}
}

// CallFunc reports ErrGoexit too, with no results.
func TestGoexitCallFunc(t *testing.T) {
	i, h, _ := newGoexitInterp(t)
	if _, err := i.Eval("a.go", goexitPrelude+"\nfunc yes() bool { return true }\n\nfunc main() {}\n"); err != nil {
		t.Fatal(err)
	}
	v, err := i.Eval("b", "func() bool { return pred(1) }")
	if err != nil {
		t.Fatal(err)
	}
	out, err := i.CallFunc(i.Top(), reflect.TypeFor[func() bool](), nil)
	if !errors.Is(err, interp.ErrGoexit) || out != nil {
		t.Errorf("CallFunc of %v = %v, %v; want ErrGoexit", v, out, err)
	}
	wantLog(t, h, "interpreted deferred")
	// The interpreter goes on working.
	if _, err := i.Eval("c", "func() bool { return yes() }"); err != nil {
		t.Fatal(err)
	}
	if out, err := i.CallFunc(i.Top(), reflect.TypeFor[func() bool](), nil); err != nil || !out[0].Bool() {
		t.Errorf("CallFunc after a Goexit = %v, %v", out, err)
	}
}

// A native Goexit (as testing.T.FailNow calls) runs the deferred calls of the
// interpreted frames it passes through.
func TestGoexitNative(t *testing.T) {
	i, h, _ := newGoexitInterp(t)
	returned, _ := onGoroutine(t, func() {
		_, _ = i.Eval("a.go", goexitPrelude+`
func main() {
	defer host.Log("main deferred")
	host.Call(func(int) bool { defer host.Log("callback deferred"); host.NativeGoexit(); return true })
}
`)
	})
	if returned {
		t.Error("Eval returned after a native Goexit")
	}
	wantLog(t, h, "callback deferred, native deferred, main deferred")
	if n := i.Running(); n != 0 {
		t.Errorf("%d goroutines still counted as running", n)
	}
}

// A deferred call that panics while a callback's Goexit unwinds an interpreted
// goroutine is that goroutine's unrecovered panic.
func TestGoexitPanicUnrecovered(t *testing.T) {
	i, h, out := newGoexitInterp(t)
	_, err := i.Eval("a.go", goexitPrelude+`
func main() {
	done := make(chan bool)
	go func() {
		defer panic("late")
		host.Call(pred)
	}()
	<-done
}
`)
	var ee *interp.ExitError
	if !errors.As(err, &ee) || ee.Code != 2 || !strings.Contains(out.String(), "late") {
		t.Errorf("err %v, output %q; want exit 2 and the panic", err, out)
	}
	wantLog(t, h, "interpreted deferred, native deferred")
}

// A panic in a deferred call of a callback's Goexit reaches a host caller.
func TestGoexitPanicHostCaller(t *testing.T) {
	i, h, _ := newGoexitInterp(t)
	if _, err := i.Eval("a.go", goexitPrelude+`
func main() { host.Keep(func(int) bool { defer panic("late"); runtime.Goexit(); return true }) }
`); err != nil {
		t.Fatal(err)
	}
	returned, r := onGoroutine(t, func() { h.kept(1) })
	if returned || !strings.Contains(fmt.Sprint(r), "late") {
		t.Errorf("returned %v, recovered %v; want the panic", returned, r)
	}
}

// The goroutine that runs finalizers serves the whole process: a Goexit ends
// the callback, not the goroutine.
func TestGoexitInFinalizer(t *testing.T) {
	i, h, _ := newGoexitInterp(t)
	if _, err := i.Eval("a.go", goexitPrelude+"\nfunc main() { host.Keep(pred) }\n"); err != nil {
		t.Fatal(err)
	}
	ran := make(chan bool, 2)
	for range 2 {
		runtime.SetFinalizer(&[64]int{1}, func(*[64]int) { ran <- h.kept(1) })
		for k := 0; ; k++ {
			runtime.GC()
			select {
			case got := <-ran:
				if got {
					t.Error("callback returned true, want the zero result")
				}
			case <-time.After(10 * time.Millisecond):
				if k < 500 {
					continue
				}
				t.Fatal("finalizer did not run")
			}
			break
		}
	}
}

// An interrupt wins over a Goexit in progress: no more deferred calls run.
func TestGoexitInterrupted(t *testing.T) {
	i, h, _ := newGoexitInterp(t)
	started := make(chan bool)
	i.ImportPackageValues(map[string]map[string]reflect.Value{"example.com/sync": {
		"Started": reflect.ValueOf(func() { close(started) }),
	}})
	go func() { <-started; i.Interrupt() }()
	_, err := i.Eval("a.go", `package main

import (
	"example.com/host"
	"example.com/sync"
	"runtime"
)

func main() {
	defer host.Log("unreachable")
	host.Call(func(int) bool {
		defer func() {
			sync.Started()
			for {
			}
		}()
		runtime.Goexit()
		return true
	})
}
`)
	if !errors.Is(err, interp.ErrInterrupted) {
		t.Errorf("err = %v, want ErrInterrupted", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := i.WaitStopped(ctx); err != nil {
		t.Error(err)
	}
	wantLog(t, h, "native deferred")
}
