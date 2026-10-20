package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

const PaperExistingApply = "paperEdit.existing.apply"
const PaperExistingUndo = "paperEdit.existing.undo"
const PaperExistingCompiler = "orafo-paper-existing-v1"

// The command identity is allocated before preview. Every split identity is a
// deterministic descendant of it; retrying never allocates a second usage.
type PaperExistingRequest struct {
	SchemaVersion      int                      `json:"schemaVersion"`
	CommandID          string                   `json:"commandId"`
	BranchID           string                   `json:"branchId"`
	TargetUsageID      string                   `json:"targetUsageId"`
	TranscriptID       string                   `json:"transcriptId"`
	TranscriptRevision int64                    `json:"transcriptRevision"`
	SegmentID          string                   `json:"segmentId"`
	Mode               string                   `json:"mode"`
	TrackIDs           []string                 `json:"trackIds"`
	Companions         []PaperExistingCompanion `json:"companions"`
}
type PaperExistingCompanion struct {
	UsageID  string `json:"usageId"`
	Strategy string `json:"strategy"` // keep-absolute or follow-cut, never inferred.
}
type PaperExistingScope struct {
	WorkspaceID      string `json:"workspaceId"`
	ActorID          string `json:"actorId"`
	ProjectID        string `json:"projectId"`
	BranchID         string `json:"branchId"`
	TimelineID       string `json:"timelineId"`
	ProjectRevision  int64  `json:"projectRevision"`
	BranchRevision   int64  `json:"branchRevision"`
	TimelineRevision int64  `json:"timelineRevision"`
}
type PaperExistingSource struct {
	TranscriptID       string `json:"transcriptId"`
	TranscriptRevision int64  `json:"transcriptRevision"`
	TranscriptDigest   string `json:"transcriptDigest"`
	EntityID           string `json:"entityId"`
	TakeID             string `json:"takeId"`
	AssetID            string `json:"assetId"`
	SHA256             string `json:"sha256"`
	Size               int64  `json:"size"`
	MimeType           string `json:"mimeType"`
	DurationTick       int64  `json:"durationTick"`
}
type PaperExistingCut struct {
	SegmentID       string `json:"segmentId"`
	Text            string `json:"text"`
	SourceStartTick int64  `json:"sourceStartTick"`
	SourceEndTick   int64  `json:"sourceEndTick"`
	StartTick       int64  `json:"startTick"`
	EndTick         int64  `json:"endTick"`
	Timebase        int64  `json:"timebase"`
}
type PaperExistingPosition struct {
	UsageID         string `json:"usageId"`
	TrackID         string `json:"trackId"`
	StartTick       int64  `json:"startTick"`
	EndTick         int64  `json:"endTick"`
	SourceStartTick int64  `json:"sourceStartTick"`
	SourceEndTick   int64  `json:"sourceEndTick"`
}
type PaperExistingEffect struct {
	UsageID  string                  `json:"usageId"`
	EntityID string                  `json:"entityId"`
	Label    string                  `json:"label"`
	Action   string                  `json:"action"` // keep, move, trim, split, delete
	Reason   string                  `json:"reason"` // target, companion, selected-track
	Before   PaperExistingPosition   `json:"before"`
	After    []PaperExistingPosition `json:"after"`
}
type PaperExistingDiagnostic struct {
	Code       string `json:"code"`
	ResourceID string `json:"resourceId"`
	Message    string `json:"message"`
}
type PaperExistingPlan struct {
	Kind                       string                    `json:"kind"`
	SchemaVersion              int                       `json:"schemaVersion"`
	CompilerVersion            string                    `json:"compilerVersion"`
	Scope                      PaperExistingScope        `json:"scope"`
	Request                    PaperExistingRequest      `json:"request"`
	Source                     PaperExistingSource       `json:"source"`
	Cut                        PaperExistingCut          `json:"cut"`
	Effects                    []PaperExistingEffect     `json:"effects"`
	Changes                    []Change                  `json:"changes"`
	Diagnostics                []PaperExistingDiagnostic `json:"diagnostics"`
	RemovedTargetDurationTick  int64                     `json:"removedTargetDurationTick"`
	ProgramDurationBeforeTick  int64                     `json:"programDurationBeforeTick"`
	ProgramDurationAfterTick   int64                     `json:"programDurationAfterTick"`
	ActualProgramDurationDelta int64                     `json:"actualProgramDurationDelta"`
	InputDigest                string                    `json:"inputDigest"`
	Digest                     string                    `json:"digest"`
}
type PaperExistingPreview struct {
	Plan              PaperExistingPlan `json:"plan"`
	CommandScope      Scope             `json:"commandScope"`
	ExpectedRevisions map[string]int64  `json:"expectedRevisions"`
}
type PaperExistingUndoRequest struct {
	SchemaVersion     int    `json:"schemaVersion"`
	CommandID         string `json:"commandId"`
	BranchID          string `json:"branchId"`
	OriginalCommandID string `json:"originalCommandId"`
}
type PaperExistingUndoPlan struct {
	Kind               string                   `json:"kind"`
	SchemaVersion      int                      `json:"schemaVersion"`
	CompilerVersion    string                   `json:"compilerVersion"`
	Scope              PaperExistingScope       `json:"scope"`
	Request            PaperExistingUndoRequest `json:"request"`
	OriginalPlanDigest string                   `json:"originalPlanDigest"`
	Changes            []Change                 `json:"changes"`
	Digest             string                   `json:"digest"`
}
type PaperExistingUndoPreview struct {
	Plan              PaperExistingUndoPlan `json:"plan"`
	CommandScope      Scope                 `json:"commandScope"`
	ExpectedRevisions map[string]int64      `json:"expectedRevisions"`
}

func PaperExistingHash(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ValidatePaperExistingRequest(r PaperExistingRequest) error {
	if r.SchemaVersion != 1 || r.TranscriptRevision < 1 || (r.Mode != "gap" && r.Mode != "ripple") {
		return E("invalid_argument", "需要固定转录版本以及 gap 或 ripple 时间策略")
	}
	for _, id := range []string{r.CommandID, r.BranchID, r.TargetUsageID, r.TranscriptID, r.SegmentID} {
		if !ValidProjectRecipeID(id) {
			return E("invalid_argument", "纸剪身份需要规范 UUID")
		}
	}
	if r.TrackIDs == nil || r.Companions == nil || len(r.TrackIDs) > 100 || len(r.Companions) > 5000 {
		return E("invalid_argument", "轨道与伴随使用必须明确列出，不能为空值或超出范围")
	}
	if r.Mode == "gap" && len(r.TrackIDs) != 0 || r.Mode == "ripple" && len(r.TrackIDs) == 0 {
		return E("invalid_argument", "保留空隙不接受波纹轨道；收拢必须明确选择轨道")
	}
	seen := map[string]bool{}
	for _, id := range r.TrackIDs {
		if !ValidProjectRecipeID(id) || seen[id] {
			return E("invalid_argument", "轨道身份无效或重复")
		}
		seen[id] = true
	}
	seen = map[string]bool{}
	for _, c := range r.Companions {
		if !ValidProjectRecipeID(c.UsageID) || c.UsageID == r.TargetUsageID || seen[c.UsageID] || (c.Strategy != "keep-absolute" && c.Strategy != "follow-cut") {
			return E("invalid_argument", "伴随使用需要唯一身份和明确保留或跟随策略")
		}
		seen[c.UsageID] = true
	}
	return nil
}

// Canonical order is part of this new family only; old command fingerprints are unchanged.
func CanonicalPaperExistingRequest(r PaperExistingRequest) PaperExistingRequest {
	r.TrackIDs = append([]string{}, r.TrackIDs...)
	r.Companions = append([]PaperExistingCompanion{}, r.Companions...)
	sort.Strings(r.TrackIDs)
	sort.Slice(r.Companions, func(i, j int) bool { return r.Companions[i].UsageID < r.Companions[j].UsageID })
	return r
}
