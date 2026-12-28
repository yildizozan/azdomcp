// Package tools adapts the azdo REST client into MCP tool definitions and
// handlers. Each tool reads typed params, calls one azdo method, and returns the
// server's JSON verbatim (or an MCP error result that keeps the session alive).
package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/azdo"
)

// RegisterAll registers the full tool catalog on the server.
func RegisterAll(s *server.MCPServer, c *azdo.Client) {
	registerProjects(s, c)
	registerBuilds(s, c)
	registerReleases(s, c)
}

// limitOf reads the optional list_limit param, defaulting to 100 and clamping to [1,1000].
func limitOf(req mcp.CallToolRequest) int {
	n := req.GetInt("list_limit", 100)
	switch {
	case n < 1:
		return 100
	case n > 1000:
		return 1000
	default:
		return n
	}
}

// requireProject reads the project argument, which must be a single non-empty
// URL path segment (no ".", "..", or path separators).
func requireProject(req mcp.CallToolRequest) (string, error) {
	project, err := req.RequireString("project")
	trimmed := strings.TrimSpace(project)
	if err != nil || trimmed == "" {
		return "", errors.New("project is required")
	}
	if trimmed == "." || trimmed == ".." || strings.ContainsAny(project, `/\`) {
		return "", fmt.Errorf("project %q must be a single path segment", project)
	}
	return project, nil
}

// argReader reads optional arguments. A missing, null or "" argument is the zero
// value. Any other unusable value is remembered in err, so that a filter is
// never dropped without saying so.
type argReader struct {
	args map[string]any
	err  error
}

func readArgs(req mcp.CallToolRequest) *argReader {
	return &argReader{args: req.GetArguments()}
}

// str also accepts a whole number, e.g. definition_ids: 12.
func (r *argReader) str(key string) string {
	switch v := r.args[key].(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		if v == math.Trunc(v) {
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	r.fail("%s must be a string", key)
	return ""
}

// num reads an optional non-negative integer; 0 means not set.
func (r *argReader) num(key string) int {
	switch v := r.args[key].(type) {
	case nil:
		return 0
	case float64:
		if v >= 0 && v == math.Trunc(v) && v <= math.MaxInt32 {
			return int(v)
		}
	case string:
		if v == "" {
			return 0
		}
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	r.fail("%s must be a positive integer", key)
	return 0
}

func (r *argReader) fail(format string, key string) {
	if r.err == nil {
		r.err = fmt.Errorf(format, key)
	}
}

// listResult wraps a forwarded list of objects as {count, <itemsKey>: [...]}.
func listResult(itemsKey string, items []json.RawMessage) (*mcp.CallToolResult, error) {
	return jsonResult(listPayload(itemsKey, items))
}

// pagedResult is listResult for a limited list. has_more reports that the list
// may be incomplete, so count is not necessarily the total.
func pagedResult(itemsKey string, items []json.RawMessage, more bool) (*mcp.CallToolResult, error) {
	payload := listPayload(itemsKey, items)
	payload["has_more"] = more
	return jsonResult(payload)
}

func listPayload(itemsKey string, items []json.RawMessage) map[string]any {
	if items == nil {
		items = []json.RawMessage{}
	}
	return map[string]any{"count": len(items), itemsKey: items}
}

// errResult formats a domain error as an MCP error result (returned with a nil Go
// error so the JSON-RPC session stays healthy).
func errResult(format string, args ...any) *mcp.CallToolResult {
	return mcp.NewToolResultError(fmt.Sprintf(format, args...))
}

// jsonResult returns data as JSON text. It does not use NewToolResultJSON, which
// also copies the payload into structuredContent.
func jsonResult(data any) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return errResult("encode result: %v", err), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}
