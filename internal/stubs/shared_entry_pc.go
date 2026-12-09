//go:build !wasm

package stubs

import (
	_ "unsafe" // for go:linkname
)

// sharedEntryTable binds the generated sharedEntryTable GLOBL (one trampoline
// address per slot; see shared_entry_asm_*.s). Link-time DATA references to
// local (<>) TEXT symbols; a plain Go read needs no unsafe.Pointer conversion.
//
//go:linkname sharedEntryTable github.com/mvm-sh/mvm/internal/stubs.sharedEntryTable
var sharedEntryTable [sharedEntryCap]uintptr

// SharedEntryPC returns trampoline n's code address for the method table's
// Ifn/Tfn.
func SharedEntryPC(n uint32) uintptr {
	return sharedEntryTable[n]
}

// sharedEntryPCs returns the full trampoline table for the freeSlots pool
// registration (sweep bookkeeping; see setPool).
func sharedEntryPCs() []uintptr {
	return sharedEntryTable[:]
}
