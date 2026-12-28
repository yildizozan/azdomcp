package azdo

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ListReleaseDefinitions lists classic Release Management definitions in a project.
func (c *Client) ListReleaseDefinitions(ctx context.Context, project, searchText string, limit int) (rawItems, bool, error) {
	u := c.projectURL(project, "release/definitions")
	u = addQuery(u, "searchText", searchText)
	return getAllPaged[json.RawMessage](ctx, c, u, c.releaseCoreAPIVersion, limit)
}

// GetReleaseDefinition returns one release definition. expand is an optional
// ReleaseDefinitionExpands value (e.g. artifacts, environments).
func (c *Client) GetReleaseDefinition(ctx context.Context, project string, definitionID int, expand string) (json.RawMessage, error) {
	u := c.projectURL(project, fmt.Sprintf("release/definitions/%d", definitionID))
	u = addQuery(u, "$expand", expand)
	return c.doRaw(ctx, u, c.releaseCoreAPIVersion)
}

// ListReleases lists releases in a project, optionally filtered by definition/status.
func (c *Client) ListReleases(ctx context.Context, project string, definitionID int, statusFilter string, limit int) (rawItems, bool, error) {
	u := c.projectURL(project, "release/releases")
	if definitionID > 0 {
		u = addQuery(u, "definitionId", fmt.Sprintf("%d", definitionID))
	}
	if !strings.EqualFold(statusFilter, "All") {
		u = addQuery(u, "statusFilter", statusFilter)
	}
	u = addQuery(u, "queryOrder", "descending")
	return getAllPaged[json.RawMessage](ctx, c, u, c.releaseCoreAPIVersion, limit)
}

// GetRelease returns one release with tasks expanded ($expand=tasks per
// SingleReleaseExpands), exposing environments -> deploy phases -> tasks with
// each task's integer id and server-provided logUrl.
func (c *Client) GetRelease(ctx context.Context, project string, releaseID int) (json.RawMessage, error) {
	u := c.projectURL(project, fmt.Sprintf("release/releases/%d", releaseID))
	u = addQuery(u, "$expand", "tasks")
	return c.doRaw(ctx, u, c.releaseCoreAPIVersion)
}

// GetReleaseTaskLog fetches one release task's log text. The most robust path is
// to pass logURL (the server-returned ReleaseTask.logUrl from GetRelease); when it
// is empty, the documented path is built from the *integer* environment, deploy
// phase, and task IDs. A logURL that is not a log of this release on the
// configured server is rejected, because the request carries the PAT. The bool
// reports truncation; tailLines > 0 returns the last lines instead of the start.
func (c *Client) GetReleaseTaskLog(ctx context.Context, project string, releaseID, environmentID, phaseID, taskID int, logURL string, tailLines int) (string, bool, error) {
	u := logURL
	if u == "" {
		u = c.projectURL(project, fmt.Sprintf(
			"release/releases/%d/environments/%d/deployPhases/%d/tasks/%d/logs",
			releaseID, environmentID, phaseID, taskID))
	} else if err := c.checkLogURL(u, releaseID); err != nil {
		return "", false, fmt.Errorf("log_url rejected: %w; use environment_id, phase_id and task_id instead", err)
	}
	return c.doText(ctx, u, c.releaseLogAPIVersion, tailLines)
}

// GetReleaseLogsZip downloads the aggregate release-logs ZIP and returns a bounded
// manifest (never raw bytes). It enforces the download-size and entry-count caps.
// Entries are only listed, never decompressed.
func (c *Client) GetReleaseLogsZip(ctx context.Context, project string, releaseID int) (*ZipManifest, error) {
	u := c.projectURL(project, fmt.Sprintf("release/releases/%d/logs", releaseID))
	resp, err := c.doRequest(ctx, u, c.releaseLogAPIVersion, "application/zip")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	m := &ZipManifest{
		Mode:    "aggregate",
		Entries: []ZipEntry{},
		Note:    "call get_release_logs again with environment_id/phase_id/task_id (or log_url from get_release) for the full text of a single task",
	}
	if resp.StatusCode == http.StatusNoContent {
		return m, nil
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.zipMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download release logs zip: %w", err)
	}
	if int64(len(data)) > c.zipMaxBytes {
		return nil, fmt.Errorf("release logs zip exceeds AZDO_ZIP_MAX_BYTES (%d bytes); fetch individual task logs via get_release + log_url instead", c.zipMaxBytes)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open release logs zip: %w", err)
	}
	for _, f := range zr.File {
		if len(m.Entries) >= c.zipMaxEntries {
			m.Truncated = true
			break
		}
		m.Entries = append(m.Entries, ZipEntry{Name: f.Name, SizeBytes: f.UncompressedSize64})
	}
	return m, nil
}
