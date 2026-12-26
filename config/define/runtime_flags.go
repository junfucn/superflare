package define

import (
	"sync"

	"github.com/junfuchang/superflare/config/model"
)

type AppRuntimeFlagsSnapshot struct {
	Source  model.Flags
	Base    model.Flags
	Current model.Flags
}

type appRuntimeFlagsHolder struct {
	mu  sync.RWMutex
	set bool
	cfg AppRuntimeFlagsSnapshot
}

var appRuntimeFlags appRuntimeFlagsHolder

func StoreAppRuntimeFlags(source model.Flags, base model.Flags, current model.Flags) {
	appRuntimeFlags.mu.Lock()
	defer appRuntimeFlags.mu.Unlock()
	appRuntimeFlags.cfg = AppRuntimeFlagsSnapshot{
		Source:  source,
		Base:    base,
		Current: current,
	}
	appRuntimeFlags.set = true
	MirrorAppRuntimeFlagsForLegacyGlobals(source, base, current)
}

// MirrorAppRuntimeFlagsForLegacyGlobals keeps the historical public variables
// synchronized for old callers and tests. Runtime code should use
// SnapshotAppRuntimeFlags/CurrentAppRuntimeFlags instead of reading these
// compatibility globals directly.
func MirrorAppRuntimeFlagsForLegacyGlobals(source model.Flags, base model.Flags, current model.Flags) {
	AppSourceFlags = source
	AppBaseFlags = base
	AppFlags = current
}

func StoreAppRuntimeCurrentFlags(flags model.Flags) {
	StoreAppRuntimeFlags(flags, flags, flags)
}

// SnapshotAppRuntimeFlags returns all three flag sets before applying port
// fallbacks. The boolean distinguishes a stored snapshot from legacy defaults.
func SnapshotAppRuntimeFlags() (AppRuntimeFlagsSnapshot, bool) {
	appRuntimeFlags.mu.RLock()
	defer appRuntimeFlags.mu.RUnlock()
	if appRuntimeFlags.set {
		return appRuntimeFlags.cfg, true
	}
	return AppRuntimeFlagsSnapshot{Source: AppSourceFlags, Base: AppBaseFlags, Current: AppFlags}, false
}

func CurrentAppRuntimeFlags() model.Flags {
	appRuntimeFlags.mu.RLock()
	defer appRuntimeFlags.mu.RUnlock()
	if appRuntimeFlags.set {
		return appRuntimeFlags.cfg.Current
	}
	return AppFlags
}

func BaseAppRuntimeFlags() model.Flags {
	cfg, _ := SnapshotAppRuntimeFlags()
	return cfg.baseFlags()
}

func (cfg *AppRuntimeFlagsSnapshot) baseFlags() model.Flags {
	if cfg.Base.Port != 0 {
		return cfg.Base
	}
	return cfg.Current
}

func SourceAppRuntimeFlags() model.Flags {
	cfg, _ := SnapshotAppRuntimeFlags()
	if cfg.Source.Port != 0 {
		return cfg.Source
	}
	return cfg.baseFlags()
}

func ResetAppRuntimeFlags() {
	appRuntimeFlags.mu.Lock()
	appRuntimeFlags.cfg = AppRuntimeFlagsSnapshot{}
	appRuntimeFlags.set = false
	appRuntimeFlags.mu.Unlock()
}
