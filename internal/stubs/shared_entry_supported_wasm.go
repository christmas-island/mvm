//go:build wasm

package stubs

// Wasm counterparts for the shared-entry fallback gate (see
// shared_entry_supported.go): the fallback is native-only, wasm keeps its
// synthSharedPC path. SharedEntryKey exists on every arch so the untagged
// resolver compiles; it is never assigned there (synthSharedPC returns first).
const (
	SharedEntrySupported = false
	SharedEntryKey       = "\x00shared-entry"
)
