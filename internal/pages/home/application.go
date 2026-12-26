package home

import (
	"bytes"
	"html/template"
	"sort"
	"strconv"
	"strings"

	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/fn"
	"github.com/junfuchang/superflare/internal/i18n"
	"github.com/junfuchang/superflare/internal/pool"
	"github.com/junfuchang/superflare/internal/resources/mdi"
)

type applicationProjection struct {
	HTML           template.HTML
	Modals         template.HTML
	HasDirectories bool
	items          []model.Bookmark
}

type applicationDirectory struct {
	Name  string
	Items []*model.Bookmark
}

func GenerateApplicationsTemplateErr(filter string, options *model.Application) (template.HTML, error) {
	if options == nil {
		options = &model.Application{}
	}
	projection, err := generateApplications(filter, options, nil, true)
	return projection.HTML, err
}

func generateApplications(filter string, options *model.Application, requestURL *fn.DynamicURL, canViewPrivate bool) (applicationProjection, error) {
	data, err := loadFavoriteBookmarks()
	if err != nil {
		return applicationProjection{}, err
	}
	apps := visibleItems(data.Items, filter, requestURL, canViewPrivate, false)
	var directories []applicationDirectory
	directoryIndexes := make(map[string]int)
	for i := range apps {
		subdir := strings.TrimSpace(apps[i].Subdir)
		if subdir == "" {
			continue
		}
		index, ok := directoryIndexes[subdir]
		if !ok {
			index = len(directories)
			directoryIndexes[subdir] = index
			directories = append(directories, applicationDirectory{Name: subdir})
		}
		directories[index].Items = append(directories[index].Items, &apps[i])
	}
	sort.Slice(directories, func(i, j int) bool { return nameLess(directories[i].Name, directories[j].Name) })

	b := pool.GetBuffer()
	defer pool.PutBuffer(b)
	modals := pool.GetBuffer()
	defer pool.PutBuffer(modals)
	for index, directory := range directories {
		renderApplicationDirectory(b, directory, index)
		renderApplicationDirectoryModal(modals, directory, index, options, requestURL)
	}
	for _, app := range apps {
		if strings.TrimSpace(app.Subdir) == "" {
			renderApplicationItem(b, app, options, requestURL)
		}
	}

	return applicationProjection{
		HTML:           template.HTML(b.String()),
		Modals:         template.HTML(modals.String()),
		HasDirectories: len(directories) > 0,
		items:          apps,
	}, nil
}

func renderApplicationDirectory(b *bytes.Buffer, directory applicationDirectory, index int) {
	modalID := "application-subdir-modal-" + strconv.Itoa(index)
	escapedModalID := template.HTMLEscapeString(modalID)
	escapedName := template.HTMLEscapeString(directory.Name)

	b.WriteString(`<div class="app-container application-subdirectory-trigger" data-application-subdirectory="`)
	b.WriteString(escapedName)
	b.WriteString(`"><a rel="noopener" href="#`)
	b.WriteString(escapedModalID)
	b.WriteString(`" class="app-item" title="`)
	b.WriteString(escapedName)
	b.WriteString(`" aria-haspopup="dialog" aria-expanded="false" aria-controls="`)
	b.WriteString(escapedModalID)
	b.WriteString(`"><div class="app-icon">`)
	b.WriteString(mdi.GetIconByName("folder"))
	b.WriteString(`</div><div class="app-text has-icon"><p class="app-title">`)
	b.WriteString(escapedName)
	b.WriteString(`</p></div></a></div>`)
}

func renderApplicationDirectoryModal(b *bytes.Buffer, directory applicationDirectory, index int, options *model.Application, requestURL *fn.DynamicURL) {
	indexString := strconv.Itoa(index)
	modalID := template.HTMLEscapeString("application-subdir-modal-" + indexString)
	titleID := template.HTMLEscapeString("application-subdir-title-" + indexString)
	escapedName := template.HTMLEscapeString(directory.Name)
	closeLabel := template.HTMLEscapeString(i18n.T(options.Locale, "close"))

	b.WriteString(`<div id="`)
	b.WriteString(modalID)
	b.WriteString(`" class="application-subdirectory-modal"><a href="#" class="application-subdirectory-backdrop" tabindex="-1" aria-hidden="true"></a><div class="application-subdirectory-panel" tabindex="-1" role="dialog" aria-modal="true" aria-labelledby="`)
	b.WriteString(titleID)
	b.WriteString(`"><div class="application-subdirectory-header"><h2 id="`)
	b.WriteString(titleID)
	b.WriteString(`">`)
	b.WriteString(escapedName)
	b.WriteString(`</h2><a href="#" class="application-subdirectory-close" aria-label="`)
	b.WriteString(closeLabel)
	b.WriteString(`">&times;</a></div><div class="application-subdirectory-content apps-surface clearfix">`)
	for _, app := range directory.Items {
		renderApplicationItem(b, *app, options, requestURL)
	}
	b.WriteString(`</div></div></div>`)
}

func renderApplicationItem(b *bytes.Buffer, app model.Bookmark, options *model.Application, requestURL *fn.DynamicURL) {
	icon := renderBookmarkIcon(app.Icon, app.URL, options.IconMode)
	writeApplicationCard(b, app, icon, options, requestURL)
}

func writeApplicationCard(b *bytes.Buffer, app model.Bookmark, icon string, options *model.Application, requestURL *fn.DynamicURL) {
	desc := app.Desc
	if desc == "" {
		desc = app.URL
	}
	escapedID := template.HTMLEscapeString(app.Icon)
	escapedName := template.HTMLEscapeString(app.Name)
	escapedDesc := template.HTMLEscapeString(desc)
	b.WriteString(`<div class="app-container" data-id="`)
	b.WriteString(escapedID)
	b.WriteString(`"><a`)
	renderBookmarkLinkAttributes(b, app, options.OpenAppNewTab, options, requestURL)
	b.WriteString(` class="app-item" title="`)
	b.WriteString(escapedName)
	b.WriteString(`"`)
	if icon != "" {
		b.WriteString(`><div class="app-icon">`)
		b.WriteString(icon)
		b.WriteString(`</div><div class="app-text has-icon"><p class="app-title">`)
	} else {
		b.WriteString(`><div class="app-text"><p class="app-title">`)
	}
	b.WriteString(escapedName)
	b.WriteString(`</p><p class="app-desc">`)
	b.WriteString(escapedDesc)
	b.WriteString(`</p></div></a></div>`)
}
