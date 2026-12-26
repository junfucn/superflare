package settings

import (
	"html/template"
	"net/http"
	"net/url"

	"github.com/labstack/echo/v5"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/auth"
	"github.com/junfuchang/superflare/internal/footer"
	"github.com/junfuchang/superflare/internal/pool"
	"github.com/junfuchang/superflare/internal/resources/templates"
	"github.com/junfuchang/superflare/internal/statuspage"
)

func RegisterRouting(e *echo.Echo) {
	e.GET(define.RegularPages.Settings.Path, pageHome)
	e.GET(define.RegularPages.Settings.Path+"/", pageHome)
}

func RedirectAfterSave(c *echo.Context, path string) error {
	return c.Redirect(http.StatusSeeOther, path+"?saved=1")
}

type Page struct {
	Options       model.Application
	Data          map[string]any
	LoggedIn      bool
	LoginDisabled bool
}

// Render sets up the common settings layout. Only the fields selected by the
// page are exposed to the template, never the complete configuration.
func Render(c *echo.Context, code int, name string, bind func(Page) error) error {
	fail := func(err error) error {
		return statuspage.HTML(c, http.StatusInternalServerError, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), http.StatusInternalServerError, err.Error()))
	}
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		statuspage.BindOptionsLoadError(c, err)
		return fail(err)
	}
	statuspage.BindOptions(c, options)
	options, warnings := statuspage.PrepareSettingsOptionsForRender(options)
	login, err := auth.ResolveLoginDisplayStateForStrictView(c)
	if err != nil {
		return fail(err)
	}
	warnings = auth.AppendSessionWarnings(c, options.Locale, warnings)
	style, warning, err := statuspage.RequireConfiguredBodyStyleForRender(options.Locale, "settings")
	if err != nil {
		return fail(err)
	}
	if warning != "" {
		warnings = append(warnings, warning)
	}
	disabled := auth.IsLoginDisabled(c)
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	m["Locale"] = options.Locale
	m["DebugMode"] = define.CurrentAppRuntimeFlags().DebugMode
	m["PageInlineStyle"] = template.CSS(define.SettingsInlineStyle)
	m["PageName"] = name
	m["PageAppearance"] = style
	m["SettingPages"] = define.SettingPages
	m["ShowSettingsSidebar"] = true
	m["ShowPortsSettings"] = !disabled
	m["DisableLoginMode"] = disabled
	m["ShowLoginInfo"] = login.ShowLoginInfo
	m["UserName"] = login.UserName
	m["LoginDate"] = login.LoginDate
	m["OptionTitle"] = options.Title
	m["OptionSiteIcon"] = options.SiteIcon
	m["RenderWarnings"] = warnings
	footer.BindTemplateData(m, options.Footer)
	m["SettingsSaved"] = code == http.StatusOK &&
		c.Request().Method == http.MethodGet && c.QueryParam("saved") == "1"
	if err := bind(Page{Options: options, Data: m, LoggedIn: login.ShowLoginInfo, LoginDisabled: disabled}); err != nil {
		return fail(err)
	}
	return templates.Render(c, code, "settings.html", m)
}

func pageHome(c *echo.Context) error {
	target := define.SettingPages.Theme.Path
	if rawQuery := c.QueryString(); rawQuery != "" {
		if parsed, err := url.Parse(target); err == nil {
			parsed.RawQuery = rawQuery
			target = parsed.String()
		}
	}
	return c.Redirect(http.StatusFound, target)
}
