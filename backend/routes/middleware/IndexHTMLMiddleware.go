package middleware

import (
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"
)

var baseTagPattern = regexp.MustCompile(`(?i)<base\b[^>]*>`)

// RenderIndexHTML reads index.html and points its <base> element at the
// configured base path, so the relative asset URLs produced by Vite resolve
// below the reverse proxy prefix.
func RenderIndexHTML(staticFiles fs.FS, root, basePath string) ([]byte, error) {
	index, err := fs.ReadFile(staticFiles, path.Join(root, "index.html"))
	if err != nil {
		return nil, fmt.Errorf("read index.html: %w", err)
	}

	href := "/"
	if basePath != "" {
		href = strings.TrimSuffix(basePath, "/") + "/"
	}
	tag := fmt.Sprintf(`<base href="%s">`, html.EscapeString(href))
	if !baseTagPattern.Match(index) {
		return nil, fmt.Errorf("index.html has no <base> element")
	}
	return baseTagPattern.ReplaceAll(index, []byte(tag)), nil
}

// IndexHTMLMiddleware serves the rendered index for client-side routes. Files
// with an extension and API or health endpoints continue through the normal
// handlers; the static middleware is configured without its own HTML5 fallback
// so an unmodified index can never be served.
func IndexHTMLMiddleware(index []byte) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			if req.Method != http.MethodGet && req.Method != http.MethodHead {
				return next(c)
			}

			requestPath := req.URL.Path
			if requestPath == "/healthz" || strings.HasPrefix(requestPath, "/api/") {
				return next(c)
			}
			if requestPath != "/" && requestPath != "/index.html" && path.Ext(requestPath) != "" {
				return next(c)
			}

			res := c.Response()
			res.Header().Set(echo.HeaderCacheControl, "no-cache")
			res.Header().Set(echo.HeaderContentType, "text/html; charset=utf-8")
			if req.Method == http.MethodHead {
				res.Header().Set(echo.HeaderContentLength, strconv.Itoa(len(index)))
				res.WriteHeader(http.StatusOK)
				return nil
			}
			return c.Blob(http.StatusOK, "text/html; charset=utf-8", index)
		}
	}
}
