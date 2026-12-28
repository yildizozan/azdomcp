package main

import (
	"net/http"
	"slices"
)

// newHTTPHandler serves mcp at path. A request with an Origin header comes from a
// web page and is refused unless the origin is allowed; MCP clients send none.
func newHTTPHandler(mcp http.Handler, path string, allowedOrigins []string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && !slices.Contains(allowedOrigins, o) {
			http.Error(w, "origin not allowed (see AZDO_HTTP_ALLOWED_ORIGINS)", http.StatusForbidden)
			return
		}
		mcp.ServeHTTP(w, r)
	})
	return mux
}
