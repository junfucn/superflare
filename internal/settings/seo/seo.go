package seo

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/auth"
	settingsroot "github.com/junfuchang/superflare/internal/settings"
	"github.com/junfuchang/superflare/internal/statuspage"
)

func RegisterRouting(e *echo.Echo) {
	e.GET(define.SettingPages.SEO.Path, pageSEO, auth.AuthRequired)
	e.POST(define.SettingPages.SEO.Path, updateSEOOptions, auth.AuthRequired)
}

func updateSEOOptions(c *echo.Context) error {
	var body struct {
		SiteURL        string `form:"site-url"`
		SEODescription string `form:"seo-description"`
		SEOKeywords    string `form:"seo-keywords"`
		SEOImage       string `form:"seo-image"`
		SEOAuthor      string `form:"seo-author"`
		SEONoIndex     string `form:"seo-noindex"`
	}
	if err := c.Bind(&body); err != nil {
		return statuspage.HTML(c, http.StatusBadRequest, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusBadRequest, "missing form data"))
	}
	var update model.Application
	update.SiteURL = strings.TrimSpace(body.SiteURL)
	update.SEODescription = strings.TrimSpace(body.SEODescription)
	update.SEOKeywords = strings.TrimSpace(body.SEOKeywords)
	update.SEOImage = strings.TrimSpace(body.SEOImage)
	update.SEOAuthor = strings.TrimSpace(body.SEOAuthor)
	update.SEONoIndex = strings.TrimSpace(body.SEONoIndex) == "1"
	if err := data.UpdateSEO(update); err != nil {
		return statuspage.HTML(c, http.StatusBadRequest, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusBadRequest, err.Error()))
	}
	return settingsroot.RedirectAfterSave(c, define.SettingPages.SEO.Path)
}

func pageSEO(c *echo.Context) error {
	return settingsroot.Render(c, http.StatusOK, "SEO", func(page settingsroot.Page) error {
		m, options := page.Data, page.Options
		m["OptionSiteURL"] = options.SiteURL
		m["OptionSEODescription"] = options.SEODescription
		m["OptionSEOKeywords"] = options.SEOKeywords
		m["OptionSEOImage"] = options.SEOImage
		m["OptionSEOAuthor"] = options.SEOAuthor
		m["OptionSEONoIndex"] = options.SEONoIndex
		return nil
	})
}
