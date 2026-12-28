package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/config"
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

// On shutdown a running request finishes, and a stream that never ends does not
// keep the process alive past the grace period.
func TestServeUntilDone(t *testing.T) {
	for name, finishes := range map[string]bool{"request finishes": true, "stream is cut": false} {
		t.Run(name, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			defer close(release)
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(started)
				if finishes {
					time.Sleep(100 * time.Millisecond)
					w.Write([]byte("done"))
					return
				}
				<-release
			})}
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			ctx, stop := context.WithCancel(context.Background())
			served := make(chan error, 1)
			go func() { served <- serveUntilDone(ctx, srv, ln, 500*time.Millisecond) }()

			body := make(chan string, 1)
			go func() {
				resp, err := http.Get("http://" + ln.Addr().String())
				if err != nil {
					body <- "cut"
					return
				}
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				body <- string(b)
			}()
			<-started
			stop()

			select {
			case err := <-served:
				if err != nil {
					t.Errorf("serveUntilDone = %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("serveUntilDone did not return")
			}
			want := map[bool]string{true: "done", false: "cut"}[finishes]
			if got := <-body; got != want {
				t.Errorf("client got %q, want %q", got, want)
			}
		})
	}
}

// A browser on an allowed origin needs the preflight answered and the CORS
// header on the reply, or it discards the response.
func TestAllowedOriginGetsCORSHeaders(t *testing.T) {
	h := newMCPHandler(server.NewMCPServer("test", "0"), &config.Config{
		HTTPPath: "/mcp", HTTPStateless: true, HTTPAllowedOrigins: []string{"https://app.example"},
	})
	for _, method := range []string{http.MethodOptions, http.MethodPost} {
		req := httptest.NewRequest(method, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Origin", "https://app.example")
		req.Header.Set("Content-Type", "application/json")
		if method == http.MethodOptions {
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", "content-type")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); rec.Code >= 300 || got != "https://app.example" {
			t.Errorf("%s: status %d, Access-Control-Allow-Origin %q", method, rec.Code, got)
		}
	}
}

func TestNewHTTPServerSetsTimeoutsWithoutCuttingSSE(t *testing.T) {
	srv := newHTTPServer(server.NewMCPServer("test", "0"), &config.Config{HTTPPath: "/mcp"})
	if srv.ReadHeaderTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("timeouts = ReadHeader:%v Idle:%v, want both > 0", srv.ReadHeaderTimeout, srv.IdleTimeout)
	}
	if srv.ReadTimeout != 0 || srv.WriteTimeout != 0 {
		t.Fatalf("ReadTimeout=%v WriteTimeout=%v, want 0 so SSE streams stay open", srv.ReadTimeout, srv.WriteTimeout)
	}
}
