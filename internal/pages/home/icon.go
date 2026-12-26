package home

import (
	"html/template"
	"strings"

	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/internal/fn"
	"github.com/junfuchang/superflare/internal/resources/mdi"
)

var getSiteFaviconFast = fn.GetSiteFaviconFast
var getSiteFaviconAssetURL = fn.GetSiteFaviconAssetURL

func renderBookmarkIcon(icon, link, iconMode string) string {
	iconMode = strings.ToUpper(strings.TrimSpace(iconMode))
	icon = strings.TrimSpace(icon)
	if iconMode == define.IconModeHidden || icon == "" && iconMode != define.IconModeMissingFill {
		return ""
	}
	if strings.HasPrefix(icon, "http://") || strings.HasPrefix(icon, "https://") {
		return `<img loading="lazy" data-site-icon-fallback-src="` + template.HTMLEscapeString(mdi.GetIconURLByName("bookmark")) + `" src="` + template.HTMLEscapeString(icon) + `" decoding="async" alt="">`
	}
	if icon != "" {
		if markup := mdi.GetIconByName(icon); markup != "" {
			return strings.Replace(markup, "<img ", `<img loading="lazy" `, 1)
		}
	}
	if favicon := getSiteFaviconFast(link, ""); favicon != "" {
		fallbackURL := template.HTMLEscapeString(mdi.GetIconURLByName("bookmark"))
		return `<img loading="lazy" data-site-icon-direct="1" data-site-icon-fallback-src="` + fallbackURL + `" ` + strings.TrimPrefix(favicon, "<img ")
	}
	fallback := mdi.GetIconByName("bookmark")
	iconURL := getSiteFaviconAssetURL(link)
	if iconURL == "" {
		return strings.Replace(fallback, "<img ", `<img loading="lazy" `, 1)
	}
	src := template.HTMLEscapeString(iconURL)
	if rest, ok := strings.CutPrefix(fallback, "<img "); ok {
		return `<img loading="lazy" data-site-icon-src="` + src + `" ` + rest
	}
	return `<svg data-site-icon-src="` + src + `" ` + strings.TrimPrefix(fallback, "<svg ")
}
