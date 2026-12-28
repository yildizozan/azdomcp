package azdo

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// collectionURL builds {base}/{collection}/_apis/{apiPath}.
func (c *Client) collectionURL(apiPath string) string {
	return fmt.Sprintf("%s/%s/_apis/%s", c.baseURL, url.PathEscape(c.collection), apiPath)
}

// projectURL builds {base}/{collection}/{project}/_apis/{apiPath}. The project
// (name or GUID) is path-escaped so names with spaces work. Release endpoints use
// this same builder — they stay on the same on-prem host (there is no vsrm split).
func (c *Client) projectURL(project, apiPath string) string {
	return fmt.Sprintf("%s/%s/%s/_apis/%s",
		c.baseURL, url.PathEscape(c.collection), url.PathEscape(project), apiPath)
}

// addQuery returns rawURL with key=value merged into its query string. An existing
// key of the same name is replaced. Empty values are skipped.
func addQuery(rawURL, key, value string) string {
	if value == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

// checkSameOrigin rejects a caller-supplied URL unless its scheme, host and port match
// the configured server. Every request carries the PAT, so it must not leave that host.
func (c *Client) checkSameOrigin(rawURL string) error {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return fmt.Errorf("bad base url: %w", err)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("bad url: %w", err)
	}
	if origin(u) != origin(base) {
		return fmt.Errorf("%s is not the configured Azure DevOps Server (%s)", origin(u), origin(base))
	}
	return nil
}

// origin returns scheme://host:port in lower case, with the default port filled in.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	return strings.ToLower(u.Scheme + "://" + u.Hostname() + ":" + port)
}

// checkLogURL accepts only a log URL of the given release in the configured
// collection. checkSameOrigin alone would let a caller-supplied URL read any
// path on the server with the PAT.
func (c *Client) checkLogURL(rawURL string, releaseID int) error {
	if err := c.checkSameOrigin(rawURL); err != nil {
		return err
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("bad url: %w", err)
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return fmt.Errorf("bad base url: %w", err)
	}
	// The server may treat an encoded slash or a backslash as a separator, and
	// path.Clean changes any path with "." or ".." segments.
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(u.Path, `\`) || path.Clean(u.Path) != u.Path {
		return errors.New("path is not in canonical form")
	}
	prefix := base.Path + "/" + c.collection + "/"
	if len(u.Path) < len(prefix) || !strings.EqualFold(u.Path[:len(prefix)], prefix) {
		return fmt.Errorf("path is outside collection %q", c.collection)
	}
	// {project}/_apis/release/releases/{releaseID}[/...]/logs
	want := fmt.Sprintf("/_apis/release/releases/%d/", releaseID)
	rest := strings.ToLower(u.Path[len(prefix):])
	project, tail, found := strings.Cut(rest, "/")
	if !found || project == "" || !strings.HasPrefix("/"+tail, want) || !strings.HasSuffix(rest, "/logs") {
		return fmt.Errorf("not a log URL of release %d", releaseID)
	}
	return nil
}
