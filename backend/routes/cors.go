package routes

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v5"
)

// allowSameOriginRequest grants credentialed CORS only when the browser Origin
// matches the scheme and host used to reach kubewall. The bundled UI and the
// Vite development proxy are same-origin, so cross-origin access is unnecessary.
func allowSameOriginRequest(c *echo.Context, origin string) (string, bool, error) {
	if !isSameOriginRequest(c, origin) {
		return "", false, nil
	}
	return origin, true, nil
}

func isSameOriginRequest(c *echo.Context, origin string) bool {
	originURL, err := url.Parse(origin)
	if err != nil || !isHTTPOrigin(originURL) {
		return false
	}

	requestURL, err := url.Parse(c.Scheme() + "://" + c.Request().Host)
	if err != nil || !isHTTPOrigin(requestURL) {
		return false
	}

	if !strings.EqualFold(originURL.Scheme, requestURL.Scheme) ||
		!strings.EqualFold(originURL.Hostname(), requestURL.Hostname()) ||
		originPort(originURL) != originPort(requestURL) {
		return false
	}

	return true
}

// rejectCrossOriginRequests blocks actual cross-origin requests after Echo's
// CORS middleware has omitted its response headers. The middleware deliberately
// forwards actual requests, including CORS-safelisted multipart POSTs, so
// withholding the headers alone does not prevent cross-site state changes.
// Sec-Fetch-Site preserves same-origin browser requests when a reverse proxy
// rewrites Host; Origin is checked when that header is unavailable.
func rejectCrossOriginRequests(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !strings.HasPrefix(c.Request().URL.Path, "/api/") {
			return next(c)
		}

		switch c.Request().Header.Get(echo.HeaderSecFetchSite) {
		case "same-origin", "none":
			return next(c)
		case "same-site", "cross-site":
			return echo.NewHTTPError(http.StatusForbidden, "cross-origin requests are not allowed")
		}

		origin := c.Request().Header.Get(echo.HeaderOrigin)
		if origin != "" && !isSameOriginRequest(c, origin) {
			return echo.NewHTTPError(http.StatusForbidden, "cross-origin requests are not allowed")
		}
		return next(c)
	}
}

func isHTTPOrigin(u *url.URL) bool {
	if u == nil || u.User != nil || u.Opaque != "" || u.Hostname() == "" ||
		u.Path != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.RawFragment != "" {
		return false
	}
	return strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")
}

func originPort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}
