package stubs

import (
	"reflect"
	"unsafe"
)

// Compile-time pins for the shared-entry trampolines' cell addressing. The
// generated asm (shared_entry_asm_*.s) reads the closure pointer word at byte
// offset 24*k+8 of sharedCells: reflect.Value must be exactly 24 bytes (three
// pointer-sized words) with the data pointer second -- the layout mirror pins
// the field order (the fields exist to be measured by unsafe.Sizeof, hence
// the unused guards), TestSharedEntryCellAddressing re-proves the addressing
// against real values at runtime.
type sharedValueLayout struct {
	typ  unsafe.Pointer //nolint:unused // measured by unsafe.Sizeof only
	ptr  unsafe.Pointer //nolint:unused // measured by unsafe.Sizeof only
	flag uintptr        //nolint:unused // measured by unsafe.Sizeof only
}

var (
	_ = [1]struct{}{}[unsafe.Sizeof(reflect.Value{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(sharedValueLayout{})-unsafe.Sizeof(reflect.Value{})]
)
