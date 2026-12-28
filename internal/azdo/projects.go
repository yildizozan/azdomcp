package azdo

import (
	"context"
	"encoding/json"
)

// ListProjects lists projects in the collection. stateFilter is one of
// wellFormed|all|deleted|createPending (empty = server default).
func (c *Client) ListProjects(ctx context.Context, stateFilter string, limit int) (rawItems, bool, error) {
	u := c.collectionURL("projects")
	u = addQuery(u, "stateFilter", stateFilter)
	return getAllPaged[json.RawMessage](ctx, c, u, c.apiVersion, limit)
}
