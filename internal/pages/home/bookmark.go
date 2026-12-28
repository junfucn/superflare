package home

import (
	"bytes"
	"html/template"
	"sort"
	"strconv"
	"strings"

	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/fn"
	"github.com/junfuchang/superflare/internal/pool"
)

type bookmarkModules struct {
	Bookmarks       template.HTML
	Favorites       template.HTML
	HasDescriptions bool
	items           []model.Bookmark
}

func GenerateBookmarkTemplateErr(filter string, options *model.Application) (template.HTML, error) {
	var opts model.Application
	if options != nil {
		opts = *options
	}
	opts.ShowBookmarks, opts.ShowFavorites = true, false
	modules, err := generateBookmarkModules(filter, &opts, nil, true)
	return modules.Bookmarks, err
}

// Both data loaders return a private copy of Items. Reuse it for this request,
// resolving placeholders only after checking visibility and before searching.
func visibleItems(items []model.Bookmark, filter string, requestURL *fn.DynamicURL, canViewPrivate, favoritesOnly bool) []model.Bookmark {
	filter = strings.ToLower(filter)
	visible := items[:0]
	for _, item := range items {
		if item.Private && !canViewPrivate || favoritesOnly && !item.Favorite {
			continue
		}
		// Decide before expanding request-derived host placeholders.
		item.AllowOriginIcon = !item.Private && fn.AllowOriginIcon(item.URL)
		item.URL = fn.ParseDynamicUrlWith(item.URL, requestURL)
		item.LocalURL = fn.ParseDynamicUrlWith(item.LocalURL, requestURL)
		if filter == "" || matchesFilter(item, filter) {
			visible = append(visible, item)
		}
	}
	return visible
}

func matchesFilter(item model.Bookmark, filter string) bool {
	for _, field := range [...]string{item.Name, item.URL, item.LocalURL, item.Desc, item.Subdir} {
		if strings.Contains(strings.ToLower(field), filter) {
			return true
		}
	}
	return false
}

func generateBookmarkModules(filter string, options *model.Application, requestURL *fn.DynamicURL, canViewPrivate bool) (bookmarkModules, error) {
	if !options.ShowBookmarks && !options.ShowFavorites {
		return bookmarkModules{}, nil
	}
	data, err := loadNormalBookmarks()
	if err != nil {
		return bookmarkModules{}, err
	}
	items := visibleItems(data.Items, filter, requestURL, canViewPrivate, !options.ShowBookmarks)
	modules := bookmarkModules{items: items}
	var favorites []model.Bookmark
	if !options.ShowBookmarks {
		favorites = items
	}
	for _, item := range items {
		if options.ShowBookmarks && options.ShowFavorites && item.Favorite {
			favorites = append(favorites, item)
		}
		modules.HasDescriptions = modules.HasDescriptions || strings.TrimSpace(item.Desc) != ""
	}

	b := pool.GetBuffer()
	defer pool.PutBuffer(b)
	if options.ShowBookmarks {
		if len(data.Categories) == 0 {
			renderFlatBookmarks(b, items, options, requestURL)
		} else {
			renderBookmarkGroups(b, data.Categories, items, filter != "", options, requestURL)
		}
		modules.Bookmarks = template.HTML(b.String())
	}
	if len(favorites) > 0 {
		sort.SliceStable(favorites, func(i, j int) bool { return nameLess(favorites[i].Name, favorites[j].Name) })
		b.Reset()
		renderFlatBookmarks(b, favorites, options, requestURL)
		modules.Favorites = template.HTML(b.String())
	}
	return modules, nil
}

func nameLess(left, right string) bool {
	a, b := strings.ToLower(strings.TrimSpace(left)), strings.ToLower(strings.TrimSpace(right))
	if a != b {
		return a < b
	}
	return left < right
}

func renderFlatBookmarks(b *bytes.Buffer, items []model.Bookmark, options *model.Application, requestURL *fn.DynamicURL) {
	b.WriteString(`<div class="bookmark-groups"><div class="bookmark-group-container"><ul class="bookmark-list">`)
	for _, item := range items {
		renderBookmarkItem(b, item, options, requestURL)
	}
	b.WriteString(`</ul></div></div>`)
}

func renderBookmarkGroups(b *bytes.Buffer, categories []model.Category, items []model.Bookmark, expandSubdirs bool, options *model.Application, requestURL *fn.DynamicURL) {
	b.WriteString(`<div class="bookmark-groups">`)
	groups := make(map[string][]*model.Bookmark, len(categories)+1)
	for _, category := range categories {
		groups[strings.TrimSpace(category.ID)] = nil
	}
	for i := range items {
		key := strings.TrimSpace(items[i].Category)
		if _, known := groups[key]; !known {
			key = ""
		}
		groups[key] = append(groups[key], &items[i])
	}
	for _, category := range categories {
		renderBookmarksWithCategories(b, groups[strings.TrimSpace(category.ID)], category, expandSubdirs, options, requestURL)
	}
	renderUngroupedBookmarks(b, groups[""], options, requestURL)
	b.WriteString(`</div>`)
}

func renderBookmarksWithCategories(b *bytes.Buffer, bookmarks []*model.Bookmark, category model.Category, expandSubdirs bool, options *model.Application, requestURL *fn.DynamicURL) {
	if len(bookmarks) == 0 {
		return
	}
	subdirs := make(map[string][]*model.Bookmark)
	subdirOrder := make([]string, 0)
	for _, bookmark := range bookmarks {
		if bookmark.Subdir != "" {
			if _, ok := subdirs[bookmark.Subdir]; !ok {
				subdirOrder = append(subdirOrder, bookmark.Subdir)
			}
			subdirs[bookmark.Subdir] = append(subdirs[bookmark.Subdir], bookmark)
		}
	}
	b.WriteString(`<div class="bookmark-group-container"><h3 class="bookmark-group-title">`)
	b.WriteString(template.HTMLEscapeString(category.Name))
	b.WriteString(`</h3>`)
	if len(subdirOrder) > 0 {
		b.WriteString(`<div class="bookmark-subdirs">`)
		for idx, subdir := range subdirOrder {
			id := "subdir-" + category.ID + "-" + strconv.Itoa(idx)
			b.WriteString(`<details class="bookmark-subdir"`)
			if expandSubdirs {
				b.WriteString(` open`)
			}
			b.WriteString(`><summary title="`)
			b.WriteString(template.HTMLEscapeString(subdir))
			b.WriteString(`">`)
			b.WriteString(template.HTMLEscapeString(subdir))
			b.WriteString(`</summary><ul class="bookmark-list" id="`)
			b.WriteString(template.HTMLEscapeString(id))
			b.WriteString(`">`)
			for _, bookmark := range subdirs[subdir] {
				renderBookmarkItem(b, *bookmark, options, requestURL)
			}
			b.WriteString(`</ul></details>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`<ul class="bookmark-list">`)
	for _, bookmark := range bookmarks {
		if bookmark.Subdir == "" {
			renderBookmarkItem(b, *bookmark, options, requestURL)
		}
	}
	b.WriteString(`</ul></div>`)
}

func renderUngroupedBookmarks(b *bytes.Buffer, bookmarks []*model.Bookmark, options *model.Application, requestURL *fn.DynamicURL) {
	if len(bookmarks) == 0 {
		return
	}
	b.WriteString(`<div class="bookmark-group-container"><h3 class="bookmark-group-title">`)
	b.WriteString(template.HTMLEscapeString(localeUngroupedTitle(options.Locale)))
	b.WriteString(`</h3><ul class="bookmark-list">`)
	for _, bookmark := range bookmarks {
		renderBookmarkItem(b, *bookmark, options, requestURL)
	}
	b.WriteString(`</ul></div>`)
}

func localeUngroupedTitle(locale string) string {
	if strings.EqualFold(strings.TrimSpace(locale), "en") {
		return "Ungrouped"
	}
	return "未分类"
}

func renderBookmarkItem(b *bytes.Buffer, bookmark model.Bookmark, options *model.Application, requestURL *fn.DynamicURL) {
	templateIcon := renderBookmarkIcon(bookmark, options.IconMode)
	b.WriteString(`<li>`)
	b.WriteString(`<a`)
	renderBookmarkLinkAttributes(b, bookmark, options.OpenBookmarkNewTab, options, requestURL)
	b.WriteString(` class="bookmark"`)
	if description := strings.TrimSpace(bookmark.Desc); description != "" {
		b.WriteString(` data-bookmark-description="`)
		b.WriteString(template.HTMLEscapeString(description))
		b.WriteString(`"`)
	}
	b.WriteString(`>`)
	b.WriteString(templateIcon)
	b.WriteString(`<span class="bookmark-label">`)
	b.WriteString(template.HTMLEscapeString(bookmark.Name))
	b.WriteString(`</span></a></li>`)
}
