package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/azdo"
	"azdomcp/internal/config"
)

type toolResult struct {
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
	StructuredContent any  `json:"structuredContent"`
	IsError           bool `json:"isError"`
}

func (r toolResult) text() string {
	if len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].Text
}

// newHarness registers the real tools against a fake Azure DevOps server. call
// runs one tool and also returns the URLs the fake server received for it.
func newHarness(t *testing.T, ado http.HandlerFunc) (call func(tool, args string) (toolResult, []string)) {
	t.Helper()
	var seen []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.String())
		ado(w, r)
	}))
	t.Cleanup(ts.Close)
	s := server.NewMCPServer("test", "0")
	RegisterAll(s, azdo.NewClient(&config.Config{
		ServerURL: ts.URL, Collection: "C", PAT: "p", APIVersion: "6.0",
		ReleaseCoreAPIVersion: "6.0", ReleaseLogAPIVersion: "6.0-preview.2",
		LogMaxBytes: 1024, JSONMaxBytes: 1 << 20, ZipMaxBytes: 1 << 20, ZipMaxEntries: 10,
	}, ts.Client()))

	return func(tool, args string) (toolResult, []string) {
		t.Helper()
		seen = nil
		msg := s.HandleMessage(context.Background(), json.RawMessage(
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`))
		b, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		var resp struct {
			Result toolResult `json:"result"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Result, seen
	}
}

func emptyList(w http.ResponseWriter, _ *http.Request) {
	w.Write([]byte(`{"count":0,"value":[]}`))
}

// An argument the handler cannot use must be an error: dropping it silently
// returns unfiltered results that look like the filtered ones.
func TestUnusableArgumentsAreErrors(t *testing.T) {
	call := newHarness(t, emptyList)
	cases := []struct{ tool, args, name string }{
		{"list_releases", `{"project":"P","definition_id":"abc"}`, "definition_id"},
		{"list_releases", `{"project":"P","definition_id":-1}`, "definition_id"},
		{"list_releases", `{"project":"P","definition_id":1.5}`, "definition_id"},
		{"list_releases", `{"project":"P","status_filter":["Active"]}`, "status_filter"},
		{"list_builds", `{"project":"P","definition_ids":[1,2]}`, "definition_ids"},
		{"list_builds", `{"project":"P","definition_ids":true}`, "definition_ids"},
		{"list_builds", `{"project":""}`, "project"},
		{"get_build", `{"project":" ","build_id":1}`, "project"},
		{"get_build", `{"project":"..","build_id":1}`, "project"},
		{"get_build", `{"project":".","build_id":1}`, "project"},
		{"get_build", `{"project":"a/b","build_id":1}`, "project"},
		{"get_build", `{"project":"a\\b","build_id":1}`, "project"},
		{"get_build_log", `{"project":"P","build_id":1,"log_id":1,"start_line":-300}`, "start_line"},
		{"get_release_logs", `{"project":"P","release_id":1,"task_id":"x"}`, "task_id"},
		{"get_release_logs", `{"project":"P","release_id":1,"environment_id":10,"task_id":3}`, "phase_id"},
		{"get_release_logs", `{"project":"P","release_id":1,"task_id":3}`, "environment_id"},
		{"get_release_logs", `{"project":"P","release_id":1,"log_url":5.5}`, "log_url"},
		{"list_projects", `{"state_filter":{}}`, "state_filter"},
	}
	for _, tc := range cases {
		res, seen := call(tc.tool, tc.args)
		if !res.IsError || !strings.Contains(res.text(), tc.name) {
			t.Errorf("%s %s: isError=%v text=%.100q, want an error naming %s", tc.tool, tc.args, res.IsError, res.text(), tc.name)
		}
		if len(seen) != 0 {
			t.Errorf("%s %s: sent %v", tc.tool, tc.args, seen)
		}
	}
}

func TestUsableArgumentsReachTheServer(t *testing.T) {
	call := newHarness(t, emptyList)
	cases := []struct{ tool, args, want string }{
		{"list_builds", `{"project":"P","definition_ids":12}`, "definitions=12&"},
		{"list_builds", `{"project":"P","definition_ids":"12,13"}`, "definitions=12%2C13"},
		{"list_releases", `{"project":"P","definition_id":"12"}`, "definitionId=12"},
		{"list_releases", `{"project":"P","definition_id":null,"status_filter":""}`, "queryOrder=descending"},
	}
	for _, tc := range cases {
		res, seen := call(tc.tool, tc.args)
		if res.IsError || len(seen) != 1 || !strings.Contains(seen[0], tc.want) {
			t.Errorf("%s %s: isError=%v sent=%v, want %s", tc.tool, tc.args, res.IsError, seen, tc.want)
		}
	}
	if res, seen := call("list_releases", `{"project":"P","status_filter":"All"}`); res.IsError || len(seen) != 1 || strings.Contains(seen[0], "statusFilter") {
		t.Errorf("list_releases status_filter=All: isError=%v sent=%v, want statusFilter omitted", res.IsError, seen)
	}
}

// The payload goes out once, as text: also sending it as structuredContent
// doubled every response.
func TestPayloadIsSentOnce(t *testing.T) {
	call := newHarness(t, emptyList)
	for _, tc := range []struct{ tool, args string }{
		{"list_projects", `{}`},
		{"get_build", `{"project":"P","build_id":1}`},
		{"get_build_log", `{"project":"P","build_id":1,"log_id":1}`},
	} {
		res, _ := call(tc.tool, tc.args)
		if res.IsError || !json.Valid([]byte(res.text())) || res.StructuredContent != nil {
			t.Errorf("%s: isError=%v structuredContent=%v text=%.60q", tc.tool, res.IsError, res.StructuredContent, res.text())
		}
	}
}

// has_more tells the model that a count is not the total.
func TestListsReportWhetherMoreMayExist(t *testing.T) {
	call := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/release/releases") {
			w.Header().Set("x-ms-continuationtoken", "next")
		}
		w.Write([]byte(`{"count":2,"value":[{"id":1},{"id":2}]}`))
	})
	cases := []struct {
		tool, args string
		want       bool
	}{
		{"list_projects", `{"list_limit":10}`, false},
		{"list_projects", `{"list_limit":2}`, true},               // full: the server may hold more
		{"list_projects", `{"list_limit":1}`, true},               // trimmed
		{"list_releases", `{"project":"P","list_limit":2}`, true}, // continuation token
		{"list_builds", `{"project":"P"}`, false},
		{"list_build_definitions", `{"project":"P"}`, false},
		{"list_release_definitions", `{"project":"P"}`, false},
	}
	for _, tc := range cases {
		res, _ := call(tc.tool, tc.args)
		var got struct {
			HasMore *bool `json:"has_more"`
		}
		if err := json.Unmarshal([]byte(res.text()), &got); err != nil || got.HasMore == nil || *got.HasMore != tc.want {
			t.Errorf("%s %s: text=%s, want has_more=%v", tc.tool, tc.args, res.text(), tc.want)
		}
	}
}

// The error is usually at the end of a log, which the byte cap used to cut off.
func TestLogTail(t *testing.T) {
	call := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(strings.Repeat("noise\n", 1000) + "error: boom\n"))
	})
	for _, tc := range []struct{ tool, args string }{
		{"get_build_log", `{"project":"P","build_id":1,"log_id":1,"tail_lines":1}`},
		{"get_release_logs", `{"project":"P","release_id":1,"environment_id":1,"phase_id":1,"task_id":1,"tail_lines":1}`},
	} {
		res, _ := call(tc.tool, tc.args)
		if !strings.Contains(res.text(), `"content":"error: boom\n"`) || !strings.Contains(res.text(), `"is_truncated":true`) {
			t.Errorf("%s: text = %.200s", tc.tool, res.text())
		}
	}
	// The aggregate manifest has no text to tail.
	res, seen := call("get_release_logs", `{"project":"P","release_id":1,"tail_lines":5}`)
	if !res.IsError || !strings.Contains(res.text(), "tail_lines") || len(seen) != 0 {
		t.Errorf("aggregate: isError=%v text=%.200s sent=%v", res.IsError, res.text(), seen)
	}
}
