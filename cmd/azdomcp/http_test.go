package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Browsers send Origin on every POST. Refusing unknown origins stops a web page
// from driving the server, DNS rebinding included (where Origin matches Host).
func TestHTTPHandlerChecksOrigin(t *testing.T) {
	mcp := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := newHTTPHandler(mcp, "/mcp", []string{"https://app.example"})
	cases := []struct {
		origin, host string
		want         int
	}{
		{"", "localhost:8080", http.StatusOK},
		{"https://app.example", "localhost:8080", http.StatusOK},
		{"http://evil.example", "localhost:8080", http.StatusForbidden},
		{"http://evil.example:8080", "evil.example:8080", http.StatusForbidden},
		{"null", "localhost:8080", http.StatusForbidden},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Host = tc.host
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("Origin %q, Host %q: status %d, want %d", tc.origin, tc.host, rec.Code, tc.want)
		}
	}
}
