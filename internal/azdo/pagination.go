package azdo

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// getAllPaged fetches a list endpoint, following the x-ms-continuationtoken
// response header (cursor pagination — more reliable on-prem than $skip/$top),
// and stops once `limit` items are collected. limit <= 0 means "first page only".
func getAllPaged[T any](ctx context.Context, c *Client, rawURL, apiVersion string, limit int) ([]T, error) {
	var out []T
	cont := ""
	for {
		u := rawURL
		if cont != "" {
			u = addQuery(u, "continuationToken", cont)
		}
		if limit > 0 {
			u = addQuery(u, "$top", strconv.Itoa(pageSize(limit)))
		}

		resp, err := c.doRequest(ctx, u, apiVersion, "application/json")
		if err != nil {
			return nil, err
		}
		var env listEnvelope[T]
		derr := json.NewDecoder(resp.Body).Decode(&env)
		cont = resp.Header.Get("x-ms-continuationtoken")
		resp.Body.Close()
		if derr != nil {
			return nil, fmt.Errorf("decode list: %w", derr)
		}

		out = append(out, env.Value...)
		if cont == "" || (limit > 0 && len(out) >= limit) {
			break
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// pageSize clamps a requested limit to the ADO per-page maximum.
func pageSize(limit int) int {
	const maxPage = 1000
	if limit > maxPage {
		return maxPage
	}
	return limit
}
