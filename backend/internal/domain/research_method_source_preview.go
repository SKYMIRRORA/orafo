package domain

import "encoding/json"

type ResearchMethodScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type ResearchMethodSourcePreviewRequestV1 struct {
	SchemaVersion int                         `json:"schemaVersion"`
	BranchID      string                      `json:"branchId"`
	Sources       []ResearchMethodSourceRefV1 `json:"sources"`
	NoSources     bool                        `json:"noSources"`
}
type ResearchMethodSourceProofV1 struct {
	SourceID         string              `json:"sourceId"`
	Kind             string              `json:"kind"`
	ScriptRevisionID string              `json:"scriptRevisionId,omitempty"`
	ScriptCommandID  string              `json:"scriptCommandId,omitempty"`
	SnapshotSHA256   string              `json:"snapshotSha256,omitempty"`
	AssetUseRecord   *AssetUseRecord     `json:"assetUseRecord,omitempty"`
	UseEvaluation    *AssetUseEvaluation `json:"useEvaluation,omitempty"`
}
type ResearchMethodSourcePreviewV1 struct {
	SchemaVersion int                              `json:"schemaVersion"`
	Scope         ResearchMethodScopeV1            `json:"scope"`
	Sources       []ResearchMethodSourceSnapshotV1 `json:"sources"`
	Proofs        []ResearchMethodSourceProofV1    `json:"proofs"`
	NoSources     bool                             `json:"noSources"`
	Digest        string                           `json:"digest"`
}
type ResearchMethodOriginalPageV1 struct {
	SchemaVersion   int    `json:"schemaVersion"`
	SourceID        string `json:"sourceId"`
	OriginalSHA256  string `json:"originalSha256"`
	TextSHA256      string `json:"textSha256"`
	BOMRemoved      bool   `json:"bomRemoved"`
	OffsetUnit      string `json:"offsetUnit"`
	Start           int    `json:"start"`
	End             int    `json:"end"`
	TotalCharacters int    `json:"totalCharacters"`
	Text            string `json:"text"`
	NextStart       *int   `json:"nextStart"`
}
type ResearchMethodOriginalPageRequestV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	BranchID      string                    `json:"branchId"`
	Source        ResearchMethodSourceRefV1 `json:"source"`
	Start         int                       `json:"start"`
	Limit         int                       `json:"limit"`
}

func (v *ResearchMethodSourcePreviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodSourcePreviewRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "branchId", "sources", "noSources"}, nil)
}
func (v *ResearchMethodOriginalPageRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodOriginalPageRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "branchId", "source", "start", "limit"}, nil)
}

// Keep encoding/json a direct dependency here so schema/request implementations
// agree on JSON representation rather than relying on a string parser.
var _ json.Unmarshaler = (*ResearchMethodSourcePreviewRequestV1)(nil)
