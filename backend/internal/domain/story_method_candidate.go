package domain

type StoryMethodCandidateRequestV1 struct {
	Action StoryMethodActionIdentityV1 `json:"action"`
	RunID  string                      `json:"runId"`
	TakeID string                      `json:"takeId"`
}
type StoryMethodCandidateCheckV1 struct {
	SchemaVersion int                           `json:"schemaVersion"`
	Kind          string                        `json:"kind"`
	Scope         StoryMethodSourceScopeV1      `json:"scope"`
	Request       StoryMethodCandidateRequestV1 `json:"request"`
	InputDigest   string                        `json:"inputDigest"`
	Role          string                        `json:"role"`
	AssetID       string                        `json:"assetId"`
	SHA256        string                        `json:"sha256"`
	MIME          string                        `json:"mimeType"`
	Size          int64                         `json:"size"`
	Width         int                           `json:"width"`
	Height        int                           `json:"height"`
	DurationMS    int64                         `json:"durationMs"`
	Checks        []string                      `json:"checks"`
	Ready         bool                          `json:"ready"`
	Digest        string                        `json:"digest"`
	ImportedFrom  *StoryMethodImportSourceV1    `json:"importedFrom,omitempty"`
}
