package mcp

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/log"
	"github.com/labstack/echo/v5"
)

const (
	proxyTimeout      = 30 * time.Second
	apiKeyHeader      = "X-KW-AI-API-Key"
	providerHeader    = "X-KW-AI-Provider"
	caFileEnv         = "KUBEWALL_AI_CA_FILE"
	clientCertFileEnv = "KUBEWALL_AI_CLIENT_CERT_FILE"
	clientKeyFileEnv  = "KUBEWALL_AI_CLIENT_KEY_FILE"
)

// Proxy forwards kwAI provider requests through the backend for browsers or
// networks where direct provider requests are blocked. One http.Client is
// shared by all requests so connections and TLS sessions are reused.
type Proxy struct {
	client *http.Client
}

type proxyTLSConfig struct {
	caFile         string
	clientCertFile string
	clientKeyFile  string
}

// NewProxy creates a proxy with the given HTTP client. When client is nil, the
// standard library client and its system-root TLS configuration are used.
func NewProxy(client *http.Client) *Proxy {
	if client == nil {
		client = &http.Client{Timeout: proxyTimeout}
	}
	return &Proxy{client: client}
}

// NewProxyFromEnv builds the default AI proxy. TLS is configured with the
// standard system roots unless KUBEWALL_AI_CA_FILE adds a private CA bundle.
// KUBEWALL_AI_CLIENT_CERT_FILE and KUBEWALL_AI_CLIENT_KEY_FILE enable mTLS and
// must be set together.
func NewProxyFromEnv() (*Proxy, error) {
	cfg := proxyTLSConfig{
		caFile:         strings.TrimSpace(os.Getenv(caFileEnv)),
		clientCertFile: strings.TrimSpace(os.Getenv(clientCertFileEnv)),
		clientKeyFile:  strings.TrimSpace(os.Getenv(clientKeyFileEnv)),
	}
	if cfg.caFile == "" && cfg.clientCertFile == "" && cfg.clientKeyFile == "" {
		return NewProxy(nil), nil
	}

	client, err := newProxyHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	return NewProxy(client), nil
}

func newProxyHTTPClient(cfg proxyTLSConfig) (*http.Client, error) {
	if (cfg.clientCertFile == "") != (cfg.clientKeyFile == "") {
		return nil, fmt.Errorf("%s and %s must both be set", clientCertFileEnv, clientKeyFileEnv)
	}

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	if cfg.caFile != "" {
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		caPEM, err := os.ReadFile(cfg.caFile)
		if err != nil {
			return nil, fmt.Errorf("read AI proxy CA file: %w", err)
		}
		if !roots.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("parse AI proxy CA file %q: no PEM certificates found", cfg.caFile)
		}
		tlsConfig.RootCAs = roots
	}

	if cfg.clientCertFile != "" {
		certificate, err := tls.LoadX509KeyPair(cfg.clientCertFile, cfg.clientKeyFile)
		if err != nil {
			return nil, fmt.Errorf("load AI proxy client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{certificate}
	}

	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("default HTTP transport has unexpected type")
	}
	transport := baseTransport.Clone()
	transport.TLSClientConfig = tlsConfig

	return &http.Client{
		Transport: transport,
		Timeout:   proxyTimeout,
	}, nil
}

// Handle implements the Echo handler for /api/v1/mcp/proxy/*.
func (p *Proxy) Handle(c *echo.Context) error {
	remoteURLPart := c.Param("*")
	if remoteURLPart == "" {
		return c.String(http.StatusBadRequest, "Missing remote URL in path. Example: /proxy/https://api.example.com/data")
	}

	targetURL, err := parseRemoteURL(remoteURLPart, c.QueryParams())
	if err != nil {
		log.Error("Error parsing remote URL", "err", err)
		return c.String(http.StatusBadRequest, "Invalid remote URL provided.")
	}

	var reqBody io.Reader
	if c.Request().Body != nil {
		bodyBytes, err := io.ReadAll(c.Request().Body)
		if err != nil {
			log.Error("Error reading request body", "err", err)
			return c.String(http.StatusInternalServerError, "Failed to read request body.")
		}
		reqBody = bytes.NewReader(bodyBytes)
	}

	proxyReq, err := http.NewRequestWithContext(c.Request().Context(), c.Request().Method, targetURL.String(), reqBody)
	if err != nil {
		log.Error("Error creating proxy request", "err", err)
		return c.String(http.StatusInternalServerError, "Failed to create proxy request.")
	}

	apiKey := c.Request().Header.Get(apiKeyHeader)
	provider := strings.ToLower(c.Request().Header.Get(providerHeader))

	for name, values := range c.Request().Header {
		if isHopByHopHeader(name) ||
			strings.EqualFold(name, apiKeyHeader) ||
			strings.EqualFold(name, providerHeader) {
			continue
		}
		for _, value := range values {
			proxyReq.Header.Add(name, value)
		}
	}

	if apiKey != "" {
		setProviderAuthHeader(proxyReq, provider, apiKey)
	}

	proxyReq.Host = targetURL.Host

	resp, err := p.client.Do(proxyReq)
	if err != nil {
		log.Error("Error sending request to remote server", "url", targetURL.String(), "err", err)
		return c.String(http.StatusBadGateway, err.Error())
	}
	defer resp.Body.Close()

	for name, values := range resp.Header {
		if isHopByHopHeader(name) {
			continue
		}
		for _, value := range values {
			c.Response().Header().Add(name, value)
		}
	}

	c.Response().WriteHeader(resp.StatusCode)

	_, err = io.Copy(c.Response(), resp.Body)
	if err != nil {
		log.Error("Error copying response body", "err", err)
		return c.String(http.StatusInternalServerError, err.Error())
	}

	return nil
}

func parseRemoteURL(raw string, incoming url.Values) (*url.URL, error) {
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		decoded = raw
	}

	targetURL, err := url.Parse(decoded)
	if err != nil {
		return nil, err
	}
	if targetURL.Host == "" || (targetURL.Scheme != "http" && targetURL.Scheme != "https") {
		return nil, errors.New("remote URL must be an absolute HTTP(S) URL")
	}

	mergeProviderQuery(targetURL, incoming)
	return targetURL, nil
}

// mergeProviderQuery adds provider-specific query parameters from the incoming
// request, such as Azure's api-version, to the encoded remote URL. Kubewall's
// own cluster/config parameters stay internal, and an identical value already
// present on the remote URL is not added twice.
func mergeProviderQuery(targetURL *url.URL, incoming url.Values) {
	if len(incoming) == 0 {
		return
	}

	query := targetURL.Query()
	for key, values := range incoming {
		if key == "cluster" || key == "config" {
			continue
		}
		for _, value := range values {
			if !slices.Contains(query[key], value) {
				query.Add(key, value)
			}
		}
	}
	targetURL.RawQuery = query.Encode()
}

// isHopByHopHeader checks if a header is a hop-by-hop header.
// These headers are meaningful only for a single transport-level connection.
// They should not be retransmitted by proxies.
// Based on RFC 2616, section 13.5.1
func isHopByHopHeader(header string) bool {
	switch http.CanonicalHeaderKey(header) {
	case "Connection",
		"Keep-Alive",
		"Proxy-Authenticate",
		"Proxy-Authorization",
		"Te", // except when used with "trailers"
		"Trailers",
		"Transfer-Encoding",
		"Upgrade":
		return true
	default:
		return false
	}
}

// setProviderAuthHeader sets the appropriate authentication header based on the AI provider.
// Most providers use the standard "Authorization: Bearer <key>" pattern.
// Exceptions:
//   - anthropic: uses "x-api-key: <key>"
//   - azure: uses "api-key: <key>"
func setProviderAuthHeader(req *http.Request, provider, apiKey string) {
	switch provider {
	case "anthropic":
		req.Header.Set("x-api-key", apiKey)
	case "azure":
		req.Header.Set("api-key", apiKey)
	default:
		// Standard Bearer token auth used by: openai, xai, groq, deepinfra,
		// mistral, togetherai, cohere, fireworks, deepseek, cerebras,
		// openrouter, ollama, lmstudio, and others.
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", apiKey))
	}
}
