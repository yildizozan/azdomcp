package config

import (
	"crypto/tls"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLoadRequiresServerURLAndPAT(t *testing.T) {
	t.Setenv("AZDO_SERVER_URL", "")
	t.Setenv("AZDO_PAT", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when AZDO_SERVER_URL is missing")
	}

	t.Setenv("AZDO_SERVER_URL", "not-a-url")
	t.Setenv("AZDO_PAT", "p")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for non-absolute URL")
	}

	t.Setenv("AZDO_SERVER_URL", "https://tfs.local/tfs")
	t.Setenv("AZDO_PAT", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when AZDO_PAT is missing")
	}
}

func TestLoadDefaultsAndTrim(t *testing.T) {
	t.Setenv("AZDO_SERVER_URL", "https://tfs.local/tfs/")
	t.Setenv("AZDO_PAT", "tok")
	// ensure no stray overrides from the environment
	t.Setenv("AZDO_COLLECTION", "")
	t.Setenv("AZDO_API_VERSION", "")
	t.Setenv("AZDO_RELEASE_CORE_API_VERSION", "")
	t.Setenv("AZDO_RELEASE_LOG_API_VERSION", "")
	t.Setenv("AZDO_HTTP_ADDR", "")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ServerURL != "https://tfs.local/tfs" {
		t.Errorf("ServerURL = %q, want trailing slash trimmed", c.ServerURL)
	}
	if c.Collection != "DefaultCollection" {
		t.Errorf("Collection default = %q", c.Collection)
	}
	if c.APIVersion != "6.0" {
		t.Errorf("APIVersion default = %q", c.APIVersion)
	}
	if c.ReleaseCoreAPIVersion != "6.0" || c.ReleaseLogAPIVersion != "6.0-preview.2" {
		t.Errorf("release api-version defaults = %q / %q", c.ReleaseCoreAPIVersion, c.ReleaseLogAPIVersion)
	}
	if c.Timeout != 60*time.Second {
		t.Errorf("Timeout default = %v", c.Timeout)
	}
	if c.HTTPAddr != "127.0.0.1:8080" {
		t.Errorf("HTTPAddr default = %q, want loopback only", c.HTTPAddr)
	}
	if c.LogMaxBytes != 256*1024 {
		t.Errorf("LogMaxBytes default = %d", c.LogMaxBytes)
	}
}

func TestNewHTTPClientInsecure(t *testing.T) {
	client, err := NewHTTPClient(true, "", 30*time.Second)
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T", client.Transport)
	}
	if tr.TLSClientConfig == nil || !tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("expected InsecureSkipVerify=true")
	}
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatal("expected MinVersion TLS 1.2")
	}
	if tr.Proxy == nil || !tr.ForceAttemptHTTP2 || tr.IdleConnTimeout == 0 || tr.TLSHandshakeTimeout == 0 {
		t.Fatalf("expected DefaultTransport settings to be preserved: Proxy=%v ForceAttemptHTTP2=%v IdleConnTimeout=%v TLSHandshakeTimeout=%v",
			tr.Proxy != nil, tr.ForceAttemptHTTP2, tr.IdleConnTimeout, tr.TLSHandshakeTimeout)
	}
}

func TestNewHTTPClientBadCACert(t *testing.T) {
	if _, err := NewHTTPClient(false, "/no/such/ca.pem", 30*time.Second); err == nil {
		t.Fatal("expected error for missing CA cert file")
	}
}

func TestLoadRejectsBadNumbers(t *testing.T) {
	t.Setenv("AZDO_SERVER_URL", "https://tfs.local/tfs")
	t.Setenv("AZDO_PAT", "tok")
	for _, key := range []string{"AZDO_TIMEOUT_SECS", "AZDO_LOG_MAX_BYTES", "AZDO_JSON_MAX_BYTES", "AZDO_ZIP_MAX_BYTES", "AZDO_ZIP_MAX_ENTRIES"} {
		for _, v := range []string{"-5", "0", "1.048576e+06", "abc"} {
			t.Run(key+"="+v, func(t *testing.T) {
				t.Setenv(key, v)
				if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
					t.Errorf("err = %v, want an error naming %s", err, key)
				}
			})
		}
	}
}

func TestLoadRejectsBadBooleans(t *testing.T) {
	t.Setenv("AZDO_SERVER_URL", "https://tfs.local/tfs")
	t.Setenv("AZDO_PAT", "tok")
	for _, key := range []string{"AZDO_TLS_INSECURE", "AZDO_HTTP_STATELESS"} {
		for _, v := range []string{"yes", "no", "tru"} {
			t.Run(key+"="+v, func(t *testing.T) {
				t.Setenv(key, v)
				if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
					t.Errorf("err = %v, want an error naming %s", err, key)
				}
			})
		}
	}
}

func TestLoadAllowedOrigins(t *testing.T) {
	t.Setenv("AZDO_SERVER_URL", "https://tfs.local/tfs")
	t.Setenv("AZDO_PAT", "tok")
	t.Setenv("AZDO_HTTP_ALLOWED_ORIGINS", " https://a.example/, ,http://localhost:3000")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://a.example", "http://localhost:3000"}; !slices.Equal(c.HTTPAllowedOrigins, want) {
		t.Errorf("HTTPAllowedOrigins = %q, want %q", c.HTTPAllowedOrigins, want)
	}
}

// ServeMux panics on a path without a leading slash.
func TestLoadNormalizesHTTPPath(t *testing.T) {
	t.Setenv("AZDO_SERVER_URL", "https://tfs.local/tfs")
	t.Setenv("AZDO_PAT", "tok")
	for in, want := range map[string]string{"": "/mcp", "mcp": "/mcp", "/mcp/": "/mcp", "/a/b": "/a/b", "/": "/"} {
		t.Setenv("AZDO_HTTP_PATH", in)
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.HTTPPath != want {
			t.Errorf("HTTPPath(%q) = %q, want %q", in, c.HTTPPath, want)
		}
	}
}
