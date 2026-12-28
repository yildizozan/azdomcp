// Package azdo is a thin REST client for Azure DevOps Server (on-premises / TFS).
// It knows nothing about MCP: it builds collection/project URLs, attaches PAT
// Basic auth, injects the per-operation api-version, and returns decoded JSON,
// log text, or a bounded ZIP manifest. The tools package adapts it to MCP.
package azdo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"azdomcp/internal/config"
)

// Client talks to a single Azure DevOps Server collection over REST.
type Client struct {
	baseURL               string // e.g. https://tfs.company.com:8080/tfs (no trailing slash)
	collection            string // e.g. DefaultCollection
	pat                   string
	apiVersion            string // Core/Build, e.g. 6.0
	releaseCoreAPIVersion string // release definitions/releases list+get, e.g. 6.0
	releaseLogAPIVersion  string // release logs (task + aggregate zip), e.g. 6.0-preview.2

	logMaxBytes   int
	jsonMaxBytes  int
	zipMaxBytes   int64
	zipMaxEntries int

	httpClient *http.Client
}

// NewClient builds a Client from validated config and a prepared http.Client.
func NewClient(cfg *config.Config, httpClient *http.Client) *Client {
	c := &Client{
		baseURL:               cfg.ServerURL,
		collection:            cfg.Collection,
		pat:                   cfg.PAT,
		apiVersion:            cfg.APIVersion,
		releaseCoreAPIVersion: cfg.ReleaseCoreAPIVersion,
		releaseLogAPIVersion:  cfg.ReleaseLogAPIVersion,
		logMaxBytes:           cfg.LogMaxBytes,
		jsonMaxBytes:          cfg.JSONMaxBytes,
		zipMaxBytes:           cfg.ZipMaxBytes,
		zipMaxEntries:         cfg.ZipMaxEntries,
	}
	// Copy, so the caller's client keeps its own redirect policy.
	hc := *httpClient
	hc.CheckRedirect = c.checkRedirect
	c.httpClient = &hc
	return c
}

// checkRedirect keeps the PAT on the configured server. net/http would forward
// Authorization to the same hostname on any port, or from https down to http.
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	err := c.checkSameOrigin(req.URL.String())
	if err == nil || c.isHTTPSUpgrade(req.URL) {
		return nil
	}
	return fmt.Errorf("redirect refused: %w; set AZDO_SERVER_URL to the server's final address", err)
}

// isHTTPSUpgrade reports whether u is the https default port of an http default-port base.
func (c *Client) isHTTPSUpgrade(u *url.URL) bool {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return false
	}
	return origin(base) == "http://"+strings.ToLower(base.Hostname())+":80" &&
		origin(u) == "https://"+strings.ToLower(base.Hostname())+":443"
}

// authHeader returns the PAT Basic auth header value (empty username).
func (c *Client) authHeader() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+c.pat))
}

// newRequest builds a GET request, injecting api-version into the query (without
// clobbering an explicit one) and setting auth + Accept.
func (c *Client) newRequest(ctx context.Context, rawURL, apiVersion, accept string) (*http.Request, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("bad url %q: %w", rawURL, err)
	}
	q := u.Query()
	if apiVersion != "" && q.Get("api-version") == "" {
		q.Set("api-version", apiVersion)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", c.authHeader())
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	return req, nil
}

// doRequest executes a GET and, on a non-2xx status, reads+parses the ADO error
// body and returns it (closing the body). On success it returns the open response;
// the caller MUST close resp.Body.
func (c *Client) doRequest(ctx context.Context, rawURL, apiVersion, accept string) (*http.Response, error) {
	req, err := c.newRequest(ctx, rawURL, apiVersion, accept)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNonAuthoritativeInfo {
		defer resp.Body.Close()
		return nil, fmt.Errorf("azure devops 203: server returned a sign-in/non-authoritative response — check AZDO_PAT (expired, invalid, or missing scope)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, c.parseError(resp)
	}
	if (accept == "application/json" || accept == "application/zip") &&
		strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		defer resp.Body.Close()
		return nil, fmt.Errorf("azure devops %d: expected %s but got text/html (likely a sign-in page — check AZDO_PAT and AZDO_SERVER_URL)", resp.StatusCode, accept)
	}
	return resp, nil
}

// doJSON fetches rawURL and decodes the JSON body into out.
func (c *Client) doJSON(ctx context.Context, rawURL, apiVersion string, out any) error {
	resp, err := c.doRequest(ctx, rawURL, apiVersion, "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	budget := c.jsonMaxBytes
	return c.decodeJSON(resp.Body, &budget, out)
}

// decodeJSON decodes body into out if it fits in *budget bytes, and subtracts its
// size from the budget. Paged lists share one budget across their pages.
func (c *Client) decodeJSON(body io.Reader, budget *int, out any) error {
	data, err := io.ReadAll(io.LimitReader(body, int64(*budget)+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(data) > *budget {
		return fmt.Errorf("response exceeds AZDO_JSON_MAX_BYTES (%d bytes); narrow the request (list_limit, filters, include_all_properties) or raise AZDO_JSON_MAX_BYTES", c.jsonMaxBytes)
	}
	*budget -= len(data)
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// doRaw fetches rawURL and returns the body as json.RawMessage (full fidelity,
// no field loss). Used for single-object GETs returned verbatim to the model.
func (c *Client) doRaw(ctx context.Context, rawURL, apiVersion string) (json.RawMessage, error) {
	var out json.RawMessage
	if err := c.doJSON(ctx, rawURL, apiVersion, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return json.RawMessage("null"), nil
	}
	return out, nil
}

// doText fetches rawURL as plain text, at most logMaxBytes of it: the start, or
// the last tailLines lines if tailLines > 0. The bool reports that the returned
// text is not the whole log.
func (c *Client) doText(ctx context.Context, rawURL, apiVersion string, tailLines int) (string, bool, error) {
	resp, err := c.doRequest(ctx, rawURL, apiVersion, "text/plain")
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	if tailLines > 0 {
		return tailText(resp.Body, tailLines, c.logMaxBytes)
	}
	// Read one byte past the cap to detect truncation without buffering the whole log.
	limited := io.LimitReader(resp.Body, int64(c.logMaxBytes)+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", false, fmt.Errorf("read log: %w", err)
	}
	if len(data) > c.logMaxBytes {
		return string(trimUTF8Prefix(data, c.logMaxBytes)), true, nil
	}
	return string(data), false, nil
}

// trimUTF8Prefix cuts data to at most maxBytes without splitting a multi-byte
// UTF-8 rune.
func trimUTF8Prefix(data []byte, maxBytes int) []byte {
	if len(data) <= maxBytes {
		return data
	}
	end := maxBytes
	for i := 0; i < utf8.UTFMax && end > 0 && !utf8.RuneStart(data[end]); i++ {
		end--
	}
	if end > 0 && !utf8.RuneStart(data[end]) {
		return data[:maxBytes]
	}
	return data[:end]
}

// maxErrorExcerpt caps a non-JSON error body quoted in an error message.
const maxErrorExcerpt = 500

// parseError reads an ADO error body and wraps it with the HTTP status.
func (c *Client) parseError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	// The server starts its JSON errors with a BOM, which json.Unmarshal rejects.
	body = bytes.TrimPrefix(body, []byte("\ufeff"))
	var e ErrorResponse
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return fmt.Errorf("azure devops %d: %s", resp.StatusCode, e.Message)
	}
	msg := strings.TrimSpace(string(body))
	if len(msg) > maxErrorExcerpt {
		// ToValidUTF8 drops a rune cut in half at the end.
		msg = strings.ToValidUTF8(msg[:maxErrorExcerpt], "") + "... (truncated)"
	}
	if msg == "" {
		msg = resp.Status
	}
	return fmt.Errorf("azure devops %d: %s", resp.StatusCode, msg)
}
