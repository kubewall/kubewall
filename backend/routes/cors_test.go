package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func newCORSProbe(t *testing.T) *echo.Echo {
	t.Helper()

	e := echo.New()
	setCORSConfig(e)
	e.GET("/api/v1/secrets", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"value": "synthetic"})
	})
	return e
}

func newCORSWriteProbe(t *testing.T) (*echo.Echo, *bool) {
	t.Helper()

	e := newCORSProbe(t)
	called := false
	e.POST("/api/v1/app/apply", func(c *echo.Context) error {
		called = true
		return c.NoContent(http.StatusOK)
	})
	return e, &called
}

func TestSetCORSConfigAllowsSameOriginRequests(t *testing.T) {
	tests := []struct {
		name   string
		target string
		origin string
	}{
		{
			name:   "explicit port",
			target: "http://kubewall.local:7080/api/v1/secrets",
			origin: "http://kubewall.local:7080",
		},
		{
			name:   "implicit http port",
			target: "http://kubewall.local/api/v1/secrets",
			origin: "http://kubewall.local:80",
		},
		{
			name:   "implicit https port and case-insensitive host",
			target: "https://kubewall.local/api/v1/secrets",
			origin: "https://KUBEWALL.LOCAL:443",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newCORSProbe(t)
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			req.Header.Set(echo.HeaderOrigin, tt.origin)
			rec := httptest.NewRecorder()

			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tt.origin, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
			assert.Equal(t, "true", rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
		})
	}
}

func TestSetCORSConfigAllowsSameOriginBehindTrustedTLSProxy(t *testing.T) {
	e := newCORSProbe(t)
	req := httptest.NewRequest(http.MethodGet, "http://kubewall.local/api/v1/secrets", nil)
	req.RemoteAddr = "127.0.0.1:43210"
	req.Header.Set(echo.HeaderXForwardedProto, "https")
	req.Header.Set(echo.HeaderOrigin, "https://kubewall.local")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "https://kubewall.local", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	assert.Equal(t, "true", rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
}

func TestSetCORSConfigRejectsCrossOriginRequests(t *testing.T) {
	tests := []struct {
		name   string
		origin string
	}{
		{name: "different host", origin: "https://attacker.example"},
		{name: "host suffix", origin: "http://kubewall.local.attacker.example:7080"},
		{name: "different port", origin: "http://kubewall.local:7081"},
		{name: "different scheme", origin: "https://kubewall.local:7080"},
		{name: "malformed port", origin: "http://kubewall.local:invalid"},
		{name: "origin with path", origin: "http://kubewall.local:7080/path"},
		{name: "origin with userinfo", origin: "http://user@kubewall.local:7080"},
		{name: "null origin", origin: "null"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newCORSProbe(t)
			req := httptest.NewRequest(http.MethodGet, "http://kubewall.local:7080/api/v1/secrets", nil)
			req.Header.Set(echo.HeaderOrigin, tt.origin)
			rec := httptest.NewRecorder()

			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
			assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
		})
	}
}

func TestSetCORSConfigRejectsCrossOriginPreflight(t *testing.T) {
	e := newCORSProbe(t)
	req := httptest.NewRequest(http.MethodOptions, "http://kubewall.local:7080/api/v1/secrets", nil)
	req.Header.Set(echo.HeaderOrigin, "https://attacker.example")
	req.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodDelete)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowMethods))
}

func TestRejectCrossOriginRequestsBlocksMultipartWrite(t *testing.T) {
	tests := []struct {
		name string
		site string
	}{
		{name: "cross-site form", site: "cross-site"},
		{name: "same-site subdomain", site: "same-site"},
		{name: "legacy browser without fetch metadata", site: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, called := newCORSWriteProbe(t)
			body := strings.NewReader("--boundary\r\nContent-Disposition: form-data; name=\"yaml\"\r\n\r\napiVersion: v1\r\nkind: ConfigMap\r\n--boundary--\r\n")
			req := httptest.NewRequest(http.MethodPost, "http://kubewall.local:7080/api/v1/app/apply", body)
			req.Header.Set(echo.HeaderContentType, "multipart/form-data; boundary=boundary")
			req.Header.Set(echo.HeaderOrigin, "https://attacker.example")
			if tt.site != "" {
				req.Header.Set(echo.HeaderSecFetchSite, tt.site)
			}
			rec := httptest.NewRecorder()

			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.False(t, *called)
			assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
			assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
		})
	}
}

func TestRejectCrossOriginRequestsBlocksCrossSiteNavigation(t *testing.T) {
	e := newCORSProbe(t)
	req := httptest.NewRequest(http.MethodGet, "http://kubewall.local:7080/api/v1/app/config/reload", nil)
	req.Header.Set(echo.HeaderSecFetchSite, "cross-site")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRejectCrossOriginRequestsAllowsCrossSiteNavigationToUI(t *testing.T) {
	e := echo.New()
	setCORSConfig(e)
	e.GET("/", func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "http://kubewall.local:7080/", nil)
	req.Header.Set(echo.HeaderSecFetchSite, "cross-site")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRejectCrossOriginRequestsAllowsSameOriginWrite(t *testing.T) {
	e, called := newCORSWriteProbe(t)
	body := strings.NewReader("--boundary\r\nContent-Disposition: form-data; name=\"yaml\"\r\n\r\napiVersion: v1\r\n--boundary--\r\n")
	req := httptest.NewRequest(http.MethodPost, "https://kubewall.local:7080/api/v1/app/apply", body)
	req.Header.Set(echo.HeaderContentType, "multipart/form-data; boundary=boundary")
	req.Header.Set(echo.HeaderOrigin, "https://kubewall.local:7080")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, *called)
	assert.Equal(t, "https://kubewall.local:7080", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	assert.Equal(t, "true", rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
}

func TestRejectCrossOriginRequestsAllowsSameOriginBehindHostRewritingProxy(t *testing.T) {
	e, called := newCORSWriteProbe(t)
	body := strings.NewReader("--boundary\r\nContent-Disposition: form-data; name=\"yaml\"\r\n\r\napiVersion: v1\r\n--boundary--\r\n")
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7080/api/v1/app/apply", body)
	req.Header.Set(echo.HeaderContentType, "multipart/form-data; boundary=boundary")
	req.Header.Set(echo.HeaderOrigin, "https://kubewall.example")
	req.Header.Set(echo.HeaderSecFetchSite, "same-origin")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, *called)
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
}
