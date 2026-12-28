package azdo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// log_url comes from the model, so it must never carry the PAT to another host.
func TestGetReleaseTaskLogRejectsForeignLogURL(t *testing.T) {
	hits := 0
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
	}))
	defer foreign.Close()
	ado := httptest.NewServer(http.NotFoundHandler())
	defer ado.Close()

	c := newTestClient(ado)
	_, _, err := c.GetReleaseTaskLog(context.Background(), "P", 1, 0, 0, 0, foreign.URL+"/logs")
	if err == nil || !strings.Contains(err.Error(), "log_url") {
		t.Errorf("err = %v, want a log_url error", err)
	}
	if hits != 0 {
		t.Errorf("foreign host received %d request(s), want 0", hits)
	}
}

func TestGetReleaseTaskLogAcceptsServerLogURL(t *testing.T) {
	ado := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/DefaultCollection/guid/_apis/Release/releases/1/logs" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Write([]byte("task log"))
	}))
	defer ado.Close()

	c := newTestClient(ado)
	got, _, err := c.GetReleaseTaskLog(context.Background(), "P", 1, 0, 0, 0,
		ado.URL+"/DefaultCollection/guid/_apis/Release/releases/1/logs")
	if err != nil || got != "task log" {
		t.Fatalf("got %q, %v; want the task log", got, err)
	}
}
