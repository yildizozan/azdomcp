package azdo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"azdomcp/internal/config"
)

// Go keeps Authorization on a redirect to the same hostname on another port or
// scheme, so the client has to refuse such redirects itself.
func TestRedirectToOtherOriginIsRefused(t *testing.T) {
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer other.Close()
	ado := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusFound)
	}))
	defer ado.Close()

	c := NewClient(&config.Config{ServerURL: ado.URL, Collection: "C", PAT: "p", JSONMaxBytes: 1 << 20}, ado.Client())
	_, err := c.GetBuild(context.Background(), "P", 1)
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Errorf("err = %v, want a redirect error", err)
	}
	if hits != 0 {
		t.Errorf("other origin received %d request(s), want 0", hits)
	}
}

func TestRedirectOnSameOriginIsFollowedButBounded(t *testing.T) {
	ado := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Query().Get("loop") != "" || strings.Contains(r.URL.Path, "/2"):
			http.Redirect(w, r, "/loop?loop=1", http.StatusFound)
		case r.URL.Path == "/moved":
			w.Write([]byte(`{"id":1}`))
		default:
			http.Redirect(w, r, "/moved", http.StatusFound)
		}
	}))
	defer ado.Close()

	c := NewClient(&config.Config{ServerURL: ado.URL, Collection: "C", PAT: "p", JSONMaxBytes: 1 << 20}, ado.Client())
	if got, err := c.GetBuild(context.Background(), "P", 1); err != nil || string(got) != `{"id":1}` {
		t.Errorf("got %s, %v; want the redirected body", got, err)
	}
	if _, err := c.GetBuild(context.Background(), "P", 2); err == nil || !strings.Contains(err.Error(), "10 redirects") {
		t.Errorf("err = %v, want it to stop after 10 redirects", err)
	}
}

// Upgrading http to https on the same host only makes the request safer.
func TestCheckRedirectAllowsHTTPSUpgrade(t *testing.T) {
	cases := []struct {
		base, target string
		ok           bool
	}{
		{"http://tfs.local", "https://tfs.local/x", true},
		{"http://tfs.local:8080", "https://tfs.local:8443/x", false},
		{"http://tfs.local", "https://evil.local/x", false},
		{"https://tfs.local", "http://tfs.local/x", false},
	}
	for _, tc := range cases {
		c := &Client{baseURL: tc.base}
		u, _ := url.Parse(tc.target)
		err := c.checkRedirect(&http.Request{URL: u}, []*http.Request{{}})
		if (err == nil) != tc.ok {
			t.Errorf("checkRedirect(%s -> %s) = %v, want ok=%v", tc.base, tc.target, err, tc.ok)
		}
	}
}
