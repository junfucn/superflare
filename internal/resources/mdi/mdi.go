package mdi

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/labstack/echo/v5"
	"github.com/soulteary/memfs"

	"github.com/junfuchang/superflare/config/define"
)

var MemFs *memfs.FS

const _ASSETS_BASE_DIR = "assets/mdi"
const _ASSETS_WEB_URI = "/" + _ASSETS_BASE_DIR

type iconKey struct {
	name, theme, primary string
	inline, debug        bool
}

type iconAsset struct{ url, markup string }

var iconCache = make(map[iconKey]iconAsset)
var cacheMu sync.RWMutex

//go:embed mdi-cheat-sheets
var MdiExampleAssets embed.FS

func Init() error {
	files := memfs.New()
	err := files.MkdirAll(_ASSETS_BASE_DIR, 0777)
	if err != nil {
		return err
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	MemFs = files
	clear(iconCache)
	return nil
}

func RegisterRouting(e *echo.Echo) {
	e.GET(_ASSETS_WEB_URI+"/*", serveGeneratedIcon)
	if mdiExample, err := fs.Sub(MdiExampleAssets, "mdi-cheat-sheets"); err == nil {
		e.StaticFS(define.RegularPages.Icons.Path, mdiExample)
	}
}

func serveGeneratedIcon(c *echo.Context) error {
	fileName := strings.TrimPrefix(path.Clean("/"+c.Param("*")), "/")
	if fileName == "." || fileName == "" || strings.Contains(fileName, "/") {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	data, err := fs.ReadFile(MemFs, path.Join(_ASSETS_BASE_DIR, fileName))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	return c.Blob(http.StatusOK, "image/svg+xml", data)
}

const _DEFAULT_FAVICON = "/favicon.ico"
const fallbackThemePrimaryColor = "#FFFDEA"

func IconNames() []string {
	names := make([]string, 0, len(iconMap))
	for name := range iconMap {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func normalizeIconName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || iconMap[name] != "" {
		return name
	}
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func iconSVGContent(icon string, fill string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="` + icon + `" style="fill:` + fill + `;"></path></svg>`
}

func themedIconFillColor(fill string) string {
	fill = strings.TrimSpace(fill)
	if fill == "" {
		return fallbackThemePrimaryColor
	}
	return fill
}

func inlineIconMarkup(icon string) string {
	return `<svg viewBox="0 0 24 24"><path d="` + icon + `" style="fill: var(--color-primary);"></path></svg>`
}

func GetIconSVGDataByName(name string) ([]byte, error) {
	iconName := normalizeIconName(name)
	if iconName == "" {
		return nil, fmt.Errorf("icon name is empty")
	}
	icon := iconMap[iconName]
	if icon == "" {
		return nil, fmt.Errorf("icon %q not found", name)
	}
	return []byte(iconSVGContent(icon, themedIconFillColor(define.GetThemeRuntimeSnapshot().Primary))), nil
}

func themeCacheNamespace(themeName, primary string) string {
	if themeName == "" {
		return "default"
	}
	if themeName != "custom" {
		return themeName
	}
	sum := sha256.Sum256([]byte(primary))
	return themeName + "-" + fmt.Sprintf("%x", sum[:4])
}

func IconExists(name string) bool {
	return iconMap[normalizeIconName(name)] != ""
}

func GetIconURLByName(name string) string {
	asset := resolveIcon(name, false)
	if asset.url == "" {
		return _DEFAULT_FAVICON
	}
	return asset.url
}

func GetIconByName(name string) string {
	return resolveIcon(name, true).markup
}

func resolveIcon(name string, allowInline bool) iconAsset {
	name = normalizeIconName(name)
	icon := iconMap[name]
	if icon == "" {
		return iconAsset{}
	}
	flags := define.CurrentAppRuntimeFlags()
	key := iconKey{name: name, inline: allowInline && flags.EnableMinimumRequest}
	if !key.inline {
		theme := define.GetThemeRuntimeSnapshot()
		key.theme, key.primary = strings.TrimSpace(theme.Name), strings.TrimSpace(theme.Primary)
		key.debug = flags.DebugMode
	}
	cacheMu.RLock()
	asset, ok := iconCache[key]
	files := MemFs
	cacheMu.RUnlock()
	if files == nil && !key.inline {
		return iconAsset{markup: inlineIconMarkup(icon)}
	}
	if ok {
		return asset
	}

	cacheMu.Lock()
	defer cacheMu.Unlock()
	if asset, ok := iconCache[key]; ok {
		return asset
	}
	if key.inline {
		asset.markup = inlineIconMarkup(icon)
	} else {
		filename := themeCacheNamespace(key.theme, key.primary) + "-" + name + ".svg"
		svgFile := path.Join(_ASSETS_BASE_DIR, filename)
		content := iconSVGContent(icon, themedIconFillColor(key.primary))
		if err := MemFs.WriteFile(svgFile, []byte(content), 0755); err != nil {
			log.Println("cache builtin icon failed:", err)
			return iconAsset{markup: inlineIconMarkup(icon)}
		}
		asset.url = "/" + svgFile
		if key.debug {
			asset.url += "?v=dev"
		}
		asset.markup = `<img src="` + asset.url + `" width="68" height="68" alt="">`
	}
	iconCache[key] = asset
	return asset
}
