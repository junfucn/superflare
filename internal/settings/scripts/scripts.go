package scripts

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/internal/auth"
	settingsroot "github.com/junfuchang/superflare/internal/settings"
	"github.com/junfuchang/superflare/internal/statuspage"
)

func RegisterRouting(e *echo.Echo) {
	e.GET(define.SettingPages.Scripts.Path, pageScripts, auth.AuthRequired)
	e.POST(define.SettingPages.Scripts.Path, updateScripts, auth.AuthRequired)
}

func updateScripts(c *echo.Context) error {
	var body struct {
		CustomScripts string `form:"custom-scripts"`
	}
	if err := c.Bind(&body); err != nil {
		return statuspage.HTML(c, http.StatusBadRequest, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusBadRequest, "missing form data"))
	}
	if err := data.UpdateCustomScripts(body.CustomScripts); err != nil {
		return statuspage.HTML(c, http.StatusInternalServerError, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusInternalServerError, err.Error()))
	}
	return settingsroot.RedirectAfterSave(c, define.SettingPages.Scripts.Path)
}

func pageScripts(c *echo.Context) error {
	return settingsroot.Render(c, http.StatusOK, "Scripts", func(page settingsroot.Page) error {
		m, options := page.Data, page.Options
		m["OptionCustomScripts"] = options.CustomScripts
		return nil
	})
}
