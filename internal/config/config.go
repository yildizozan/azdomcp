// Package config loads and validates the azdomcp server configuration from
// environment variables, and constructs the HTTP client (including TLS options
// for on-prem certificates).
package config

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// defaultJSONMaxBytes keeps one call within the Helm chart's 128Mi memory limit.
const defaultJSONMaxBytes = 4 << 20

// Config holds all runtime configuration for the Azure DevOps Server MCP server.
type Config struct {
	// ServerURL is the on-prem base URL including scheme/host/port and the
	// "/tfs" virtual directory if present, e.g. https://tfs.company.com:8080/tfs.
	// It excludes the collection segment and never has a trailing slash.
	ServerURL string
	// Collection is the collection segment, e.g. DefaultCollection.
	Collection string
	// PAT is the Personal Access Token used for HTTP Basic auth.
	PAT string

	// APIVersion is the api-version for Core/Build endpoints (Server 2020 -> 6.0).
	APIVersion string
	// ReleaseCoreAPIVersion is the api-version for release definitions/releases list+get.
	ReleaseCoreAPIVersion string
	// ReleaseLogAPIVersion is the api-version for release logs (task logs + aggregate ZIP);
	// these require a preview variant on Server 2020 (6.0-preview.2).
	ReleaseLogAPIVersion string

	// CACertPath optionally points at a PEM CA bundle to trust (for internal CAs).
	CACertPath string
	// TLSInsecure disables TLS verification entirely (escape hatch only).
	TLSInsecure bool

	// Timeout is the per-request HTTP timeout.
	Timeout time.Duration
	// LogMaxBytes caps log *text* returned before truncation.
	LogMaxBytes int
	// JSONMaxBytes caps the JSON read from the server for one tool call.
	JSONMaxBytes int
	// ZipMaxBytes caps the release-logs ZIP download size.
	ZipMaxBytes int64
	// ZipMaxEntries caps the number of entries read from a release-logs ZIP.
	ZipMaxEntries int

	// Transport selects how the server speaks MCP: "stdio" (default) or "http".
	Transport string
	// HTTPAddr is the Streamable HTTP listen address when Transport=="http"
	// (e.g. ":8080" for all interfaces). Default "127.0.0.1:8080".
	HTTPAddr string
	// HTTPPath is the Streamable HTTP endpoint path (default /mcp).
	HTTPPath string
	// HTTPAllowedOrigins lists the browser origins that may call the HTTP
	// endpoint. Requests without an Origin header are always allowed.
	HTTPAllowedOrigins []string
	// HTTPStateless serves without persistent MCP sessions (simpler for curl/tests).
	HTTPStateless bool
}

// Load reads configuration from the environment, applies defaults, and validates
// required values. It returns an error (never logs the PAT) on misconfiguration.
func Load() (*Config, error) {
	c := &Config{
		ServerURL:             strings.TrimRight(os.Getenv("AZDO_SERVER_URL"), "/"),
		Collection:            getenv("AZDO_COLLECTION", "DefaultCollection"),
		PAT:                   os.Getenv("AZDO_PAT"),
		APIVersion:            getenv("AZDO_API_VERSION", "6.0"),
		ReleaseCoreAPIVersion: getenv("AZDO_RELEASE_CORE_API_VERSION", "6.0"),
		ReleaseLogAPIVersion:  getenv("AZDO_RELEASE_LOG_API_VERSION", "6.0-preview.2"),
		CACertPath:            os.Getenv("AZDO_CA_CERT"),
		Transport:             strings.ToLower(getenv("AZDO_TRANSPORT", "stdio")),
		HTTPAddr:              getenv("AZDO_HTTP_ADDR", "127.0.0.1:8080"),
		HTTPPath:              "/" + strings.Trim(getenv("AZDO_HTTP_PATH", "/mcp"), "/"),
		HTTPAllowedOrigins:    getlist("AZDO_HTTP_ALLOWED_ORIGINS"),
	}

	for _, b := range []struct {
		key string
		def bool
		dst *bool
	}{
		{"AZDO_TLS_INSECURE", false, &c.TLSInsecure},
		{"AZDO_HTTP_STATELESS", false, &c.HTTPStateless},
	} {
		v, err := getBool(b.key, b.def)
		if err != nil {
			return nil, err
		}
		*b.dst = v
	}

	var timeoutSecs, zipMaxBytes int
	for _, n := range []struct {
		key string
		def int
		dst *int
	}{
		{"AZDO_TIMEOUT_SECS", 60, &timeoutSecs},
		{"AZDO_LOG_MAX_BYTES", 256 * 1024, &c.LogMaxBytes},
		{"AZDO_JSON_MAX_BYTES", defaultJSONMaxBytes, &c.JSONMaxBytes},
		{"AZDO_ZIP_MAX_BYTES", 25 * 1024 * 1024, &zipMaxBytes},
		{"AZDO_ZIP_MAX_ENTRIES", 500, &c.ZipMaxEntries},
	} {
		v, err := getPositiveInt(n.key, n.def)
		if err != nil {
			return nil, err
		}
		*n.dst = v
	}
	c.Timeout = time.Duration(timeoutSecs) * time.Second
	c.ZipMaxBytes = int64(zipMaxBytes)

	if c.ServerURL == "" {
		return nil, fmt.Errorf("AZDO_SERVER_URL is required (e.g. https://tfs.company.com:8080/tfs)")
	}
	u, err := url.Parse(c.ServerURL)
	if err != nil || !u.IsAbs() || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("AZDO_SERVER_URL must be an absolute http(s) URL, got %q", c.ServerURL)
	}
	if c.PAT == "" {
		return nil, fmt.Errorf("AZDO_PAT is required")
	}
	if c.Collection == "" {
		return nil, fmt.Errorf("AZDO_COLLECTION must not be empty")
	}
	if c.Transport != "stdio" && c.Transport != "http" {
		return nil, fmt.Errorf("AZDO_TRANSPORT must be \"stdio\" or \"http\", got %q", c.Transport)
	}
	return c, nil
}

// NewHTTPClient builds an *http.Client honoring the TLS options. With a public CA
// and no overrides, the default system roots are used. AZDO_TLS_INSECURE wins over
// AZDO_CA_CERT (and the caller is expected to warn on stderr when it is enabled).
func NewHTTPClient(insecure bool, caCertPath string, timeout time.Duration) (*http.Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	switch {
	case insecure:
		tlsCfg.InsecureSkipVerify = true
	case caCertPath != "":
		pem, err := os.ReadFile(caCertPath)
		if err != nil {
			return nil, fmt.Errorf("read CA cert %q: %w", caCertPath, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no valid certificates found in %q", caCertPath)
		}
		tlsCfg.RootCAs = pool
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = tlsCfg
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// getPositiveInt reads an integer setting. A set but unusable value is an error,
// so a typo cannot silently fall back to the default.
func getPositiveInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, v)
	}
	return n, nil
}

// getlist reads a comma-separated list of origins.
func getlist(key string) []string {
	var out []string
	for _, v := range strings.Split(os.Getenv(key), ",") {
		if v = strings.TrimRight(strings.TrimSpace(v), "/"); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// getBool reads a boolean setting. A set but unusable value is an error,
// so a typo cannot silently fall back to the default.
func getBool(key string, def bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean (true/false), got %q", key, v)
	}
	return b, nil
}
