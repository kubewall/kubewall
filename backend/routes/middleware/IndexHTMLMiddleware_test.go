package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func TestRenderIndexHTML(t *testing.T) {
	fsys := fstest.MapFS{
		"static/index.html": {Data: []byte(`<html><head><base href="./"><title>kubewall</title></head></html>`)},
	}

	t.Run("root deployment", func(t *testing.T) {
		index, err := RenderIndexHTML(fsys, "static", "")
		assert.NoError(t, err)
		assert.Contains(t, string(index), `<base href="/">`)
	})

	t.Run("subpath deployment", func(t *testing.T) {
		index, err := RenderIndexHTML(fsys, "static", "/kubewall")
		assert.NoError(t, err)
		assert.Contains(t, string(index), `<base href="/kubewall/">`)
	})

	t.Run("missing base element", func(t *testing.T) {
		withoutBase := fstest.MapFS{
			"static/index.html": {Data: []byte(`<html><head></head></html>`)},
		}
		_, err := RenderIndexHTML(withoutBase, "static", "/kubewall")
		assert.Error(t, err)
	})
}

func runIndexMiddleware(t *testing.T, index []byte, method, target string) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	e := echo.New()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	nextCalled := false
	next := func(c *echo.Context) error {
		nextCalled = true
		return c.String(http.StatusOK, "next")
	}

	err := IndexHTMLMiddleware(index)(next)(c)
	assert.NoError(t, err)
	return rec, nextCalled
}

func TestIndexHTMLMiddleware(t *testing.T) {
	index := []byte(`<html><head><base href="/kubewall/"></head><body></body></html>`)

	for _, target := range []string{"/", "/kwconfig", "/default/list", "/index.html"} {
		t.Run("serves "+target, func(t *testing.T) {
			rec, nextCalled := runIndexMiddleware(t, index, http.MethodGet, target)

			assert.False(t, nextCalled)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Header().Get(echo.HeaderContentType), "text/html")
			assert.Contains(t, rec.Body.String(), `<base href="/kubewall/">`)
		})
	}

	t.Run("serves HEAD without a body", func(t *testing.T) {
		rec, nextCalled := runIndexMiddleware(t, index, http.MethodHead, "/kwconfig")

		assert.False(t, nextCalled)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.String())
	})

	for _, target := range []string{"/api/v1/pods", "/healthz", "/assets/app.js", "/favicon.ico"} {
		t.Run("skips "+target, func(t *testing.T) {
			rec, nextCalled := runIndexMiddleware(t, index, http.MethodGet, target)

			assert.True(t, nextCalled)
			assert.Equal(t, "next", rec.Body.String())
		})
	}

	t.Run("skips non-GET methods", func(t *testing.T) {
		rec, nextCalled := runIndexMiddleware(t, index, http.MethodPost, "/");

		assert.True(t, nextCalled)
		assert.Equal(t, "next", rec.Body.String())
	})
}
