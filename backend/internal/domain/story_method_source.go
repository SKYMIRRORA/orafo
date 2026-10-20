package domain

import (
	"encoding/json"
	"fmt"
	"time"
)

// StoryMethodSourceSelectionV1 is a new opt-in source family. It is never
// converted to FilmSourceSelectionV1 by inventing an outline command identity.
type StoryMethodSourceSelectionV1 struct {
	Kind                   string `json:"kind"`
	ScriptDocumentID       string `json:"scriptDocumentId"`
	ScriptRevision         int64  `json:"scriptRevision"`
	OriginOutlineCommandID string `json:"originOutlineCommandId,omitempty"`
}

func (s StoryMethodSourceSelectionV1) Validate() error {
	if !ValidProjectRecipeID(s.ScriptDocumentID) || s.ScriptRevision < 1 {
		return E("story_method_source_invalid", "请选择真实已保存剧本与修订")
	}
	switch s.Kind {
	case "outline-script":
		if !ValidProjectRecipeID(s.OriginOutlineCommandID) {
			return E("story_method_source_invalid", "起稿来源身份无效")
		}
	case "saved-script":
		if s.OriginOutlineCommandID != "" {
			return E("story_method_source_invalid", "已存剧本入口不能伪造起稿来源")
		}
	default:
		return E("story_method_source_invalid", "不支持此剧本来源类型")
	}
	return nil
}
func (s *StoryMethodSourceSelectionV1) UnmarshalJSON(b []byte) error {
	type plain StoryMethodSourceSelectionV1
	var v plain
	if e := StrictFilmJSON(b, &v, []string{"kind", "scriptDocumentId", "scriptRevision"}); e != nil {
		return E("story_method_source_invalid", e.Error())
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(b, &fields); e != nil {
		return e
	}
	if v.Kind == "saved-script" {
		if _, ok := fields["originOutlineCommandId"]; ok {
			return E("story_method_source_invalid", "已存稿不接受起稿命令字段")
		}
	}
	*s = StoryMethodSourceSelectionV1(v)
	return s.Validate()
}

type StoryMethodSourceScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type StoryMethodSourcePreviewRequestV1 struct {
	SchemaVersion int                          `json:"schemaVersion"`
	BranchID      string                       `json:"branchId"`
	Source        StoryMethodSourceSelectionV1 `json:"source"`
}

func (r StoryMethodSourcePreviewRequestV1) Validate() error {
	if r.SchemaVersion != 1 || !ValidProjectRecipeID(r.BranchID) {
		return E("story_method_source_invalid", "剧本来源范围无效")
	}
	return r.Source.Validate()
}

type StoryMethodSourceCaptureRequestV1 struct {
	SchemaVersion          int                          `json:"schemaVersion"`
	SourceID               string                       `json:"sourceId"`
	BranchID               string                       `json:"branchId"`
	Source                 StoryMethodSourceSelectionV1 `json:"source"`
	ExpectedSnapshotDigest string                       `json:"expectedSnapshotDigest"`
}

func (r StoryMethodSourceCaptureRequestV1) Validate() error {
	if !ValidProjectRecipeID(r.SourceID) || !ValidSHA256(r.ExpectedSnapshotDigest) {
		return E("story_method_source_invalid", "固定来源身份或原预览摘要无效")
	}
	return (StoryMethodSourcePreviewRequestV1{r.SchemaVersion, r.BranchID, r.Source}).Validate()
}
func (r *StoryMethodSourcePreviewRequestV1) UnmarshalJSON(b []byte) error {
	type plain StoryMethodSourcePreviewRequestV1
	var v plain
	if e := StrictFilmJSON(b, &v, []string{"schemaVersion", "branchId", "source"}); e != nil {
		return E("story_method_source_invalid", e.Error())
	}
	*r = StoryMethodSourcePreviewRequestV1(v)
	return r.Validate()
}
func (r *StoryMethodSourceCaptureRequestV1) UnmarshalJSON(b []byte) error {
	type plain StoryMethodSourceCaptureRequestV1
	var v plain
	if e := StrictFilmJSON(b, &v, []string{"schemaVersion", "sourceId", "branchId", "source", "expectedSnapshotDigest"}); e != nil {
		return E("story_method_source_invalid", e.Error())
	}
	*r = StoryMethodSourceCaptureRequestV1(v)
	return r.Validate()
}

type StoryMethodEntityV1 struct {
	ID         string `json:"id"`
	Revision   int64  `json:"revision"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	Properties Row    `json:"properties"`
}
type StoryMethodRevisionProofV1 struct {
	RevisionID     string `json:"revisionId"`
	CommandID      string `json:"commandId"`
	ActorID        string `json:"actorId"`
	SnapshotSHA256 string `json:"snapshotSHA256"`
	ProofKind      string `json:"proofKind"`
}
type StoryMethodOutlineProofV1 struct {
	CommandID   string `json:"commandId"`
	PlanSHA256  string `json:"planSHA256"`
	InputDigest string `json:"inputDigest"`
}
type StoryMethodLinkedTakeV1 struct {
	TakeID       string `json:"takeId"`
	TakeRevision int64  `json:"takeRevision"`
	EntityID     string `json:"entityId"`
	AssetID      string `json:"assetId"`
	SHA256       string `json:"sha256"`
	MIME         string `json:"mime"`
	Size         int64  `json:"size"`
}
type StoryMethodShotSourceV1 struct {
	Entity                 StoryMethodEntityV1       `json:"entity"`
	Requirements           []ScriptRequirement       `json:"requirements"`
	Links                  []ScriptLink              `json:"links"`
	LinkedTakes            []StoryMethodLinkedTakeV1 `json:"linkedTakes"`
	CoverageReviewRequired bool                      `json:"coverageReviewRequired"`
}
type StoryMethodSourceIssueV1 struct {
	Code           string `json:"code"`
	Message        string `json:"message"`
	EntityID       string `json:"entityId"`
	RequirementID  string `json:"requirementId"`
	LinkID         string `json:"linkId"`
	BlocksShotWork bool   `json:"blocksShotWork"`
}
type StoryMethodSourceSnapshotV1 struct {
	SchemaVersion          int                          `json:"schemaVersion"`
	Kind                   string                       `json:"kind"`
	Identity               FilmIdentityV1               `json:"identity"`
	Source                 StoryMethodSourceSelectionV1 `json:"source"`
	ScriptEntity           StoryMethodEntityV1          `json:"scriptEntity"`
	Document               ScriptDocument               `json:"document"`
	Original               ScriptOriginal               `json:"original"`
	RevisionProof          StoryMethodRevisionProofV1   `json:"revisionProof"`
	OutlineProof           *StoryMethodOutlineProofV1   `json:"outlineProof"`
	OrderedShots           []StoryMethodShotSourceV1    `json:"orderedShots"`
	ReferencedEntities     []StoryMethodEntityV1        `json:"referencedEntities"`
	ReadResources          []FilmResourceVersionV1      `json:"readResources"`
	MissingItems           []StoryMethodSourceIssueV1   `json:"missingItems"`
	ReadyForShotWork       bool                         `json:"readyForShotWork"`
	CoverageReviewRequired bool                         `json:"coverageReviewRequired"`
}

func StoryMethodSnapshotDigest(v StoryMethodSourceSnapshotV1) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	if len(b) > 6*1024*1024 {
		return "", E("story_method_source_invalid", "剧本来源快照过大，请先分拆作品")
	}
	return ScriptHash(string(b)), nil
}

type StoryMethodSourcePreviewV1 struct {
	SchemaVersion  int                               `json:"schemaVersion"`
	Kind           string                            `json:"kind"`
	Scope          StoryMethodSourceScopeV1          `json:"scope"`
	Request        StoryMethodSourcePreviewRequestV1 `json:"request"`
	Snapshot       StoryMethodSourceSnapshotV1       `json:"snapshot"`
	SnapshotDigest string                            `json:"snapshotDigest"`
}
type StoryMethodSourceReceiptV1 struct {
	SchemaVersion    int                                `json:"schemaVersion"`
	Kind             string                             `json:"kind"`
	State            string                             `json:"state"`
	Scope            StoryMethodSourceScopeV1           `json:"scope"`
	SourceID         string                             `json:"sourceId"`
	Request          *StoryMethodSourceCaptureRequestV1 `json:"request"`
	CanonicalRequest string                             `json:"canonicalRequest"`
	RequestHash      string                             `json:"requestHash"`
	Snapshot         *StoryMethodSourceSnapshotV1       `json:"snapshot"`
	SnapshotDigest   string                             `json:"snapshotDigest"`
	Code             string                             `json:"code"`
	Message          string                             `json:"message"`
	RecordedAt       *time.Time                         `json:"recordedAt"`
}
type StoryMethodSourceProjectionV1 struct {
	SchemaVersion  int                         `json:"schemaVersion"`
	Kind           string                      `json:"kind"`
	SourceID       string                      `json:"sourceId"`
	Identity       FilmIdentityV1              `json:"identity"`
	Snapshot       StoryMethodSourceSnapshotV1 `json:"snapshot"`
	SnapshotDigest string                      `json:"snapshotDigest"`
	RecordedAt     time.Time                   `json:"recordedAt"`
}

func StoryMethodSourceCanonical(scope StoryMethodSourceScopeV1, request StoryMethodSourceCaptureRequestV1) (string, string, error) {
	if e := request.Validate(); e != nil {
		return "", "", e
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID} {
		if !ValidProjectRecipeID(id) {
			return "", "", fmt.Errorf("invalid source scope")
		}
	}
	if scope.BranchID != request.BranchID {
		return "", "", fmt.Errorf("source branch mismatch")
	}
	raw, e := json.Marshal(struct {
		Scope   StoryMethodSourceScopeV1          `json:"scope"`
		Request StoryMethodSourceCaptureRequestV1 `json:"request"`
	}{scope, request})
	return string(raw), ScriptHash(string(raw)), e
}
