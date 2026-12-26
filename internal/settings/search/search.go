package search

import (
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/validation"
	"github.com/junfuchang/superflare/internal/auth"
	settingsroot "github.com/junfuchang/superflare/internal/settings"
	"github.com/junfuchang/superflare/internal/statuspage"
)

func RegisterRouting(e *echo.Echo) {
	e.GET(define.SettingPages.Search.Path, pageSearch, auth.AuthRequired)
	e.POST(define.SettingPages.Search.Path, updateSearchOptions, auth.AuthRequired)
}

type searchForm struct {
	ShowSearchComponent        bool   `form:"show-search-component"`
	DisabledSearchAutoFocus    bool   `form:"disabled-search-auto-focus"`
	SearchMode                 string `form:"search-mode"`
	SearchEngine               string `form:"search-engine"`
	SearchEngineOpenMode       string `form:"search-engine-open-mode"`
	SearchEngineCustomTemplate string `form:"search-engine-custom-template"`
}

func updateSearchOptions(c *echo.Context) error {
	var body searchForm
	if err := c.Bind(&body); err != nil {
		return statuspage.HTML(c, http.StatusBadRequest, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusBadRequest, "missing form data"))
	}
	if err := data.UpdateSearch(body.ShowSearchComponent, body.DisabledSearchAutoFocus, body.SearchMode, body.SearchEngine, body.SearchEngineOpenMode, body.SearchEngineCustomTemplate); err != nil {
		if errors.Is(err, validation.ErrInvalidSearchTemplate) {
			return renderSearchSettings(c, http.StatusBadRequest, &body)
		}
		return statuspage.HTML(c, http.StatusInternalServerError, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusInternalServerError, err.Error()))
	}
	return settingsroot.RedirectAfterSave(c, define.SettingPages.Search.Path)
}

func pageSearch(c *echo.Context) error {
	return renderSearchSettings(c, http.StatusOK, nil)
}

func renderSearchSettings(c *echo.Context, code int, submitted *searchForm) error {
	return settingsroot.Render(c, code, "Search", func(page settingsroot.Page) error {
		m, options := page.Data, page.Options
		if submitted != nil {
			options.ShowSearchComponent = submitted.ShowSearchComponent
			options.DisabledSearchAutoFocus = submitted.DisabledSearchAutoFocus
			options.SearchMode = submitted.SearchMode
			options.SearchEngine = submitted.SearchEngine
			options.SearchEngineOpenMode = submitted.SearchEngineOpenMode
			options.SearchEngineCustomTemplate = submitted.SearchEngineCustomTemplate
		}
		templateInvalid := false
		if strings.EqualFold(strings.TrimSpace(options.SearchMode), "engine") &&
			strings.EqualFold(strings.TrimSpace(options.SearchEngine), "custom") {
			_, err := validation.BuildSearchURL(options.SearchEngineCustomTemplate, "example")
			templateInvalid = err != nil
		}
		m["ShowSearchComponent"] = options.ShowSearchComponent
		m["DisabledSearchAutoFocus"] = options.DisabledSearchAutoFocus
		m["SearchMode"] = options.SearchMode
		m["SearchEngine"] = options.SearchEngine
		m["SearchEngineOpenMode"] = options.SearchEngineOpenMode
		m["SearchEngineCustomTemplate"] = options.SearchEngineCustomTemplate
		m["SearchEngineCustomTemplateInvalid"] = templateInvalid
		return nil
	})
}
