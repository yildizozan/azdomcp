package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/azdo"
)

func registerBuilds(s *server.MCPServer, c *azdo.Client) {
	// list_build_definitions
	listDefs := mcp.NewTool("list_build_definitions",
		mcp.WithDescription("List build/YAML pipeline definitions in a project."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithString("name", mcp.Description("Name filter (supports * wildcard).")),
		mcp.WithString("path", mcp.Description("Folder path filter.")),
		mcp.WithString("process_type", mcp.Description("Process type filter (1=designer, 2=YAML).")),
		mcp.WithBoolean("include_all_properties", mcp.Description("Return full definition properties.")),
		mcp.WithInteger("list_limit", mcp.Description("Max results (default 100, max 1000).")),
	)
	s.AddTool(listDefs, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		args := readArgs(req)
		name, path, processType := args.str("name"), args.str("path"), args.str("process_type")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		items, more, err := c.ListBuildDefinitions(ctx, project, name, path, processType,
			req.GetBool("include_all_properties", false), limitOf(req))
		if err != nil {
			return errResult("list_build_definitions(project=%q): %v", project, err), nil
		}
		return pagedResult("definitions", items, more)
	})

	// get_build_definition
	getDef := mcp.NewTool("get_build_definition",
		mcp.WithDescription("Get full details of one build/YAML pipeline definition (incl. process/yamlFilename, repository)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("definition_id", mcp.Required(), mcp.Description("Build definition ID.")),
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
		def, err := c.GetBuildDefinition(ctx, project, defID)
		if err != nil {
			return errResult("get_build_definition(project=%q, definition_id=%d): %v", project, defID, err), nil
		}
		return jsonResult(def)
	})

	// list_builds
	listBuilds := mcp.NewTool("list_builds",
		mcp.WithDescription("List build/pipeline runs in a project, with filters."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithString("definition_ids", mcp.Description("Comma-separated build definition IDs.")),
		mcp.WithString("status_filter",
			mcp.Description("Build status filter."),
			mcp.Enum("inProgress", "completed", "notStarted", "cancelling", "postponed", "all"),
		),
		mcp.WithString("result_filter",
			mcp.Description("Build result filter."),
			mcp.Enum("succeeded", "partiallySucceeded", "failed", "canceled"),
		),
		mcp.WithString("branch_name", mcp.Description("Source branch, e.g. refs/heads/main.")),
		mcp.WithInteger("list_limit", mcp.Description("Max results (default 100, max 1000).")),
	)
	s.AddTool(listBuilds, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		args := readArgs(req)
		definitionIDs, status := args.str("definition_ids"), args.str("status_filter")
		result, branch := args.str("result_filter"), args.str("branch_name")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		items, more, err := c.ListBuilds(ctx, project, definitionIDs, status, result, branch, limitOf(req))
		if err != nil {
			return errResult("list_builds(project=%q): %v", project, err), nil
		}
		return pagedResult("builds", items, more)
	})

	// get_build
	getBuild := mcp.NewTool("get_build",
		mcp.WithDescription("Get full details of a single build/pipeline run."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("build_id", mcp.Required(), mcp.Description("Numeric build run ID.")),
	)
	s.AddTool(getBuild, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		buildID, err := req.RequireInt("build_id")
		if err != nil {
			return errResult("build_id is required and must be an integer"), nil
		}
		build, err := c.GetBuild(ctx, project, buildID)
		if err != nil {
			return errResult("get_build(project=%q, build_id=%d): %v", project, buildID, err), nil
		}
		return jsonResult(build)
	})

	// get_build_timeline
	getTimeline := mcp.NewTool("get_build_timeline",
		mcp.WithDescription("Get the build timeline (stages -> jobs -> tasks with state/result and each record's log id). The multi-stage YAML view."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("build_id", mcp.Required(), mcp.Description("Numeric build run ID.")),
	)
	s.AddTool(getTimeline, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		buildID, err := req.RequireInt("build_id")
		if err != nil {
			return errResult("build_id is required and must be an integer"), nil
		}
		tl, err := c.GetBuildTimeline(ctx, project, buildID)
		if err != nil {
			return errResult("get_build_timeline(project=%q, build_id=%d): %v", project, buildID, err), nil
		}
		return jsonResult(tl)
	})

	// get_build_logs
	getLogs := mcp.NewTool("get_build_logs",
		mcp.WithDescription("List the log files attached to a build (the index to drill into with get_build_log)."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("build_id", mcp.Required(), mcp.Description("Numeric build run ID.")),
	)
	s.AddTool(getLogs, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		buildID, err := req.RequireInt("build_id")
		if err != nil {
			return errResult("build_id is required and must be an integer"), nil
		}
		items, err := c.ListBuildLogs(ctx, project, buildID)
		if err != nil {
			return errResult("get_build_logs(project=%q, build_id=%d): %v", project, buildID, err), nil
		}
		return listResult("logs", items)
	})

	// get_build_log
	getLog := mcp.NewTool("get_build_log",
		mcp.WithDescription("Fetch the text of one build log, optionally a server-side line range. Truncated to the configured byte cap; use tail_lines for the end of a long log."),
		mcp.WithString("project", mcp.Required(), mcp.Description("Project name or GUID.")),
		mcp.WithInteger("build_id", mcp.Required(), mcp.Description("Numeric build run ID.")),
		mcp.WithInteger("log_id", mcp.Required(), mcp.Description("Log ID from get_build_logs.")),
		mcp.WithInteger("start_line", mcp.Description("1-indexed first line (server-side).")),
		mcp.WithInteger("end_line", mcp.Description("Inclusive last line (server-side).")),
		mcp.WithInteger("tail_lines", mcp.Description("Return only the last N lines, where errors usually are.")),
	)
	s.AddTool(getLog, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := requireProject(req)
		if err != nil {
			return errResult("%v", err), nil
		}
		buildID, err := req.RequireInt("build_id")
		if err != nil {
			return errResult("build_id is required and must be an integer"), nil
		}
		logID, err := req.RequireInt("log_id")
		if err != nil {
			return errResult("log_id is required and must be an integer"), nil
		}
		args := readArgs(req)
		startLine, endLine, tailLines := args.num("start_line"), args.num("end_line"), args.num("tail_lines")
		if args.err != nil {
			return errResult("%v", args.err), nil
		}
		content, truncated, err := c.GetBuildLog(ctx, project, buildID, logID, startLine, endLine, tailLines)
		if err != nil {
			return errResult("get_build_log(project=%q, build_id=%d, log_id=%d): %v", project, buildID, logID, err), nil
		}
		return jsonResult(map[string]any{
			"build_id":     buildID,
			"log_id":       logID,
			"content":      content,
			"is_truncated": truncated,
		})
	})
}
