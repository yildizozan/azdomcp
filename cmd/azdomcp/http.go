package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/config"
)

// newMCPHandler serves s over Streamable HTTP as configured.
func newMCPHandler(s *server.MCPServer, cfg *config.Config) http.Handler {
	opts := []server.StreamableHTTPOption{server.WithStateLess(cfg.HTTPStateless)}
	if len(cfg.HTTPAllowedOrigins) > 0 {
		opts = append(opts, server.WithStreamableHTTPCORS(server.WithCORSAllowedOrigins(cfg.HTTPAllowedOrigins...)))
	}
	return newHTTPHandler(server.NewStreamableHTTPServer(s, opts...), cfg.HTTPPath, cfg.HTTPAllowedOrigins)
}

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

// shutdownGrace is shorter than Kubernetes' default 30s termination period.
const (
	shutdownGrace         = 20 * time.Second
	httpReadHeaderTimeout = 10 * time.Second
	httpIdleTimeout       = 120 * time.Second
)

// newHTTPServer builds the Streamable HTTP server with timeouts that guard
// against slow headers and idle sockets without cutting long-lived SSE streams.
func newHTTPServer(s *server.MCPServer, cfg *config.Config) *http.Server {
	return &http.Server{
		Handler:           newMCPHandler(s, cfg),
		ReadHeaderTimeout: httpReadHeaderTimeout,
		IdleTimeout:       httpIdleTimeout,
	}
}

// serveUntilDone serves on ln until ctx is done, then lets running requests
// finish for up to grace before closing what is left (e.g. open event streams).
func serveUntilDone(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := srv.Shutdown(shutdownCtx)
	if errors.Is(err, context.DeadlineExceeded) {
		return srv.Close()
	}
	return err
}
