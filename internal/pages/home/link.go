package home

import (
	"bytes"
	"html/template"
	"net/url"
	"strings"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/config/validation"
	"github.com/junfuchang/superflare/internal/fn"
	"github.com/junfuchang/superflare/internal/localnetwork"
)

func bookmarkSourceHref(sourceURL string, enableEncryptedLink bool, requestURL *fn.DynamicURL) string {
	if !validation.IsSafeNavigationURL(sourceURL) {
		return ""
	}
	scheme, _, hasScheme := strings.Cut(sourceURL, "://")
	if enableEncryptedLink || hasScheme && strings.EqualFold(scheme, "chrome-extension") {
		return define.MiscPages.RedirHelper.Path + "?go=" + data.Base64EncodeUrl(sourceURL) + redirectPageContext(requestURL)
	}
	return sourceURL
}

func localRedirectHref(sourceURL, localURL string, requestURL *fn.DynamicURL) string {
	return define.MiscPages.RedirLocal.Path + "?go=" + data.Base64EncodeUrl(sourceURL) + "&local=" + data.Base64EncodeUrl(localURL) + redirectPageContext(requestURL)
}

func renderBookmarkNavigationAttributes(b *bytes.Buffer, href string, openInNewTab bool) {
	if openInNewTab && href != "" {
		b.WriteString(` target="_blank"`)
	}
	b.WriteString(` rel="noopener"`)
	if href == "" {
		b.WriteString(` tabindex="0" role="link" aria-disabled="true"`)
		return
	}
	b.WriteString(` href="`)
	b.WriteString(template.HTMLEscapeString(href))
	b.WriteByte('"')
}

func redirectPageContext(requestURL *fn.DynamicURL) string {
	if requestURL == nil || requestURL.Origin == "" {
		return ""
	}
	requestURI, ok := strings.CutPrefix(requestURL.Href, requestURL.Origin)
	if !ok || requestURI == "" {
		return ""
	}
	return "&from=" + url.QueryEscape(requestURI)
}

func shouldUseLocalRedirect(sourceURL, localURL string) bool {
	return localURL != "" && sourceURL != localURL && localnetwork.IsHTTPURL(localURL) && localnetwork.IsHTTPURL(sourceURL)
}

func renderBookmarkLinkAttributes(b *bytes.Buffer, item model.Bookmark, openInNewTab bool, options *model.Application, requestURL *fn.DynamicURL) {
	sourceHref := bookmarkSourceHref(item.URL, options.EnableEncryptedLink, requestURL)
	hasLocal := sourceHref != "" && shouldUseLocalRedirect(item.URL, item.LocalURL)
	href := sourceHref
	if hasLocal && !options.LocalNetworkDirectFallback {
		href = localRedirectHref(item.URL, item.LocalURL, requestURL)
	}
	renderBookmarkNavigationAttributes(b, href, openInNewTab)
	if !hasLocal {
		return
	}
	b.WriteString(` data-network-local="`)
	b.WriteString(template.HTMLEscapeString(item.LocalURL))
	b.WriteString(`" data-network-source="`)
	b.WriteString(template.HTMLEscapeString(sourceHref))
	b.WriteByte('"')
	if !options.LocalNetworkDirectFallback {
		b.WriteString(` data-network-redirect="`)
		b.WriteString(template.HTMLEscapeString(href))
		b.WriteByte('"')
	}
}
