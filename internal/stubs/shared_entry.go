//go:build !wasm

package stubs

import (
	"reflect"
	"sync"
	"sync/atomic"
)

// The shared-entry fallback dispatch (ADR-022, "Shared-entry fallback").
//
// A method whose signature has neither a typed shape (S1..S38) nor a word-shape
// pool (arrays of length > 1, signatures over the arch's argument-register
// budget) cannot name a per-signature stub: no pool exists. Its method table
// entry instead points at its own tiny asm trampoline, one per slot, that
// loads the slot's *reflect.makeFuncImpl closure cell into the arch's
// closure-context register and jumps into reflect's real makeFuncStub. The
// stub is signature-generic: reflect builds a fresh closure per method from
// the precise method signature via reflect.MakeFunc, and callReflect marshals
// register and stack args alike from the closure's dynamic bitmap. This is
// what lets a [12]int parameter (stack-passed, pointer words and all) or an
// [8]string in/out result dispatch at all.
//
// The trampolines must stay PURE ASM with no Go declaration: a body-less Go
// func gets a compiler ABIInternal wrapper that shifts the stack-argument
// window and corrupts stack-passed args.
//
// Itab dispatch passes no method identity, so there is exactly one trampoline
// per slot (not one shared entry for all methods): trampoline k loads
// sharedCells[k] (an addressable byte offset into the static cells array),
// which holds the method's closure. Releasing slot k nils its cell; a stale
// call that the sweep missed reads a nil closure -- reflect.makeFuncStub
// throws on a nil context rather than jumping through a freed pointer.

// sharedEntryCap is the number of shared-entry slots (each slot is one
// trampoline, two instructions plus the table entry).
const sharedEntryCap = 1024

// sharedCells holds one reflect.Value (a func value wrapping the method's
// makeFuncImpl) per shared-entry slot. reflect.Value is a three-word struct
// whose ptr word the GC scans, so an installed closure is reachable and the
// makeFuncImpl it points at stays live. The trampolines read the cells' ptr
// word at byte offset 24*k+8 (a compile-time assertion pins the layout in
// shared_entry_cellsize.go).
var sharedCells [sharedEntryCap]reflect.Value

// sharedUsed counts consumed slots; sharedFree pools released ones for reuse
// by the same method class (see slotClass), like the other stub pools.
// sharedGuard serializes the cells writes against releases (a release must
// not nil a cell another acquire just wrote after a same-class reuse).
var (
	sharedUsed  atomic.Uint32
	sharedFree  freeSlots
	sharedGuard sync.Mutex
)

// acquireSharedEntry implements stubs.AcquireSharedEntryFunc on supported
// arches.
func acquireSharedEntry(fn reflect.Value, c *slotClass) (pc uintptr, release func(), err error) {
	sharedGuard.Lock()
	n, ok := sharedFree.take(c)
	if !ok {
		sharedGuard.Unlock()
		n = sharedUsed.Add(1) - 1
		if n >= sharedEntryCap {
			return 0, nil, errPoolFmt("shared-entry", sharedEntryCap)
		}
		sharedGuard.Lock()
	}
	sharedCells[n] = fn
	sharedGuard.Unlock()
	return SharedEntryPC(n), func() { releaseSharedSlot(n, c) }, nil
}

func releaseSharedSlot(n uint32, c *slotClass) {
	sharedGuard.Lock()
	sharedCells[n] = reflect.Value{}
	sharedGuard.Unlock()
	sharedFree.put(c, n)
}

func init() {
	initSharedTarget()
	AcquireSharedEntryFunc = acquireSharedEntry
	// The family's slots participate in the retire/sweep lifecycle like every
	// other pool (registeredPools -> Sweep): trap 0 means nothing to repoint,
	// the release closures reclaim cells in both the park and retire paths.
	sharedFree.setPool("shared-entry", &sharedUsed, sharedEntryCap, sharedEntryPCs(), 0)
}

// sharedTarget holds reflect.makeFuncStub's code pointer, resolved at init
// from a probe MakeFunc value (reflect.MakeFunc wraps every closure with the
// same ABI0 entry: makeFuncStub -- see reflect/makefunc.go, abi.FuncPCABI0).
// The trampolines branch through it indirectly: Go 1.26+'s linker rejects
// cross-package assembly references to std symbols ("invalid reference to
// reflect.makeFuncStub"), so a direct JMP reflect·makeFuncStub(SB) cannot
// link there. The branch goes through a non-argument temp register -- on
// amd64 in the register form (JMP R12; the (AX) form is MEMORY-indirect and
// branches to [AX]) -- because makeFuncStub spills args only AFTER entry, so
// an argument register clobbered before the jump corrupts the interpreted
// call (observed: a [12]int param arrived shifted by one word). Written once
// by initSharedTarget, before any trampoline can run (a trampoline executes
// only after a closure was installed into a cell). Read by the generated
// assembly only, hence the unused guard.
var sharedTarget uintptr //nolint:unused // read by shared_entry_asm_*.s only

func initSharedTarget() {
	sig := reflect.TypeOf(func() {})
	fn := reflect.MakeFunc(sig, func([]reflect.Value) []reflect.Value { return nil })
	fn2 := reflect.MakeFunc(sig, func([]reflect.Value) []reflect.Value { return nil })
	target := fn.Pointer()
	if fn2.Pointer() != target || target == 0 {
		panic("stubs: shared-entry could not pin reflect.makeFuncStub's code pointer")
	}
	sharedTarget = target
}
