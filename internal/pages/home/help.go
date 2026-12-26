package home

import (
	"html/template"

	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/i18n"
	"github.com/junfuchang/superflare/internal/pool"
	"github.com/junfuchang/superflare/internal/resources/mdi"
)

var getHelpIconByName = mdi.GetIconByName

func GenerateHelpTemplate(locale string) template.HTML {
	locale = i18n.NormalizeLocale(locale)
	runtime := define.CurrentAppRuntimeFlags()
	apps := []model.Bookmark{
		{
			Name: i18n.T(locale, "page_home"),
			URL:  define.RegularPages.Home.Path,
			Icon: "homeCircle",
		},
		{
			Name: i18n.T(locale, "page_help"),
			URL:  define.RegularPages.Help.Path,
			Icon: "helpCircle",
		},
		{
			Name: i18n.T(locale, "app_settings"),
			URL:  define.RegularPages.Settings.Path,
			Icon: "fireCircle",
		},
	}

	if runtime.EnableGuide {
		apps = append(apps, model.Bookmark{
			Name: localeLabel(locale, "使用向导", "Guide"),
			URL:  define.RegularPages.Guide.Path,
			Icon: "radioactiveCircleOutline",
		})
	}

	if runtime.EnableEditor {
		apps = append(apps, model.Bookmark{
			Name: localeLabel(locale, "在线编辑", "Editor"),
			URL:  define.RegularPages.Editor.Path,
			Icon: "pencilCircle",
		})
	}

	apps = append(apps, model.Bookmark{
		Name: localeLabel(locale, "图标库", "Icons"),
		URL:  define.RegularPages.Icons.Path,
		Icon: "heartCircle",
	})

	b := pool.GetBuffer()
	defer pool.PutBuffer(b)
	var options model.Application
	for _, app := range apps {
		writeApplicationCard(b, app, renderHelpIcon(app.Icon), &options, nil)
	}
	return template.HTML(b.String())
}

func renderHelpIcon(icon string) string {
	if rendered := getHelpIconByName(icon); rendered != "" {
		return rendered
	}
	return mdi.GetIconByName("bookmark")
}

func localeLabel(locale string, zh string, en string) string {
	if i18n.NormalizeLocale(locale) == "en" {
		return en
	}
	return zh
}
