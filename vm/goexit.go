package vm

import (
	"errors"
	"reflect"
	"runtime"
	"strings"
	"sync"
)

// runtime.Goexit in interpreted code.
//
// Goexit unwinds the interpreted frames of its run, running their deferred
// calls, and then ends the goroutine:
//
//   - A goroutine started by an interpreted go statement ends there.
//   - Code called from native code (a func value, a method expression or a
//     synthesized method) ends its goroutine with the real runtime.Goexit: the
//     native caller never sees a return, its deferred calls run, and so do
//     those of the interpreted frames beneath it, from Run's deferred call.
//   - Beneath a run the embedder started (Eval, Run, CallFunc) the goroutine is
//     the embedder's, waiting for that call to return, so the native frames in
//     between are unwound with a panic (goexitSignal) and the run ends with
//     ErrGoexit. Such a frame's recover() sees the panic where in Go it would
//     see nil. If it keeps it and returns, the Goexit goes on as soon as
//     interpreted code is back in control.
//
// A native Goexit (testing.T.FailNow) passing through interpreted frames runs
// their deferred calls too, but cannot be stopped at the embedder's run: it
// ends the embedder's goroutine.

// ErrGoexit is returned by Run, Eval and CallFunc when the code they ran
// called runtime.Goexit: it did not return, and there are no results.
var ErrGoexit = errors.New("vm: runtime.Goexit called")

// goexitSignal is the panic that carries a Goexit through native frames to the
// interpreted frames beneath them.
type goexitSignal struct{}

func (goexitSignal) Error() string { return ErrGoexit.Error() }
func (goexitSignal) Unwrap() error { return ErrGoexit }

func isGoexitSignal(r any) bool {
	_, ok := r.(goexitSignal)
	return ok
}

// Goexit is runtime.Goexit for interpreted code and for native code it calls:
// it ends the calling goroutine as described above.
func Goexit() {
	m := ActiveMachine()
	switch {
	case beneathHostRun():
		if m != nil {
			m.gx.pending = true // in case native code recovers the panic
		}
		panic(goexitSignal{})
	case m == nil && onRuntimeGoroutine():
		// The goroutine serves the whole process; end the callback only.
	default:
		runtime.Goexit()
	}
}

// goexitFuncPCs are the code pointers of runtime.Goexit and its binding; the
// VM unwinds its own frames on a direct call rather than call them.
var goexitFuncPCs = [...]uintptr{reflect.ValueOf(runtime.Goexit).Pointer(), reflect.ValueOf(Goexit).Pointer()}

func isGoexitFunc(rv reflect.Value) bool {
	pc := rv.Pointer()
	return pc == goexitFuncPCs[0] || pc == goexitFuncPCs[1]
}

// goexitGs marks the coroutines of range-over-func loops that run beneath a
// host run. iter.Pull hands a panic of theirs to the loop.
var goexitGs sync.Map // uintptr (g pointer) -> struct{}

// beneathHostRun reports whether a run the embedder started is active on the
// calling goroutine (or on the one its range-over-func loop runs on).
func beneathHostRun() bool {
	if c := goroutineCell(); c != nil && c.hostRuns > 0 {
		return true
	}
	_, ok := goexitGs.Load(gid())
	return ok
}

// markCoroutine marks the calling goroutine as a loop's coroutine beneath a
// host run, until the returned function is called.
func markCoroutine() func() {
	g := gid()
	goexitGs.Store(g, struct{}{})
	return func() { goexitGs.Delete(g) }
}

// onRuntimeGoroutine reports whether the calling goroutine runs finalizers or
// cleanups: ending it would stop them for the whole process.
func onRuntimeGoroutine() bool {
	var pcs [64]uintptr
	for skip := 2; ; skip += len(pcs) {
		n := runtime.Callers(skip, pcs[:])
		frames := runtime.CallersFrames(pcs[:n])
		for more := n > 0; more; {
			var f runtime.Frame
			f, more = frames.Next()
			if f.Function == "runtime.runFinalizers" || f.Function == "runtime.runfinq" ||
				strings.HasPrefix(f.Function, "runtime.runCleanups") {
				return true
			}
		}
		if n < len(pcs) {
			return false
		}
	}
}

// raiseRun is raiseCallback for the error of m's last Run. A panic of a
// deferred call that a Goexit ran is raised with the Goexit still in progress:
// it goes on once the panic is recovered.
func (m *Machine) raiseRun(err error) {
	switch {
	case !m.goexitPanic:
	case beneathHostRun():
		if a := ActiveMachine(); a != nil {
			a.gx.pending = true
		}
	case ActiveMachine() != nil || !onRuntimeGoroutine():
		defer m.raiseCallback(err)
		runtime.Goexit()
	}
	m.raiseCallback(err)
}

// goexitState is a machine's Goexit in progress; each Run has its own.
type goexitState struct {
	active  bool  // unwinding due to runtime.Goexit (recover sees no panic)
	fp      int   // frame being unwound; frames above it run its deferred calls
	pending bool  // a goexitSignal is on its way through native code to this run
	err     error // panic of a deferred call run for a native Goexit
}

// startGoexit makes the frame at fp, and those beneath it, unwind for a
// Goexit. A panic in flight is abandoned, as in Go.
func (m *Machine) startGoexit(fp int) {
	m.gx = goexitState{active: true, fp: fp}
	m.clearPanic()
}

func (m *Machine) clearPanic() {
	m.panicking = false
	m.panicVal = Value{}
	m.panicInfo = nil
	m.panicReraised = false
}

// at reports whether the Goexit is unwinding the frame at fp. A frame above
// g.fp belongs to a deferred call the Goexit runs: a panic recovered there
// lets it return normally.
func (g *goexitState) at(fp int) bool { return g.active && fp <= g.fp }

// dispatch runs the dispatch loop to its end. When a native Goexit leaves it,
// the deferred calls of the interpreted frames run first, and a panic they end
// with is kept in gx.err for Run to raise.
func (m *Machine) dispatch(traceFlags uint8, panicAddr, deferRetAddr int, deferRetBits uint64) error {
	returned := false
	defer func() {
		panicked := m.loopPanicked
		m.loopPanicked = false
		if returned || panicked || m.Interrupted() { // an interrupted run runs no deferred calls
			return
		}
		if err := m.unwindGoexit(traceFlags, panicAddr, deferRetAddr, deferRetBits); err != nil {
			m.gx.err = err
		}
	}()
	// Re-enter the dispatch loop each time it converts a catchable runtime
	// panic from an interpreted opcode into an mvm panic (done=false: m.ip
	// was staged at the unwind sentinel, so defers and recover() run).
	for {
		done, err := m.runLoop(traceFlags, panicAddr, deferRetAddr, deferRetBits)
		if done {
			returned = true
			return err
		}
	}
}

// unwindGoexit runs the deferred calls of m's frames while a native Goexit
// passes through its Run. It returns the panic that ended them, if any.
func (m *Machine) unwindGoexit(traceFlags uint8, panicAddr, deferRetAddr int, deferRetBits uint64) (err error) {
	defer m.recoverPanic(&err)
	m.gx = goexitState{active: true, fp: m.fp}
	if m.panicking { // raised as the native frames unwound, see invokeNative
		m.ip = m.stageUnwindAt(m.ip, m.fp, m.mem)
	} else {
		m.ip = panicAddr
	}
	err = m.dispatch(traceFlags, panicAddr, deferRetAddr, deferRetBits)
	if err == ErrGoexit || errors.Is(err, ErrInterrupted) { //nolint:errorlint // ErrGoexit is returned as is
		err = nil
	}
	return err
}
