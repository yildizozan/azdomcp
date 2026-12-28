package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/azdo"
)

func registerProjects(s *server.MCPServer, c *azdo.Client) {
	listProjects := mcp.NewTool("list_projects",
		mcp.WithDescription("List projects in the Azure DevOps Server collection."),
		mcp.WithString("state_filter",
			mcp.Description("Project state filter (default wellFormed)."),
			mcp.Enum("wellFormed", "all", "deleted", "createPending"),
		),
		mcp.WithInteger("list_limit", mcp.Description("Max results (default 100, max 1000).")),
	)
	s.AddTool(listProjects, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := readArgs(req)
		state := args.str("state_filter")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		items, more, err := c.ListProjects(ctx, state, limitOf(req))
		if err != nil {
			return errResult("list_projects: %v", err), nil
		}
		return pagedResult("projects", items, more)
	})
}
