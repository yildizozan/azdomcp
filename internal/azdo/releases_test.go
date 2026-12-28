package azdo

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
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
	_, _, err := c.GetReleaseTaskLog(context.Background(), "P", 1, 0, 0, 0, foreign.URL+"/logs", 0)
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
		ado.URL+"/DefaultCollection/guid/_apis/Release/releases/1/logs", 0)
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

func TestGetReleaseLogsZipPreservesLargeUint64Size(t *testing.T) {
	const bigSize uint64 = 1<<63 + 42
	raw := makeZip64Header(t, "huge.log", bigSize)
	ado := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(raw)
	}))
	defer ado.Close()

	c := newTestClient(ado)
	c.zipMaxBytes, c.zipMaxEntries = 1<<20, 500
	m, err := c.GetReleaseLogsZip(context.Background(), "P", 1)
	if err != nil {
		t.Fatalf("GetReleaseLogsZip: %v", err)
	}
	if len(m.Entries) != 1 || m.Entries[0].SizeBytes != bigSize {
		t.Fatalf("entries = %+v, want size_bytes=%d", m.Entries, bigSize)
	}
}

func makeZip64Header(t *testing.T, name string, uncompSize uint64) []byte {
	t.Helper()
	var buf bytes.Buffer
	nb := []byte(name)
	lfhOff := uint32(buf.Len())
	binary.Write(&buf, binary.LittleEndian, uint32(0x04034b50))
	binary.Write(&buf, binary.LittleEndian, uint16(45))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint16(len(nb)))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	buf.Write(nb)

	cdOff := uint32(buf.Len())
	var extra bytes.Buffer
	binary.Write(&extra, binary.LittleEndian, uint16(0x0001))
	binary.Write(&extra, binary.LittleEndian, uint16(8))
	binary.Write(&extra, binary.LittleEndian, uncompSize)

	binary.Write(&buf, binary.LittleEndian, uint32(0x02014b50))
	binary.Write(&buf, binary.LittleEndian, uint16(45))
	binary.Write(&buf, binary.LittleEndian, uint16(45))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0xffffffff))
	binary.Write(&buf, binary.LittleEndian, uint16(len(nb)))
	binary.Write(&buf, binary.LittleEndian, uint16(extra.Len()))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, lfhOff)
	buf.Write(nb)
	buf.Write(extra.Bytes())

	cdSize := uint32(buf.Len()) - cdOff
	binary.Write(&buf, binary.LittleEndian, uint32(0x06054b50))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, cdSize)
	binary.Write(&buf, binary.LittleEndian, cdOff)
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	return buf.Bytes()
}

// log_url is caller-supplied: only this release's log endpoints may be read.
func TestCheckLogURL(t *testing.T) {
	c := &Client{baseURL: "https://tfs.local/tfs", collection: "My Coll"}
	const base = "https://tfs.local/tfs/My%20Coll/guid/_apis/Release/releases/7/"
	cases := map[string]bool{
		base + "environments/1/deployPhases/2/tasks/3/logs": true,
		base + "environments/1/tasks/3/logs?startLine=1":    true,
		base + "logs": true,
		"https://TFS.local/TFS/my%20coll/P/_apis/release/releases/7/logs":  true,
		"https://tfs.local/tfs/Other/P/_apis/release/releases/7/logs":      false,
		"https://tfs.local/My%20Coll/P/_apis/release/releases/7/logs":      false,
		"https://tfs.local/tfs/My%20Coll/_apis/git/repositories":           false,
		"https://tfs.local/tfs/My%20Coll/P/_apis/release/releases/8/logs":  false,
		"https://tfs.local/tfs/My%20Coll/P/_apis/release/releases/70/logs": false,
		base + "environments/1":                 false,
		base + "../../../git/repositories/logs": false,
		base + "%2e%2e/%2E%2E/git/logs":         false,
		base + "..%2f..%2fgit%2flogs":           false,
		base + "..%5c..%5cgit/logs":             false,
		"https://tfs.local/tfs/My%20Coll/P/_apis/git/x/_apis/release/releases/7/logs": false,
	}
	for raw, ok := range cases {
		if err := c.checkLogURL(raw, 7); (err == nil) != ok {
			t.Errorf("checkLogURL(%q) = %v, want ok=%v", raw, err, ok)
		}
	}
}
