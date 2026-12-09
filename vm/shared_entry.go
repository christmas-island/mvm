//go:build !wasm

package vm

import (
	"reflect"
	"unsafe"

	"github.com/mvm-sh/mvm/internal/derive"
	"github.com/mvm-sh/mvm/internal/runtype"
	"github.com/mvm-sh/mvm/internal/stubs"
	"github.com/mvm-sh/mvm/mtype"
)

// The shape-independent fallback dispatch (ADR-022, "Shared-entry fallback").
//
// After the typed shapes and the word-shape classifier both miss, a method attaches through a
// per-slot asm trampoline that loads the slot's reflect.MakeFunc closure into
// the arch closure-context register and jumps into reflect.makeFuncStub, which
// marshals register and stack args alike from the closure's dynamic bitmap.
// This serves every func signature -- including the two families the word
// pools structurally cannot: arrays of length > 1 (stack-passed on the
// register ABI) and signatures over the arch's argument-register budget.
//
// The fallback only ADDs attachments: signatures that previously dropped now
// dispatch; every typed- and word-shaped signature keeps its existing path
// and behavior.
//
// A fallback method has no typed shape, so it has none of the typed shapes'
// hand-tuned error policy: swallowErr is false -- a failing dispatch panics
// through raiseCallback, matching plain Go method semantics. Variadic
// methods are not yet attached by the fallback (the word pools do not carry
// them either; they keep today's drop behavior).

// sharedEntryFallback reports whether the fallback dispatch is available on
// this arch (stubs.SharedEntrySupported gates on the per-arch asm trampolines;
// amd64 and arm64, with arm64 verified by CI's cross-compile job).
const sharedEntryFallback = stubs.SharedEntrySupported

// registerSharedEntryHooks wires the fallback into the seams the stubs and
// derive packages cannot reach themselves. Called from init.
func registerSharedEntryHooks() {
	if !sharedEntryFallback {
		return
	}
	acquireSharedEntryHook = acquireSharedEntryClosure
	prev := derive.ShapeAvailable
	derive.ShapeAvailable = func(sig reflect.Type) bool {
		if prev(sig) {
			return true
		}
		// Erase synth-iface params first: the method table publishes the
		// erased signature, and the closure is built from the erased sig too.
		return sharedSigAttachable(derive.EraseSynthIfaceParams(sig))
	}
}

func init() { registerSharedEntryHooks() }

// sharedSigAttachable reports whether sig can attach through the shared-entry
// fallback: any func signature works on a supported arch -- the closure's
// dynamic bitmap carries register and stack args alike, with no word budget
// and no unclassifiable leaves. ABI0-straddling cases do not exist here (the
// ABI0/wasm build has no fallback; on native the closure is reflect.MakeFunc,
// which handles every type).
func sharedSigAttachable(sig reflect.Type) bool {
	return sig != nil && sig.Kind() == reflect.Func
}

// acquireSharedEntryHook is the vm-side dispatch hook the fallback resolves
// through (set under sharedEntryFallback in registerSharedEntryHooks): it
// builds the method's reflect.MakeFunc closure and claims its shared-entry
// slot, returning the trampoline PC and the slot's release closure.
var acquireSharedEntryHook func(m *Machine, t *mtype.Type, spec synthMethodSpec) (pc uintptr, release func(), err error)

// errNotFuncSig is the internal error for a non-func sig reaching the
// fallback (a derive invariant violation; not reachable through attach).
type notFuncSigError struct{ sig reflect.Type }

func (e *notFuncSigError) Error() string {
	return "stubs: shared-entry fallback needs a func signature, got " + e.sig.String()
}

func errNotFuncSig(sig reflect.Type) error { return &notFuncSigError{sig} }

// acquireSharedEntryClosure builds the fallback dispatch for one method: a
// reflect.MakeFunc closure over the method's precise (erased) signature whose
// core re-enters the interpreter via callMethod -- the same call path the
// word path uses -- and claims a shared-entry slot for it.
func acquireSharedEntryClosure(m *Machine, t *mtype.Type, spec synthMethodSpec) (uintptr, func(), error) {
	sig := spec.method.Rtype
	if sig == nil || sig.Kind() != reflect.Func {
		return 0, nil, errNotFuncSig(sig)
	}
	numIn := sig.NumIn()
	args := make([]reflect.Type, 0, numIn+1)
	// Itab dispatch passes the receiver as the interface data word: a *T for
	// both pointer and boxed value receivers (makeRecvValue copies value
	// receivers), so the closure takes the receiver as *T in every form it
	// serves. recvWord (direct-iface value receivers) is skipped: direct-iface
	// kinds are single-word values, so word shapes already cover every method
	// whose receiver classifies, and a fallback method always has a boxable
	// receiver.
	if spec.form != recvWord {
		args = append(args, reflect.PointerTo(t.Rtype))
	}
	for i := range numIn {
		args = append(args, sig.In(i))
	}
	outs := make([]reflect.Type, sig.NumOut())
	for i := range outs {
		outs[i] = sig.Out(i)
	}
	ifnSig := reflect.FuncOf(args, outs, sig.IsVariadic())
	core := m.makeSharedEntryCore(t, spec)
	fn := reflect.MakeFunc(ifnSig, core)

	m.sharedEntryMu.Lock()
	m.sharedEntryClosures = append(m.sharedEntryClosures, fn) // keepalive cell, GC-visible
	m.sharedEntryMu.Unlock()

	return stubs.AcquireSharedEntry(t.Rtype, stubs.Method{
		Name:    spec.name,
		PkgPath: spec.pkgName,
		Sig:     sig,
	}, fn)
}

// makeSharedEntryCore builds the MakeFunc callback for one fallback-attached
// method. It mirrors makeWordCoreRegabi's policy: reconstruct the receiver,
// re-enter the interpreter (callMethod), and on a failed dispatch panic
// through raiseCallback (swallowErr is always false on the fallback).
//
// The closure signature is the itab form of the method: receiver pointer
// first (unless recvWord), then the method's own params, all as values (not
// variadic-spread): reflect calls it with one Value per ABI parameter, which
// matches MakeFunc's calling convention for a non-variadic signature.
func (m *Machine) makeSharedEntryCore(t *mtype.Type, spec synthMethodSpec) func([]reflect.Value) []reflect.Value {
	methodSig := spec.method.Rtype
	name := spec.name
	form := spec.form
	return func(in []reflect.Value) []reflect.Value {
		rv := makeRecvValue(t.Rtype, unsafe.Pointer(in[0].Pointer()), form)
		argv := make([]reflect.Value, len(in)-1)
		copy(argv, in[1:])
		for i, av := range argv {
			argv[i] = runtype.Exportable(av)
		}
		out, err := callMethod(m, t, name, rv, spec.method, methodSig, argv)
		if err != nil {
			m.raiseCallback(err) // swallowErr is always false on the fallback
			out = nil
		}
		if len(out) == 0 {
			return zeroResults(methodSig)
		}
		return out
	}
}
