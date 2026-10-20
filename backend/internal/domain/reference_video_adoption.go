package domain

import (
	"encoding/json"
	"math"
)

const ReferenceVideoAdoptCommand = "reference-video.shots.adopt"
const ReferenceVideoUndoCommand = "reference-video.shots.undo"

// Placements describe new canvas objects only. No timeline position is implied.
type ReferenceVideoShotPlacementV1 struct {
	SegmentID string  `json:"segmentId"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

func (v *ReferenceVideoShotPlacementV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoShotPlacementV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"segmentId", "x", "y"}); e != nil {
		return e
	}
	*v = ReferenceVideoShotPlacementV1(p)
	if !ValidID(v.SegmentID) || math.IsNaN(v.X) || math.IsInf(v.X, 0) || math.IsNaN(v.Y) || math.IsInf(v.Y, 0) || math.Abs(v.X) > 1e6 || math.Abs(v.Y) > 1e6 {
		return referenceInvalid("镜头落点无效")
	}
	return nil
}

type ReferenceVideoAdoptionRequestV1 struct {
	SchemaVersion          int                             `json:"schemaVersion"`
	CommandID              string                          `json:"commandId"`
	BranchID               string                          `json:"branchId"`
	ExpectedReviewRevision int64                           `json:"expectedReviewRevision"`
	ExpectedReviewDigest   string                          `json:"expectedReviewDigest"`
	Kind                   string                          `json:"kind"`
	Shots                  []ReferenceVideoShotPlacementV1 `json:"shots,omitempty"`
	OriginalCommandID      string                          `json:"originalCommandId,omitempty"`
	Reason                 string                          `json:"reason"`
}

func (v ReferenceVideoAdoptionRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidID(v.CommandID) || !ValidID(v.BranchID) || v.ExpectedReviewRevision < 1 || v.ExpectedReviewRevision >= 9007199254740991 || !ValidSHA256(v.ExpectedReviewDigest) || !referenceText(v.Reason, 1000, true) {
		return referenceInvalid("采用需完整身份、原分析版本及明确理由")
	}
	if v.Kind == "undo" {
		if !ValidID(v.OriginalCommandID) || v.OriginalCommandID == v.CommandID || v.Shots != nil {
			return referenceInvalid("撤回仅固定原采用命令")
		}
		return nil
	}
	if v.Kind != "adopt" || v.OriginalCommandID != "" || len(v.Shots) < 1 || len(v.Shots) > 32 {
		return referenceInvalid("请明确选择1至32个已保存镜头稿")
	}
	seen := map[string]bool{}
	for _, s := range v.Shots {
		b, _ := json.Marshal(s)
		var checked ReferenceVideoShotPlacementV1
		if e := json.Unmarshal(b, &checked); e != nil {
			return e
		}
		if seen[s.SegmentID] {
			return referenceInvalid("不能重复选择同一段")
		}
		seen[s.SegmentID] = true
	}
	return nil
}
func (v *ReferenceVideoAdoptionRequestV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoAdoptionRequestV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "commandId", "branchId", "expectedReviewRevision", "expectedReviewDigest", "kind", "reason"}); e != nil {
		return e
	}
	*v = ReferenceVideoAdoptionRequestV1(p)
	return v.Validate()
}

type ReferenceVideoAdoptionItemV1 struct {
	Segment  ReferenceVideoReviewSegmentV1 `json:"segment"`
	EntityID string                        `json:"entityId"`
	TakeID   string                        `json:"takeId"`
	AssetID  string                        `json:"assetId"`
}
type ReferenceVideoAdoptionPlanV1 struct {
	SchemaVersion      int                             `json:"schemaVersion"`
	Kind               string                          `json:"kind"`
	AnalysisID         string                          `json:"analysisId"`
	Request            ReferenceVideoAdoptionRequestV1 `json:"request"`
	Source             ReferenceVideoSourceV1          `json:"source"`
	Items              []ReferenceVideoAdoptionItemV1  `json:"items"`
	Changes            []Change                        `json:"changes"`
	CommandScope       Scope                           `json:"commandScope"`
	ExpectedRevisions  map[string]int64                `json:"expectedRevisions"`
	VolatileFields     []string                        `json:"volatileFields"`
	PrivateFields      []string                        `json:"privateFields"`
	RequiredEditLeases []LeaseResource                 `json:"requiredEditLeases"`
	Digest             string                          `json:"digest"`
}
type ReferenceVideoAdoptionSubmitV1 struct {
	Request    ReferenceVideoAdoptionRequestV1 `json:"request"`
	PlanDigest string                          `json:"planDigest"`
	Confirmed  bool                            `json:"confirmed"`
	EditLeases []EditLeaseProof                `json:"editLeases,omitempty"`
}

func (v *ReferenceVideoAdoptionSubmitV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoAdoptionSubmitV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"request", "planDigest", "confirmed"}); e != nil {
		return e
	}
	*v = ReferenceVideoAdoptionSubmitV1(p)
	return v.Validate()
}
func (v ReferenceVideoAdoptionSubmitV1) Validate() error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	if !v.Confirmed || !ValidSHA256(v.PlanDigest) {
		return referenceInvalid("采用前需明确确认当前完整预览")
	}
	return nil
}
