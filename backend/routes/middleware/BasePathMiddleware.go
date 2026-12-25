package middleware

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// BasePathMiddleware mounts the existing router under a path prefix. Requests
// below the prefix continue with it stripped, so routes and static handlers do
// not need to know about the deployment subpath. The health endpoint stays
// available at the server root so existing probes keep working.
func BasePathMiddleware(basePath string) echo.MiddlewareFunc {
	prefix := strings.TrimSuffix(basePath, "/")
	if prefix == "" {
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return next
		}
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			requestPath := req.URL.Path

			if requestPath == "/healthz" {
				return next(c)
			}

			switch {
			case requestPath == prefix:
				rewriteBasePath(req, "/")
				return next(c)
			case strings.HasPrefix(requestPath, prefix+"/"):
				rewriteBasePath(req, strings.TrimPrefix(requestPath, prefix))
				return next(c)
			}

			if requestPath == "/" && (req.Method == http.MethodGet || req.Method == http.MethodHead) {
				target := prefix + "/"
				if req.URL.RawQuery != "" {
					target += "?" + req.URL.RawQuery
				}
				return c.Redirect(http.StatusTemporaryRedirect, target)
			}

			return echo.ErrNotFound
		}
	}
}

func rewriteBasePath(req *http.Request, path string) {
	req.URL.Path = path
	// RawPath is only valid for the original escaped path. Dropping it makes
	// net/http encode the rewritten path on demand and keeps RequestURI in sync.
	req.URL.RawPath = ""
	req.RequestURI = req.URL.RequestURI()
}
