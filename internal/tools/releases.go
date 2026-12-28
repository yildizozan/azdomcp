package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/azdo"
)

func registerReleases(s *server.MCPServer, c *azdo.Client) {
	// list_release_definitions
	listDefs := mcp.NewTool("list_release_definitions",
		mcp.WithDescription("List classic Release Management pipeline definitions in a project."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithString("search_text", mcp.Description("Name search filter.")),
		mcp.WithInteger("list_limit", mcp.Description("Max results (default 100, max 1000).")),
	)
	s.AddTool(listDefs, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		args := readArgs(req)
		searchText := args.str("search_text")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		items, more, err := c.ListReleaseDefinitions(ctx, project, searchText, limitOf(req))
		if err != nil {
			return errResult("list_release_definitions(project=%q): %v", project, err), nil
		}
		return pagedResult("definitions", items, more)
	})

	// get_release_definition
	getDef := mcp.NewTool("get_release_definition",
		mcp.WithDescription("Get full details of one classic Release Management definition (stages, artifacts, triggers)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("definition_id", mcp.Required(), mcp.Description("Release definition ID.")),
		mcp.WithString("expand",
			mcp.Description("Optional $expand (e.g. artifacts, environments)."),
			mcp.Enum("artifacts", "environments", "none", "lastRelease", "tags", "triggers"),
		),
	)
	s.AddTool(getDef, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		defID, err := req.RequireInt("definition_id")
		if err != nil {
			return errResult("definition_id is required and must be an integer"), nil
		}
		args := readArgs(req)
		expand := args.str("expand")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		def, err := c.GetReleaseDefinition(ctx, project, defID, expand)
		if err != nil {
			return errResult("get_release_definition(project=%q, definition_id=%d): %v", project, defID, err), nil
		}
		return jsonResult(def)
	})

	// list_releases
	listReleases := mcp.NewTool("list_releases",
		mcp.WithDescription("List release runs in a project, optionally filtered by definition/status."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("definition_id", mcp.Description("Filter by release definition ID.")),
		mcp.WithString("status_filter",
			mcp.Description("Release status filter (omit for all statuses)."),
			mcp.Enum("Active", "Abandoned", "Draft", "Undefined"),
		),
		mcp.WithInteger("list_limit", mcp.Description("Max results (default 100, max 1000).")),
	)
	s.AddTool(listReleases, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		args := readArgs(req)
		defID, status := args.num("definition_id"), args.str("status_filter")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		items, more, err := c.ListReleases(ctx, project, defID, status, limitOf(req))
		if err != nil {
			return errResult("list_releases(project=%q): %v", project, err), nil
		}
		return pagedResult("releases", items, more)
	})

	// get_release
	getRelease := mcp.NewTool("get_release",
		mcp.WithDescription("Get one release with tasks expanded: environments -> deploy phases -> tasks with integer ids, timelineRecordId, and logUrl (use those with get_release_logs)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("release_id", mcp.Required(), mcp.Description("Release ID.")),
	)
	s.AddTool(getRelease, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		releaseID, err := req.RequireInt("release_id")
		if err != nil {
			return errResult("release_id is required and must be an integer"), nil
		}
		rel, err := c.GetRelease(ctx, project, releaseID)
		if err != nil {
			return errResult("get_release(project=%q, release_id=%d): %v", project, releaseID, err), nil
		}
		return jsonResult(rel)
	})

	// get_release_logs
	getLogs := mcp.NewTool("get_release_logs",
		mcp.WithDescription("Fetch release logs. With environment_id+phase_id+task_id (or log_url from get_release) returns one task's text; otherwise returns a bounded manifest of the aggregate logs ZIP."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("release_id", mcp.Required(), mcp.Description("Release ID.")),
		mcp.WithInteger("environment_id", mcp.Description("Release environment (stage) ID — integer.")),
		mcp.WithInteger("phase_id", mcp.Description("releaseDeployPhaseId — integer.")),
		mcp.WithInteger("task_id", mcp.Description("ReleaseTask.id — integer (NOT the timelineRecordId UUID).")),
		mcp.WithString("log_url", mcp.Description("Server-returned ReleaseTask.logUrl of this release (preferred; from get_release).")),
		mcp.WithInteger("tail_lines", mcp.Description("One task only: return the last N lines, where errors usually are.")),
	)
	s.AddTool(getLogs, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		releaseID, err := req.RequireInt("release_id")
		if err != nil {
			return errResult("release_id is required and must be an integer"), nil
		}
		args := readArgs(req)
		logURL := args.str("log_url")
		env, phase, task := args.num("environment_id"), args.num("phase_id"), args.num("task_id")
		tailLines := args.num("tail_lines")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}

		if logURL != "" || (env > 0 && phase > 0 && task > 0) {
			content, truncated, err := c.GetReleaseTaskLog(ctx, project, releaseID, env, phase, task, logURL, tailLines)
			if err != nil {
				return errResult("get_release_logs(project=%q, release_id=%d, task_id=%d): %v", project, releaseID, task, err), nil
			}
			return jsonResult(map[string]any{
				"release_id":     releaseID,
				"environment_id": env,
				"phase_id":       phase,
				"task_id":        task,
				"content":        content,
				"is_truncated":   truncated,
			})
		}

		if env > 0 || phase > 0 || task > 0 {
			return errResult("environment_id, phase_id and task_id must all be set together to fetch a task log (or pass log_url)"), nil
		}

		if tailLines > 0 {
			return errResult("tail_lines needs one task: pass log_url, or environment_id, phase_id and task_id"), nil
		}

		manifest, err := c.GetReleaseLogsZip(ctx, project, releaseID)
		if err != nil {
			return errResult("get_release_logs(project=%q, release_id=%d, aggregate): %v", project, releaseID, err), nil
		}
		return jsonResult(manifest)
	})
}
