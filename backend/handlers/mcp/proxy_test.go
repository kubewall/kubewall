package mcp

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func runProxyRequest(t *testing.T, proxy *Proxy, method, remotePath, requestQuery, body string, headers map[string]string) (*httptest.ResponseRecorder, error) {
	t.Helper()

	e := echo.New()
	target := "/proxy/remote"
	if requestQuery != "" {
		target += "?" + requestQuery
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMETextPlain)
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "*", Value: remotePath}})

	err := proxy.Handle(c)
	return rec, err
}

func TestProxyHandler(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/success":
			w.Header().Set("X-Test-Header", "test-value")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("mock response"))
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
		case "/query":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(r.URL.RawQuery))
		case "/check-auth":
			authHeader := r.Header.Get("Authorization")
			if authHeader == "Bearer test-api-key-123" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("authorized"))
			} else {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("unauthorized"))
			}
		case "/check-anthropic-auth":
			apiKey := r.Header.Get("x-api-key")
			if apiKey == "test-api-key-123" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("anthropic-authorized"))
			} else {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("unauthorized"))
			}
		case "/check-azure-auth":
			apiKey := r.Header.Get("api-key")
			if apiKey == "test-api-key-123" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("azure-authorized"))
			} else {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("unauthorized"))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		}
	}))
	defer mockServer.Close()

	tests := []struct {
		name           string
		remotePath     string
		requestQuery   string
		method         string
		body           string
		headers        map[string]string
		wantStatusCode int
		wantBody       string
	}{
		{
			name:           "missing remote URL",
			remotePath:     "",
			method:         http.MethodGet,
			wantStatusCode: http.StatusBadRequest,
			wantBody:       "Missing remote URL",
		},
		{
			name:           "invalid remote URL",
			remotePath:     "http://[::1]:namedport", // invalid
			method:         http.MethodGet,
			wantStatusCode: http.StatusBadRequest,
			wantBody:       "Invalid remote URL",
		},
		{
			name:           "unsupported remote URL scheme",
			remotePath:     "ftp://example.com/file",
			method:         http.MethodGet,
			wantStatusCode: http.StatusBadRequest,
			wantBody:       "Invalid remote URL",
		},
		{
			name:           "successful proxy request",
			remotePath:     mockServer.URL + "/success",
			method:         http.MethodGet,
			wantStatusCode: http.StatusOK,
			wantBody:       "mock response",
		},
		{
			name:           "POST with body echo",
			remotePath:     mockServer.URL + "/echo",
			method:         http.MethodPost,
			body:           "hello world",
			wantStatusCode: http.StatusOK,
			wantBody:       "hello world",
		},
		{
			name:           "not found from remote server",
			remotePath:     mockServer.URL + "/does-not-exist",
			method:         http.MethodGet,
			wantStatusCode: http.StatusNotFound,
			wantBody:       "not found",
		},
		{
			name:           "provider query params are forwarded once",
			remotePath:     mockServer.URL + "/query",
			requestQuery:   "api-version=2024-10-21&cluster=prod&config=default",
			method:         http.MethodGet,
			wantStatusCode: http.StatusOK,
			wantBody:       "api-version=2024-10-21",
		},
		{
			name:           "internal params are dropped and duplicate provider params are not added",
			remotePath:     mockServer.URL + "/query?api-version=2024-10-21",
			requestQuery:   "cluster=prod&config=default&api-version=2024-10-21",
			method:         http.MethodGet,
			wantStatusCode: http.StatusOK,
			wantBody:       "api-version=2024-10-21",
		},
		{
			name:       "X-KW-AI-API-Key header converted to Authorization Bearer",
			remotePath: mockServer.URL + "/check-auth",
			method:     http.MethodGet,
			headers: map[string]string{
				"X-KW-AI-API-Key": "test-api-key-123",
			},
			wantStatusCode: http.StatusOK,
			wantBody:       "authorized",
		},
		{
			name:       "existing Authorization header preserved when no X-KW-AI-API-Key",
			remotePath: mockServer.URL + "/check-auth",
			method:     http.MethodGet,
			headers: map[string]string{
				"Authorization": "Bearer test-api-key-123",
			},
			wantStatusCode: http.StatusOK,
			wantBody:       "authorized",
		},
		{
			name:       "Anthropic provider uses x-api-key header",
			remotePath: mockServer.URL + "/check-anthropic-auth",
			method:     http.MethodGet,
			headers: map[string]string{
				"X-KW-AI-API-Key":  "test-api-key-123",
				"X-KW-AI-Provider": "anthropic",
			},
			wantStatusCode: http.StatusOK,
			wantBody:       "anthropic-authorized",
		},
		{
			name:       "Azure provider uses api-key header",
			remotePath: mockServer.URL + "/check-azure-auth",
			method:     http.MethodGet,
			headers: map[string]string{
				"X-KW-AI-API-Key":  "test-api-key-123",
				"X-KW-AI-Provider": "azure",
			},
			wantStatusCode: http.StatusOK,
			wantBody:       "azure-authorized",
		},
		{
			name:       "OpenAI provider uses Bearer auth (default)",
			remotePath: mockServer.URL + "/check-auth",
			method:     http.MethodGet,
			headers: map[string]string{
				"X-KW-AI-API-Key":  "test-api-key-123",
				"X-KW-AI-Provider": "openai",
			},
			wantStatusCode: http.StatusOK,
			wantBody:       "authorized",
		},
	}

	proxy := NewProxy(nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, err := runProxyRequest(t, proxy, tt.method, tt.remotePath, tt.requestQuery, tt.body, tt.headers)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantStatusCode, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.wantBody)
		})
	}
}

func TestProxyVerifiesUpstreamTLS(t *testing.T) {
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secure"))
	}))
	defer tlsServer.Close()

	t.Run("rejects a self-signed certificate with the default client", func(t *testing.T) {
		rec, err := runProxyRequest(t, NewProxy(nil), http.MethodGet, tlsServer.URL+"/", "", "", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("trusts a certificate from the configured root pool", func(t *testing.T) {
		roots := x509.NewCertPool()
		roots.AddCert(tlsServer.Certificate())
		client := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					RootCAs:    roots,
					MinVersion: tls.VersionTLS12,
				},
			},
		}

		rec, err := runProxyRequest(t, NewProxy(client), http.MethodGet, tlsServer.URL+"/", "", "", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "secure", rec.Body.String())
	})
}

func TestNewProxyFromEnvCustomCA(t *testing.T) {
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("trusted"))
	}))
	defer tlsServer.Close()

	caFile := filepath.Join(t.TempDir(), "ca.pem")
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tlsServer.Certificate().Raw})
	assert.NoError(t, os.WriteFile(caFile, caPEM, 0600))

	t.Setenv(caFileEnv, caFile)
	proxy, err := NewProxyFromEnv()
	assert.NoError(t, err)
	assert.NotNil(t, proxy)

	rec, err := runProxyRequest(t, proxy, http.MethodGet, tlsServer.URL+"/", "", "", nil)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "trusted", rec.Body.String())
}

func TestNewProxyFromEnvClientCertificate(t *testing.T) {
	tlsServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("mTLS"))
	}))
	tlsServer.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	tlsServer.StartTLS()
	defer tlsServer.Close()

	dir := t.TempDir()
	caFile := filepath.Join(dir, "ca.pem")
	certFile := filepath.Join(dir, "client.pem")
	keyFile := filepath.Join(dir, "client-key.pem")

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tlsServer.Certificate().Raw})
	keyDER, err := x509.MarshalPKCS8PrivateKey(tlsServer.TLS.Certificates[0].PrivateKey)
	assert.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	assert.NoError(t, os.WriteFile(caFile, certPEM, 0600))
	assert.NoError(t, os.WriteFile(certFile, certPEM, 0600))
	assert.NoError(t, os.WriteFile(keyFile, keyPEM, 0600))

	t.Setenv(caFileEnv, caFile)
	t.Setenv(clientCertFileEnv, certFile)
	t.Setenv(clientKeyFileEnv, keyFile)

	proxy, err := NewProxyFromEnv()
	assert.NoError(t, err)

	rec, err := runProxyRequest(t, proxy, http.MethodGet, tlsServer.URL+"/", "", "", nil)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "mTLS", rec.Body.String())
}

func TestNewProxyFromEnvRejectsInvalidTLSConfig(t *testing.T) {
	dir := t.TempDir()
	invalidFile := filepath.Join(dir, "invalid.pem")
	assert.NoError(t, os.WriteFile(invalidFile, []byte("not a PEM certificate"), 0600))

	t.Run("client certificate requires a key", func(t *testing.T) {
		t.Setenv(caFileEnv, "")
		t.Setenv(clientCertFileEnv, invalidFile)
		t.Setenv(clientKeyFileEnv, "")

		_, err := NewProxyFromEnv()
		assert.Error(t, err)
	})

	t.Run("invalid CA bundle", func(t *testing.T) {
		t.Setenv(caFileEnv, invalidFile)
		t.Setenv(clientCertFileEnv, "")
		t.Setenv(clientKeyFileEnv, "")

		_, err := NewProxyFromEnv()
		assert.Error(t, err)
	})

	t.Run("invalid client certificate pair", func(t *testing.T) {
		t.Setenv(caFileEnv, "")
		t.Setenv(clientCertFileEnv, invalidFile)
		t.Setenv(clientKeyFileEnv, invalidFile)

		_, err := NewProxyFromEnv()
		assert.Error(t, err)
	})
}
