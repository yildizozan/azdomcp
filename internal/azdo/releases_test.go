package azdo

import (
	"archive/zip"
	"bytes"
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

// The manifest only lists entries, so a large entry must not hide them.
func TestGetReleaseLogsZipListsLargeEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("big.log")
	w.Write(bytes.Repeat([]byte("a"), 5000))
	w, _ = zw.Create("small.log")
	w.Write([]byte("b"))
	zw.Close()
	ado := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(buf.Bytes())
	}))
	defer ado.Close()

	c := newTestClient(ado)
	c.zipMaxBytes, c.zipMaxEntries = 1000, 500
	m, err := c.GetReleaseLogsZip(context.Background(), "P", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Entries) != 2 || m.Entries[0].SizeBytes != 5000 || m.Truncated {
		t.Errorf("manifest = %+v, want both entries, not truncated", m)
	}

	c.zipMaxEntries = 1
	if m, _ = c.GetReleaseLogsZip(context.Background(), "P", 1); len(m.Entries) != 1 || !m.Truncated {
		t.Errorf("manifest = %+v, want 1 entry, truncated", m)
	}
}
