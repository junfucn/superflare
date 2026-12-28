package assets

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/internal/auth"
)

func allowedSiteIconSources(c *echo.Context) (func(string) bool, error) {
	canViewPrivate := auth.IsLoginDisabled(c) || auth.ResolveLoginDisplayStateForView(c).ShowLoginInfo
	return data.LoadSiteIconSources(canViewPrivate)
}

func requireConfiguredBackground(c *echo.Context, source string) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "background configuration unavailable")
	}
	if strings.EqualFold(options.BackgroundImageMode, "upload") || source != strings.TrimSpace(options.BackgroundImage) {
		return echo.NewHTTPError(http.StatusForbidden, "background source is not configured")
	}
	return nil
}

func protectImageResponse(c *echo.Context) {
	c.Response().Header().Set("Content-Security-Policy", siteIconContentSecurityPolicy)
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
}
