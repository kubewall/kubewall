package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func runBasePathMiddleware(t *testing.T, basePath, method, target string) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	e := echo.New()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	nextCalled := false
	next := func(c *echo.Context) error {
		nextCalled = true
		return c.String(http.StatusOK, c.Request().URL.RequestURI())
	}

	err := BasePathMiddleware(basePath)(next)(c)
	if err != nil {
		e.HTTPErrorHandler(c, err)
	}
	return rec, nextCalled
}

func TestBasePathMiddlewarePassesThroughWhenUnset(t *testing.T) {
	rec, nextCalled := runBasePathMiddleware(t, "", http.MethodGet, "/api/v1/pods")

	assert.True(t, nextCalled)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/v1/pods", rec.Body.String())
}

func TestBasePathMiddlewareStripsPrefix(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		expected   string
	}{
		{name: "entry point without trailing slash", target: "/kubewall", expected: "/"},
		{name: "api route", target: "/kubewall/api/v1/pods?config=default", expected: "/api/v1/pods?config=default"},
		{name: "static asset", target: "/kubewall/assets/app.js", expected: "/assets/app.js"},
		{name: "health below prefix", target: "/kubewall/healthz", expected: "/healthz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, nextCalled := runBasePathMiddleware(t, "/kubewall", http.MethodGet, tt.target)

			assert.True(t, nextCalled)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tt.expected, rec.Body.String())
		})
	}
}

func TestBasePathMiddlewareAllowsRootHealth(t *testing.T) {
	rec, nextCalled := runBasePathMiddleware(t, "/kubewall", http.MethodGet, "/healthz")

	assert.True(t, nextCalled)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/healthz", rec.Body.String())
}

func TestBasePathMiddlewareRedirectsRoot(t *testing.T) {
	rec, nextCalled := runBasePathMiddleware(t, "/kubewall", http.MethodGet, "/?cluster=prod")

	assert.False(t, nextCalled)
	assert.Equal(t, http.StatusTemporaryRedirect, rec.Code)
	assert.Equal(t, "/kubewall/?cluster=prod", rec.Header().Get(echo.HeaderLocation))
}

func TestBasePathMiddlewareRejectsPathsOutsidePrefix(t *testing.T) {
	for _, target := range []string{"/api/v1/pods", "/kubewallish", "/assets/app.js"} {
		t.Run(target, func(t *testing.T) {
			rec, nextCalled := runBasePathMiddleware(t, "/kubewall", http.MethodGet, target)

			assert.False(t, nextCalled)
			assert.Equal(t, http.StatusNotFound, rec.Code)
		})
	}
}
