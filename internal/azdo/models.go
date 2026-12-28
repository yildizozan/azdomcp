package azdo

import "encoding/json"

// listEnvelope is the standard Azure DevOps list response shape: {count, value:[...]}.
// Items are kept as json.RawMessage so the full server object is forwarded to the
// model without lossy struct mapping.
type listEnvelope[T any] struct {
	Count int `json:"count"`
	Value []T `json:"value"`
}

// ErrorResponse is the ADO error body shape returned on 4xx/5xx.
type ErrorResponse struct {
	Message   string `json:"message"`
	TypeKey   string `json:"typeKey"`
	ErrorCode int    `json:"errorCode"`
}

// ZipEntry describes one file inside an aggregate release-logs ZIP.
type ZipEntry struct {
	Name      string `json:"name"`
	SizeBytes uint64 `json:"size_bytes"`
}

// ZipManifest is returned instead of raw ZIP bytes for aggregate release logs.
type ZipManifest struct {
	Mode      string     `json:"mode"`
	Entries   []ZipEntry `json:"entries"`
	Truncated bool       `json:"is_truncated"`
	Note      string     `json:"note"`
}

// rawItems is a convenience alias for a forwarded list of objects.
type rawItems = []json.RawMessage
