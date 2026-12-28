package azdo

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// newTestClient returns a Client wired to the given test server.
func newTestClient(ts *httptest.Server) *Client {
	return &Client{
		baseURL:               ts.URL,
		collection:            "DefaultCollection",
		pat:                   "secret",
		apiVersion:            "6.0",
		releaseCoreAPIVersion: "6.0",
		releaseLogAPIVersion:  "6.0-preview.2",
		logMaxBytes:           1024,
		jsonMaxBytes:          1 << 20,
		httpClient:            ts.Client(),
	}
}

func TestGetAllPagedFollowsContinuationToken(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Auth header must be PAT Basic with empty username.
		wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":secret"))
		if r.Header.Get("Authorization") != wantAuth {
			t.Errorf("auth header = %q, want %q", r.Header.Get("Authorization"), wantAuth)
		}
		// api-version must always be present.
		if r.URL.Query().Get("api-version") != "6.0" {
			t.Errorf("missing api-version, query=%q", r.URL.RawQuery)
		}
		if r.URL.Path != "/DefaultCollection/_apis/projects" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("continuationToken") == "" {
			w.Header().Set("x-ms-continuationtoken", "PAGE2")
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"a"},{"id":"b"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"c"}]}`))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	items, _, err := c.ListProjects(context.Background(), "", 100)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	if !strings.Contains(string(items[2]), `"c"`) {
		t.Fatalf("third item = %s, want it to contain \"c\"", items[2])
	}
}

func TestGetAllPagedRespectsLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-ms-continuationtoken", "more")
		_, _ = w.Write([]byte(`{"count":3,"value":[{"id":"a"},{"id":"b"},{"id":"c"}]}`))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	items, _, err := c.ListProjects(context.Background(), "", 2)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2 (limit)", len(items))
	}
}

func TestDoRequestParsesADOError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"The project does not exist","typeKey":"ProjectDoesNotExistException"}`))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.GetBuild(context.Background(), "Nope", 1)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "The project does not exist") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("error = %v, want it to include status 404 and ADO message", err)
	}
}

// A sign-in or proxy HTML page must not flood the model's context.
func TestDoRequestShortensNonJSONError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("<html>x" + strings.Repeat("ş", 40000)))
	}))
	defer ts.Close()

	_, err := newTestClient(ts).GetBuild(context.Background(), "P", 1)
	if err == nil || len(err.Error()) > 600 || !utf8.ValidString(err.Error()) || !strings.Contains(err.Error(), "401: <html>x") {
		t.Fatalf("error (%d bytes) = %.80q, want a short valid UTF-8 excerpt", len(fmt.Sprint(err)), fmt.Sprint(err))
	}
}

func TestResponseSizeCap(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("continuationToken") == "" {
			w.Header().Set("x-ms-continuationtoken", "PAGE2")
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"pad":"` + strings.Repeat("x", 600) + `"}]}`))
	}))
	defer ts.Close()
	c := newTestClient(ts)
	c.jsonMaxBytes = 1000

	// Each page fits, both together do not: fail rather than return part of the list.
	items, _, err := c.ListProjects(context.Background(), "", 100)
	if err == nil || !strings.Contains(err.Error(), "AZDO_JSON_MAX_BYTES") || items != nil {
		t.Errorf("list: %d items, err = %v; want a size error", len(items), err)
	}

	c.jsonMaxBytes = 100
	if _, err := c.GetBuild(context.Background(), "P", 1); err == nil || !strings.Contains(err.Error(), "AZDO_JSON_MAX_BYTES") {
		t.Errorf("single object: err = %v, want a size error", err)
	}
}

func TestGetAllPagedLimitZeroStopsAfterFirstPage(t *testing.T) {
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("x-ms-continuationtoken", "PAGE2")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"a"}]}`))
	}))
	defer ts.Close()

	items, more, err := newTestClient(ts).ListProjects(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if calls != 1 || len(items) != 1 || !more {
		t.Fatalf("got calls=%d items=%d more=%v; want 1, 1, true", calls, len(items), more)
	}
}

func TestGetAllPagedStopsOnRepeatedTokenAndShrinksTop(t *testing.T) {
	var tops []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tops = append(tops, r.URL.Query().Get("$top"))
		w.Header().Set("x-ms-continuationtoken", "STUCK")
		if len(tops) == 1 {
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"a"},{"id":"b"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	}))
	defer ts.Close()

	items, more, err := newTestClient(ts).ListProjects(context.Background(), "", 5)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(items) != 2 || !more {
		t.Fatalf("got items=%d more=%v; want 2, true", len(items), more)
	}
	if len(tops) != 2 || tops[0] != "5" || tops[1] != "3" {
		t.Fatalf("$top sequence = %v; want [5 3]", tops)
	}
}
