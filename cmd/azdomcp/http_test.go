package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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
