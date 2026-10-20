package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

const TextRevisionTool = "text.revision.preview"
const textRevisionWaitingOutcome = "text_revision_review_required"

type TextRevisionTargetSelection struct {
	Target           domain.TextRevisionTarget `json:"target"`
	ExpectedRevision int64                     `json:"expectedRevision"`
	BeforeSHA256     string                    `json:"beforeSHA256"`
}
type TextRevisionSelectionRequest struct {
	Targets        []TextRevisionTargetSelection `json:"targets"`
	SpeechSegments []domain.SpeechRevisionMark   `json:"speechSegments"`
}
type CreateTextRevisionRunRequest struct {
	RunID     string                       `json:"runId"`
	SessionID string                       `json:"sessionId"`
	BranchID  string                       `json:"branchId"`
	Goal      string                       `json:"goal"`
	Budget    Budget                       `json:"budget"`
	Selection TextRevisionSelectionRequest `json:"selection"`
}
type TextRevisionSelectionV1 struct {
	Kind          string                            `json:"kind"`
	SchemaVersion int                               `json:"schemaVersion"`
	Scope         domain.TextRevisionScope          `json:"scope"`
	Request       CreateTextRevisionRunRequest      `json:"request"`
	Sources       []domain.TextRevisionSource       `json:"sources"`
	SpeechSources []domain.TextRevisionSpeechSource `json:"speechSources"`
	SpeechOwners  []domain.TextRevisionSpeechOwner  `json:"speechOwners"`
	Digest        string                            `json:"digest"`
}
type TextRevisionProposal struct {
	Kind            string                    `json:"kind"`
	SchemaVersion   int                       `json:"schemaVersion"`
	ID              string                    `json:"id"`
	RunID           string                    `json:"runId"`
	PlanRevision    int64                     `json:"planRevision"`
	OperationID     string                    `json:"operationId"`
	ToolCallID      string                    `json:"toolCallId"`
	SelectionDigest string                    `json:"selectionDigest"`
	RequestHash     string                    `json:"requestHash"`
	Preview         data.TextRevisionPreview  `json:"preview"`
	ProposedCommand domain.Command            `json:"proposedCommand"`
	Binding         TextRevisionBinding       `json:"binding"`
	FrozenSelection TextRevisionSelectionView `json:"frozenSelection"`
	CreatedAt       time.Time                 `json:"createdAt"`
	Status          string                    `json:"status"`
}
type TextRevisionBinding struct {
	State     string     `json:"state"`
	CommandID *string    `json:"commandId"`
	BoundBy   *string    `json:"boundBy"`
	BoundAt   *time.Time `json:"boundAt"`
}
type TextRevisionProposalSummary struct {
	ProposalID         string `json:"proposalId"`
	PlanDigest         string `json:"planDigest"`
	SelectionDigest    string `json:"selectionDigest"`
	PlanRevision       int64  `json:"planRevision"`
	TargetCount        int    `json:"targetCount"`
	SpeechMarkCount    int    `json:"speechMarkCount"`
	RequiresUserReview bool   `json:"requiresUserReview"`
	Status             string `json:"status"`
}
type TextRevisionSourceLoader func(context.Context, pgx.Tx, domain.TextRevisionScope) ([]domain.TextRevisionSource, []domain.TextRevisionSpeechSource, []domain.TextRevisionSpeechOwner, error)
type TextRevisionPreviewer func(context.Context, Scope, domain.TextRevisionRequestV1) (data.TextRevisionPreview, error)

func (v *TextRevisionTargetSelection) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionTargetSelection
	return domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"target", "expectedRevision", "beforeSHA256"}, nil)
}
func (v *TextRevisionSelectionRequest) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionSelectionRequest
	return domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"targets", "speechSegments"}, nil)
}
func (v *CreateTextRevisionRunRequest) UnmarshalJSON(raw []byte) error {
	type plain CreateTextRevisionRunRequest
	if err := domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"runId", "sessionId", "branchId", "goal", "budget", "selection"}, nil); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	return domain.DecodeTextRevisionObjectStrict(fields["budget"], &v.Budget, []string{"maxSteps", "maxImages", "maxAudio", "maxVideos", "maxOutputTokens", "maxDurationSeconds"}, nil)
}
func textRevisionHash(v any) string {
	sum := sha256.Sum256(marshal(v))
	return hex.EncodeToString(sum[:])
}
func textRevisionUUID(v string) bool { id, err := uuid.Parse(v); return err == nil && id.String() == v }
func textRevisionTargetKey(v domain.TextRevisionTarget) string {
	return v.Kind + ":" + v.ResourceID + ":" + v.PartID
}
func normalizeTextRunRequest(scope Scope, in CreateTextRevisionRunRequest) (CreateTextRevisionRunRequest, domain.TextRevisionScope, error) {
	out := domain.TextRevisionScope{TextRevisionIdentity: domain.TextRevisionIdentity{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: in.BranchID, ActorID: scope.ActorID}, Targets: []domain.TextRevisionTarget{}, SpeechSegments: []domain.SpeechRevisionTarget{}}
	if !textRevisionUUID(in.RunID) || !textRevisionUUID(in.SessionID) || strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 32000 {
		return in, out, &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "需要规范 Run/Session 身份及明确目标"}
	}
	if err := in.Budget.Validate(); err != nil {
		return in, out, err
	}
	if in.Budget.MaxImages != 0 || in.Budget.MaxAudio != 0 || in.Budget.MaxVideos != 0 {
		return in, out, &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "文字提案不能授权媒体生成"}
	}
	for _, target := range in.Selection.Targets {
		out.Targets = append(out.Targets, target.Target)
		if target.ExpectedRevision < 1 || len(target.BeforeSHA256) != 64 {
			return in, out, &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "来源版本或 SHA 无效"}
		}
		if b, e := hex.DecodeString(target.BeforeSHA256); e != nil || len(b) != 32 || strings.ToLower(target.BeforeSHA256) != target.BeforeSHA256 {
			return in, out, &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "来源 SHA 必须为小写十六进制"}
		}
	}
	for _, mark := range in.Selection.SpeechSegments {
		out.SpeechSegments = append(out.SpeechSegments, mark.SpeechRevisionTarget)
		if mark.ExpectedRevision < 1 {
			return in, out, &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "配音版本无效"}
		}
	}
	var err error
	out, err = domain.NormalizeTextRevisionSelection(out)
	if err != nil {
		return in, out, runtimeDomainError(err)
	}
	in.Selection.Targets = append([]TextRevisionTargetSelection{}, in.Selection.Targets...)
	in.Selection.SpeechSegments = append([]domain.SpeechRevisionMark{}, in.Selection.SpeechSegments...)
	sort.Slice(in.Selection.Targets, func(i, j int) bool {
		return textRevisionTargetKey(in.Selection.Targets[i].Target) < textRevisionTargetKey(in.Selection.Targets[j].Target)
	})
	sort.Slice(in.Selection.SpeechSegments, func(i, j int) bool {
		return in.Selection.SpeechSegments[i].DocumentID+in.Selection.SpeechSegments[i].SegmentID < in.Selection.SpeechSegments[j].DocumentID+in.Selection.SpeechSegments[j].SegmentID
	})
	return in, out, nil
}
func (f TextRevisionSelectionV1) validate() error {
	copy := f
	copy.Digest = ""
	if f.Kind != "harness-text-selection" || f.SchemaVersion != 1 || f.Digest != textRevisionHash(copy) {
		return &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "固定选择记录不完整"}
	}
	return nil
}
func (p TextRevisionProposal) summary() TextRevisionProposalSummary {
	return TextRevisionProposalSummary{ProposalID: p.ID, PlanDigest: p.Preview.Plan.Digest, SelectionDigest: p.SelectionDigest, PlanRevision: p.PlanRevision, TargetCount: len(p.Preview.Plan.Changes), SpeechMarkCount: len(p.Preview.Plan.SpeechUpdates), RequiresUserReview: true, Status: p.Status}
}
func validateTextProposalRequest(f TextRevisionSelectionV1, in domain.TextRevisionRequestV1) error {
	if err := f.validate(); err != nil {
		return err
	}
	if !textRevisionUUID(in.ProposalID) || in.BranchID != f.Scope.BranchID || len(in.Changes) != len(f.Request.Selection.Targets) || len(in.SpeechMarks) != len(f.Request.Selection.SpeechSegments) {
		return &RuntimeError{"TEXT_REVISION_SCOPE_CONFLICT", "提案必须精确使用原固定文字选择"}
	}
	changes := append([]domain.TextRevisionEdit{}, in.Changes...)
	sort.Slice(changes, func(i, j int) bool {
		return textRevisionTargetKey(changes[i].Target) < textRevisionTargetKey(changes[j].Target)
	})
	for i, c := range changes {
		expected := f.Request.Selection.Targets[i]
		if c.Target != expected.Target || c.ExpectedRevision != expected.ExpectedRevision || c.BeforeSHA256 != expected.BeforeSHA256 {
			return &RuntimeError{"TEXT_REVISION_SCOPE_CONFLICT", "提案不能扩大选择或替换固定来源"}
		}
	}
	marks := append([]domain.SpeechRevisionMark{}, in.SpeechMarks...)
	sort.Slice(marks, func(i, j int) bool {
		return marks[i].DocumentID+marks[i].SegmentID < marks[j].DocumentID+marks[j].SegmentID
	})
	if !reflect.DeepEqual(marks, f.Request.Selection.SpeechSegments) {
		return &RuntimeError{"TEXT_REVISION_SCOPE_CONFLICT", "配音标记超出原固定选择"}
	}
	return nil
}
