package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/fn"
	"github.com/junfuchang/superflare/internal/resources/mdi"
	"github.com/junfuchang/superflare/internal/testutil"
)

func prepareIconTest(t *testing.T) {
	t.Helper()
	if err := mdi.Init(); err != nil {
		t.Fatalf("mdi.Init: %v", err)
	}
	define.StoreThemeRuntimeSnapshot(define.ThemeRuntimeSnapshot{
		Name:    "blackboard",
		Primary: "rgba(255, 253, 234, 1)",
	})
}

func TestRenderBookmarkIcon_EmptyIconUsesSiteFaviconInFillingMode(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{URL: "https://example.com/path?q=1"}, "FILLING")
	if !strings.Contains(out, `/assets/mdi/`) || !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("empty bookmark icon should return builtin bookmark icon before cache is ready, got %q", out)
	}
}

func TestOnlyPublicStaticHTTPSBookmarksOfferOriginIcons(t *testing.T) {
	prepareIconTest(t)
	links := []model.Bookmark{
		{URL: "https://public.sample.net/path?q=1"},
		{URL: "https://private.sample.net", Private: true},
		{URL: "https://{hostname}/"},
		{URL: "https://public.sample.net/{host}"},
		{URL: "https://nas.local/"},
		{URL: "https://192.168.1.2/"},
		{URL: "http://public.sample.net/"},
		{URL: "https://public.sample.net:8443/"},
		{URL: "https://name@public.sample.net/"},
		{URL: "https://public.sample.net/", Icon: "git"},
	}
	items := visibleItems(links, "", &fn.DynamicURL{Hostname: "dynamic.sample.net"}, true, false)
	for i, item := range items {
		if got := strings.Contains(renderBookmarkIcon(item, "FILLING"), `data-site-icon-origin="1"`); got != (i == 0) {
			t.Errorf("item %d: origin loading = %v", i, got)
		}
	}
}

func TestRenderBookmarkIcon_CacheMissMarksFallbackForAsyncSiteFavicon(t *testing.T) {
	prepareIconTest(t)
	origFast := getSiteFaviconFast
	origAssetURL := getSiteFaviconAssetURL
	getSiteFaviconFast = func(_ string, fallback string) string {
		return fallback
	}
	getSiteFaviconAssetURL = func(link string) string {
		if link != "https://example.com/path" {
			t.Fatalf("unexpected favicon link: %s", link)
		}
		return "/assets/site-icons?src=https%3A%2F%2Fexample.com%2Ffavicon.ico"
	}
	defer func() {
		getSiteFaviconFast = origFast
		getSiteFaviconAssetURL = origAssetURL
	}()

	out := renderBookmarkIcon(model.Bookmark{URL: "https://example.com/path"}, "FILLING")
	if !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("cache miss should still render builtin bookmark fallback, got %q", out)
	}
	if !strings.Contains(out, `data-site-icon-src="/assets/site-icons?src=https%3A%2F%2Fexample.com%2Ffavicon.ico"`) {
		t.Fatalf("cache miss fallback should be marked for async favicon refresh, got %q", out)
	}
	if !strings.Contains(out, `loading="lazy"`) {
		t.Fatalf("cache miss fallback should not block page load, got %q", out)
	}
}

func TestRenderBookmarkIcon_MinimumRequestCacheMissMarksInlineFallbackForAsyncSiteFavicon(t *testing.T) {
	prepareIconTest(t)
	testutil.UseRuntimeFlags(t, model.Flags{EnableMinimumRequest: true})

	origFast := getSiteFaviconFast
	origAssetURL := getSiteFaviconAssetURL
	getSiteFaviconFast = func(_ string, fallback string) string {
		return fallback
	}
	getSiteFaviconAssetURL = func(_ string) string {
		return "/assets/site-icons?src=https%3A%2F%2Fexample.com%2Ffavicon.ico"
	}
	defer func() {
		getSiteFaviconFast = origFast
		getSiteFaviconAssetURL = origAssetURL
	}()

	out := renderBookmarkIcon(model.Bookmark{URL: "https://example.com/path"}, "FILLING")
	if !strings.HasPrefix(out, "<svg ") {
		t.Fatalf("minimum request cache miss should keep inline svg fallback, got %q", out)
	}
	if !strings.Contains(out, `data-site-icon-src="/assets/site-icons?src=https%3A%2F%2Fexample.com%2Ffavicon.ico"`) {
		t.Fatalf("minimum request inline fallback should be marked for async favicon refresh, got %q", out)
	}
}

func TestRenderBookmarkIcon_CacheHitRendersDirectlyWithoutAsyncFallback(t *testing.T) {
	prepareIconTest(t)
	tmpDir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir tmp: %v", err)
	}
	defer func() { _ = os.Chdir(oldWD) }()

	iconURL := "https://example.com/favicon.ico"
	cachePath := filepath.Join(tmpDir, "var", "cache", "site-icons", fn.SiteFaviconCacheKeyForTest(iconURL)+".bin")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		t.Fatalf("MkdirAll cache: %v", err)
	}
	if err := os.WriteFile(cachePath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0644); err != nil {
		t.Fatalf("WriteFile cache: %v", err)
	}

	out := renderBookmarkIcon(model.Bookmark{URL: "https://example.com/path"}, "FILLING")
	if !strings.Contains(out, `src="/assets/site-icons?src=https%3A%2F%2Fexample.com%2Ffavicon.ico"`) {
		t.Fatalf("cached favicon should render directly from the validated cache, got %q", out)
	}
	if strings.Contains(out, `data-site-icon-src=`) {
		t.Fatalf("cached favicon should not use the asynchronous fallback path, got %q", out)
	}
	for _, expected := range []string{
		`loading="lazy"`,
		`decoding="async"`,
		`data-site-icon-direct="1"`,
		`data-site-icon-fallback-src="/assets/mdi/blackboard-bookmark.svg"`,
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("cached favicon should retain browser error fallback %q, got %q", expected, out)
		}
	}
}

func TestRenderBookmarkIcon_InvalidCacheKeepsAsyncFallback(t *testing.T) {
	prepareIconTest(t)
	tmpDir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir tmp: %v", err)
	}
	defer func() { _ = os.Chdir(oldWD) }()

	iconURL := "https://example.com/favicon.ico"
	cachePath := filepath.Join(tmpDir, "var", "cache", "site-icons", fn.SiteFaviconCacheKeyForTest(iconURL)+".bin")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		t.Fatalf("MkdirAll cache: %v", err)
	}
	if err := os.WriteFile(cachePath, []byte(`<!doctype html><html><body><svg></svg></body></html>`), 0644); err != nil {
		t.Fatalf("WriteFile cache: %v", err)
	}

	out := renderBookmarkIcon(model.Bookmark{URL: "https://example.com/path"}, "FILLING")
	if !strings.Contains(out, `data-site-icon-src="/assets/site-icons?src=https%3A%2F%2Fexample.com%2Ffavicon.ico"`) {
		t.Fatalf("invalid cache should keep the asynchronous favicon path, got %q", out)
	}
	if !strings.Contains(out, `src="/assets/mdi/blackboard-bookmark.svg"`) {
		t.Fatalf("invalid cache should keep the builtin fallback visible, got %q", out)
	}
}

func TestRenderBookmarkIcon_ExplicitImageWins(t *testing.T) {
	prepareIconTest(t)
	const icon = "https://cdn.example.com/icon.png"
	out := renderBookmarkIcon(model.Bookmark{Icon: icon, URL: "https://example.com/path"}, "DEFAULT")
	if !strings.Contains(out, `src="https://cdn.example.com/icon.png"`) {
		t.Fatalf("explicit image icon should be used, got %q", out)
	}
	if strings.Contains(out, "example.com/favicon.ico") || strings.Contains(out, "data-site-icon-direct") {
		t.Fatalf("explicit image icon should not be replaced by site favicon, got %q", out)
	}
	for _, expected := range []string{`loading="lazy"`, `decoding="async"`, `data-site-icon-fallback-src="/assets/mdi/blackboard-bookmark.svg"`} {
		if !strings.Contains(out, expected) {
			t.Fatalf("explicit image icon should not block page load or rendering, missing %q in %q", expected, out)
		}
	}
}

func TestRenderBookmarkIcon_BuiltinImageDoesNotBlockPageLoad(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{Icon: "git", URL: "https://example.com/path"}, "DEFAULT")
	if !strings.Contains(out, `src="/assets/mdi/blackboard-git.svg"`) || !strings.Contains(out, `loading="lazy"`) {
		t.Fatalf("builtin image icon should retain its source without blocking page load, got %q", out)
	}
}

func TestRenderBookmarkIcon_InvalidMDIIconFallsBackToSiteFavicon(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{Icon: "definitely-not-a-real-mdi-icon", URL: "https://example.com/path"}, "FILLING")
	if !strings.Contains(out, `/assets/mdi/`) || !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("invalid mdi icon should fall back to builtin bookmark icon before cache is ready, got %q", out)
	}
}

func TestRenderBookmarkIcon_InvalidURLFallsBackToBuiltinIconInFillingMode(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{URL: "not-a-valid-url"}, "FILLING")
	if !strings.Contains(out, `/assets/mdi/`) {
		t.Fatalf("filling mode should fall back to builtin icon when favicon fetch fails, got %q", out)
	}
	if !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("filling mode should use builtin bookmark icon when favicon fetch fails, got %q", out)
	}
}

func TestRenderBookmarkIcon_LocalURLFallsBackToBuiltinIconInFillingModeOnCacheMiss(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{URL: "http://192.168.0.250:65530"}, "FILLING")
	if !strings.Contains(out, `/assets/mdi/`) {
		t.Fatalf("local network favicon cache miss should still fall back to builtin icon, got %q", out)
	}
	if !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("local network favicon cache miss should use builtin bookmark icon, got %q", out)
	}
}

func TestRenderBookmarkIcon_InvalidExplicitIconFallsBackToBuiltinIconInFillingMode(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{Icon: "definitely-not-a-real-mdi-icon", URL: "not-a-valid-url"}, "FILLING")
	if !strings.Contains(out, `/assets/mdi/`) {
		t.Fatalf("invalid explicit icon should fall back to builtin icon in filling mode, got %q", out)
	}
	if !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("invalid explicit icon should use builtin bookmark icon in filling mode, got %q", out)
	}
}

func TestRenderBookmarkIcon_DefaultModeKeepsEmptyIconBlank(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{URL: "https://example.com/path?q=1"}, "DEFAULT")
	if out != "" {
		t.Fatalf("default mode should keep empty icon blank, got %q", out)
	}
}

func TestRenderBookmarkIcon_DefaultModeFallsBackForInvalidIcon(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{Icon: "definitely-not-a-real-mdi-icon", URL: "https://example.com/path"}, "DEFAULT")
	if !strings.Contains(out, `/assets/mdi/`) || !strings.Contains(out, `bookmark.svg`) {
		t.Fatalf("default mode should fall back to builtin bookmark icon for invalid icon names, got %q", out)
	}
}

func TestRenderBookmarkIcon_NoneModeHidesExplicitImageIcon(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{Icon: "https://cdn.example.com/icon.png", URL: "https://example.com/path"}, "NONE")
	if out != "" {
		t.Fatalf("none mode should hide all icons, got %q", out)
	}
}

func TestRenderBookmarkIcon_NoneModeHidesBuiltInIcon(t *testing.T) {
	prepareIconTest(t)
	out := renderBookmarkIcon(model.Bookmark{Icon: "git", URL: "https://example.com/path"}, "NONE")
	if out != "" {
		t.Fatalf("none mode should hide built-in icons, got %q", out)
	}
}
