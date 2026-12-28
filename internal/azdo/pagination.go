package azdo

import (
	"context"
	"net/http"
	"strconv"
)

// getAllPaged fetches a list endpoint, following the x-ms-continuationtoken
// response header (cursor pagination — more reliable on-prem than $skip/$top),
// and stops once `limit` items are collected. limit <= 0 means "first page only".
// The bool reports that the list may be incomplete: the server offered another
// page, or the limit was reached (the server does not always say).
func getAllPaged[T any](ctx context.Context, c *Client, rawURL, apiVersion string, limit int) ([]T, bool, error) {
	const maxPages = 100
	var out []T
	cont := ""
	seen := map[string]struct{}{}
	budget := c.jsonMaxBytes
	for page := 0; page < maxPages; page++ {
		u := rawURL
		if cont != "" {
			u = addQuery(u, "continuationToken", cont)
		}
		if limit > 0 {
			u = addQuery(u, "$top", strconv.Itoa(pageSize(limit-len(out))))
		}

		resp, err := c.doRequest(ctx, u, apiVersion, "application/json")
		if err != nil {
			return nil, false, err
		}
		if resp.StatusCode == http.StatusNoContent {
			resp.Body.Close()
			cont = ""
			break
		}
		var env listEnvelope[T]
		derr := c.decodeJSON(resp.Body, &budget, &env)
		cont = resp.Header.Get("x-ms-continuationtoken")
		resp.Body.Close()
		if derr != nil {
			return nil, false, derr
		}

		out = append(out, env.Value...)
		if cont == "" || limit <= 0 || len(out) >= limit {
			break
		}
		if _, dup := seen[cont]; dup {
			break
		}
		seen[cont] = struct{}{}
	}
	more := cont != "" || (limit > 0 && len(out) >= limit)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, more, nil
}

// pageSize clamps a requested limit to the ADO per-page maximum.
func pageSize(limit int) int {
	const maxPage = 1000
	if limit > maxPage {
		return maxPage
	}
	return limit
}
