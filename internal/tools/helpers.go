// Package tools adapts the azdo REST client into MCP tool definitions and
// handlers. Each tool reads typed params, calls one azdo method, and returns the
// server's JSON verbatim (or an MCP error result that keeps the session alive).
package tools

import (
	"encoding/json"
	"fmt"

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

// listResult wraps a forwarded list of objects as {count, <itemsKey>: [...]}.
func listResult(itemsKey string, items []json.RawMessage) (*mcp.CallToolResult, error) {
	if items == nil {
		items = []json.RawMessage{}
	}
	return mcp.NewToolResultJSON(map[string]any{
		"count":  len(items),
		itemsKey: items,
	})
}

// errResult formats a domain error as an MCP error result (returned with a nil Go
// error so the JSON-RPC session stays healthy).
func errResult(format string, args ...any) *mcp.CallToolResult {
	return mcp.NewToolResultError(fmt.Sprintf(format, args...))
}
