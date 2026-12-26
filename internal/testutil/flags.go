package testutil

import (
	"testing"

	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
)

// UseRuntimeFlags isolates tests that need the same snapshot as a running server.
func UseRuntimeFlags(t testing.TB, flags model.Flags) {
	t.Helper()
	previous, set := define.SnapshotAppRuntimeFlags()
	t.Cleanup(func() {
		define.StoreAppRuntimeFlags(previous.Source, previous.Base, previous.Current)
		if !set {
			define.ResetAppRuntimeFlags()
		}
	})
	define.StoreAppRuntimeCurrentFlags(flags)
}
