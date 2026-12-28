package azdo

import (
	"context"
	"encoding/json"
	"fmt"
)

// ListBuildDefinitions lists build/YAML pipeline definitions in a project.
func (c *Client) ListBuildDefinitions(ctx context.Context, project, name, path, processType string, includeAllProperties bool, limit int) (rawItems, bool, error) {
	u := c.projectURL(project, "build/definitions")
	u = addQuery(u, "name", name)
	u = addQuery(u, "path", path)
	u = addQuery(u, "processType", processType)
	if includeAllProperties {
		u = addQuery(u, "includeAllProperties", "true")
	}
	return getAllPaged[json.RawMessage](ctx, c, u, c.apiVersion, limit)
}

// GetBuildDefinition returns the full definition (incl. process/yamlFilename,
// repository) — the reliable way to tell a YAML pipeline from a classic one.
func (c *Client) GetBuildDefinition(ctx context.Context, project string, definitionID int) (json.RawMessage, error) {
	u := c.projectURL(project, fmt.Sprintf("build/definitions/%d", definitionID))
	return c.doRaw(ctx, u, c.apiVersion)
}

// ListBuilds lists build runs in a project with optional filters. definitionIDs
// is a comma-separated list of definition IDs.
func (c *Client) ListBuilds(ctx context.Context, project, definitionIDs, statusFilter, resultFilter, branchName string, limit int) (rawItems, bool, error) {
	u := c.projectURL(project, "build/builds")
	u = addQuery(u, "definitions", definitionIDs)
	u = addQuery(u, "statusFilter", statusFilter)
	u = addQuery(u, "resultFilter", resultFilter)
	u = addQuery(u, "branchName", branchName)
	u = addQuery(u, "queryOrder", "finishTimeDescending")
	return getAllPaged[json.RawMessage](ctx, c, u, c.apiVersion, limit)
}

// GetBuild returns the full Build object for one run.
func (c *Client) GetBuild(ctx context.Context, project string, buildID int) (json.RawMessage, error) {
	u := c.projectURL(project, fmt.Sprintf("build/builds/%d", buildID))
	return c.doRaw(ctx, u, c.apiVersion)
}

// GetBuildTimeline returns the build timeline: stage/job/task records with state,
// result, and each record's log id (the multi-stage YAML view).
func (c *Client) GetBuildTimeline(ctx context.Context, project string, buildID int) (json.RawMessage, error) {
	u := c.projectURL(project, fmt.Sprintf("build/builds/%d/timeline", buildID))
	return c.doRaw(ctx, u, c.apiVersion)
}

// ListBuildLogs returns the log index for a build (id/type/lineCount/url per log).
func (c *Client) ListBuildLogs(ctx context.Context, project string, buildID int) (rawItems, error) {
	u := c.projectURL(project, fmt.Sprintf("build/builds/%d/logs", buildID))
	var env listEnvelope[json.RawMessage]
	if err := c.doJSON(ctx, u, c.apiVersion, &env); err != nil {
		return nil, err
	}
	return env.Value, nil
}

// GetBuildLog fetches one build log as text, optionally limited to a server-side
// line range (startLine/endLine, 1-indexed; pass 0 to omit) or to its last
// tailLines lines. The bool reports that the returned text is not the whole of
// what was asked for, or, with tailLines, not the whole log.
func (c *Client) GetBuildLog(ctx context.Context, project string, buildID, logID, startLine, endLine, tailLines int) (string, bool, error) {
	u := c.projectURL(project, fmt.Sprintf("build/builds/%d/logs/%d", buildID, logID))
	if startLine > 0 {
		u = addQuery(u, "startLine", fmt.Sprintf("%d", startLine))
	}
	if endLine > 0 {
		u = addQuery(u, "endLine", fmt.Sprintf("%d", endLine))
	}
	return c.doText(ctx, u, c.apiVersion, tailLines)
}
