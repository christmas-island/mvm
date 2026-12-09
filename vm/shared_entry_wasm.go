//go:build wasm

package vm

import (
	"github.com/mvm-sh/mvm/internal/stubs"
	"github.com/mvm-sh/mvm/mtype"
)

// Wasm counterparts for the shared-entry fallback identifiers the untagged
// resolver references. The fallback is native-only: wasm dispatches through
// synthSharedPC (one shared PC; resolveDispatch returns before the fallback
// branch), so these compile shims stay inert.

const sharedEntryFallback = false

var acquireSharedEntryHook func(m *Machine, t *mtype.Type, spec synthMethodSpec) (pc uintptr, release func(), err error)

const _ = stubs.SharedEntrySupported
