package seo

import (
	"strings"

	"github.com/junfuchang/superflare/config/define"
)

// VisibilityIsPrivate also excludes trusted, login-disabled instances from
// indexing, since their navigation pages include private items.
func VisibilityIsPrivate() bool {
	runtime := define.CurrentAppRuntimeFlags()
	return runtime.DisableLoginMode || strings.EqualFold(strings.TrimSpace(runtime.Visibility), "PRIVATE")
}
