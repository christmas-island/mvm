//go:build !wasm

package stubs

import (
	"reflect"
	"runtime"
)

// SharedEntrySupported reports whether the shared-entry fallback dispatch has
// asm trampolines for this arch (the closure-context register load is per-arch
// assembly; see shared_entry_asm_*.s). Enabled: amd64, arm64 (arm64 verified
// by CI's cross-compile job). riscv64 and ppc64le keep the drop behavior until
// their trampolines are verified; their asm files are gated behind the
// "sharedentry" build tag (never set in CI) so an unverified trampoline can
// never break those builds.
const SharedEntrySupported = runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64"

// SharedEntryKey is the sentinel vm-side wordKey that routes a method to the
// shared-entry fallback (see synthMethodSpec.resolveDispatch).
const SharedEntryKey = "\x00shared-entry"

// AcquireSharedEntryFunc is the acquire implementation, set in init() when
// SharedEntrySupported (nil keeps the fallback off).
var AcquireSharedEntryFunc func(fn reflect.Value, c *slotClass) (pc uintptr, release func(), err error)

// AcquireSharedEntry claims one shared-entry slot for the method closure fn
// (a func value made for the method's itab-form signature, receiver first).
// It returns the trampoline PC for the method's Ifn/Tfn and a release closure
// that nils the cell and parks the slot (the class keys slot reuse, as for
// the typed and word pools). The vm keeps fn reachable in its own Machine
// cell and appends there BEFORE calling this (an install is always followed
// by the method-table fill, and the Machine outlives its rtypes' method
// tables). ErrPoolFull when the 1024 shared-entry slots are exhausted.
func AcquireSharedEntry(recv reflect.Type, m Method, fn reflect.Value) (pc uintptr, release func(), err error) {
	return AcquireSharedEntryFunc(fn, newSlotClass(recv, m))
}
