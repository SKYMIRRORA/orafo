package harness

import (
	"context"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"time"
)

const referenceVideoRecipe = "reference-video.analyze-v1"

type ReferenceVideoScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}

func referenceVideoScope(s Scope) ReferenceVideoScopeV1 {
	return ReferenceVideoScopeV1{s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID}
}

type CreateReferenceVideoAnalysisV1 struct {
	Method                *ReferenceVideoMethodSelectionV1       `json:"method,omitempty"`
	Purpose               *domain.ReferenceVideoPurposeV1        `json:"purpose,omitempty"`
	Boundary              *ReferenceVideoBoundaryInputV1         `json:"boundary,omitempty"`
	SchemaVersion         int                                    `json:"schemaVersion"`
	OperationID           string                                 `json:"operationId"`
	Request               domain.ReferenceVideoAnalysisRequestV1 `json:"request"`
	ExpectedProfileDigest string                                 `json:"expectedProfileDigest"`
	MaxDurationSeconds    int                                    `json:"maxDurationSeconds"`
}

func (v CreateReferenceVideoAnalysisV1) Validate() error {
	if v.Method != nil {
		if e := v.Method.Validate(); e != nil {
			return e
		}
	}
	if v.Purpose != nil {
		if e := v.Purpose.Validate(); e != nil {
			return e
		}
	}
	if v.Boundary != nil {
		if e := v.Boundary.Validate(); e != nil {
			return e
		}
		if v.Boundary.AnalysisID == v.OperationID {
			return referenceVideoError("REFERENCE_VIDEO_INVALID", "重新取帧必须有新的操作身份")
		}
	}
	if v.SchemaVersion != 1 || !domain.ValidID(v.OperationID) || !domain.ValidSHA256(v.ExpectedProfileDigest) || v.MaxDurationSeconds < v.Request.Budget.WallSeconds || v.MaxDurationSeconds > 3600 || v.Request.Budget.WallSeconds > 90 {
		return referenceVideoError("REFERENCE_VIDEO_INVALID", "固定分析身份、环境或本次时限无效（单次本地工作最长90秒）")
	}
	return v.Request.Validate()
}
func (v *CreateReferenceVideoAnalysisV1) UnmarshalJSON(b []byte) error {
	type plain CreateReferenceVideoAnalysisV1
	var p plain
	if e := domain.StrictFilmJSON(b, &p, []string{"schemaVersion", "operationId", "request", "expectedProfileDigest", "maxDurationSeconds"}); e != nil {
		return e
	}
	*v = CreateReferenceVideoAnalysisV1(p)
	return v.Validate()
}

type ReferenceVideoAdmissionV1 struct {
	Kind             string                          `json:"kind"`
	SchemaVersion    int                             `json:"schemaVersion"`
	State            string                          `json:"state"`
	Scope            ReferenceVideoScopeV1           `json:"scope"`
	OperationID      string                          `json:"operationId"`
	Request          *CreateReferenceVideoAnalysisV1 `json:"request"`
	CanonicalRequest string                          `json:"canonicalRequest"`
	RequestHash      string                          `json:"requestHash"`
	PlanID           string                          `json:"planId"`
	TaskID           string                          `json:"taskId"`
	RunID            string                          `json:"runId"`
	BindingDigest    string                          `json:"bindingDigest"`
	Code             string                          `json:"code"`
	Message          string                          `json:"message"`
	RecordedAt       *time.Time                      `json:"recordedAt"`
}
type referenceVideoBinding struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Scope         ReferenceVideoScopeV1          `json:"scope"`
	Admission     CreateReferenceVideoAnalysisV1 `json:"admission"`
	TaskID        string                         `json:"taskId"`
	RunID         string                         `json:"runId"`
	Generation    int                            `json:"generation"`
	Digest        string                         `json:"digest"`
}
type ReferenceVideoViewV1 struct {
	Selection       *media.ReferenceVideoSelectionV1       `json:"selection,omitempty"`
	AppliedReview   *domain.ReferenceVideoReviewDocumentV1 `json:"appliedReview,omitempty"`
	Kind            string                                 `json:"kind"`
	SchemaVersion   int                                    `json:"schemaVersion"`
	Admission       ReferenceVideoAdmissionV1              `json:"admission"`
	Production      ProductionPlan                         `json:"production"`
	Run             Run                                    `json:"run"`
	Result          *media.ReferenceVideoAnalysisV1        `json:"result"`
	ResultHash      string                                 `json:"resultHash"`
	CurrentUseState string                                 `json:"currentUseState"`
}
type ReferenceVideoControlV1 struct {
	MessageID            string `json:"messageId"`
	BranchID             string `json:"branchId"`
	ExpectedPlanRevision int64  `json:"expectedPlanRevision"`
	ExpectedTaskRevision int64  `json:"expectedTaskRevision"`
	Kind                 string `json:"kind"`
}

func (v ReferenceVideoControlV1) Validate() error {
	if !domain.ValidID(v.MessageID) || !domain.ValidID(v.BranchID) || v.ExpectedPlanRevision < 1 || v.ExpectedTaskRevision < 1 || (v.Kind != "pause" && v.Kind != "resume" && v.Kind != "cancel") {
		return referenceVideoError("REFERENCE_VIDEO_INVALID", "控制操作需原计划、任务版本及明确暂停、继续或结束")
	}
	return nil
}
func (v *ReferenceVideoControlV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoControlV1
	var p plain
	if e := domain.StrictFilmJSON(b, &p, []string{"messageId", "branchId", "expectedPlanRevision", "expectedTaskRevision", "kind"}); e != nil {
		return e
	}
	*v = ReferenceVideoControlV1(p)
	return v.Validate()
}

type ReferenceVideoControlReceiptV1 struct {
	Kind             string                   `json:"kind"`
	SchemaVersion    int                      `json:"schemaVersion"`
	State            string                   `json:"state"`
	Scope            ReferenceVideoScopeV1    `json:"scope"`
	OperationID      string                   `json:"operationId"`
	MessageID        string                   `json:"messageId"`
	Request          *ReferenceVideoControlV1 `json:"request"`
	CanonicalRequest string                   `json:"canonicalRequest"`
	RequestHash      string                   `json:"requestHash"`
	ProductionInput  *ProductionInput         `json:"productionInput"`
}
type ReferenceVideoLocal struct {
	Repo   *Repository
	Store  *data.Store
	Assets *assets.Service
}

func (a *Activities) ConfigureReferenceVideoLocal(s *data.Store, assets *assets.Service) {
	a.ReferenceVideoLocal = &ReferenceVideoLocal{Repo: a.Repo, Store: s, Assets: assets}
}
func referenceVideoError(code, message string) error { return invocationError(code, message) }
func (s *ReferenceVideoLocal) ready() error {
	if s == nil || s.Repo == nil || s.Store == nil || s.Assets == nil {
		return referenceVideoError("DEPENDENCY_UNAVAILABLE", "本地视频分析服务未配置")
	}
	return nil
}
func (s *ReferenceVideoLocal) Preview(ctx context.Context, scope Scope, in domain.ReferenceVideoSourceSelectionV1) (media.ReferenceVideoInspectionV1, error) {
	var out media.ReferenceVideoInspectionV1
	if e := s.ready(); e != nil {
		return out, e
	}
	if scope.BranchID != in.BranchID || in.Budget.WallSeconds > 90 {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "来源分支或本地时限不匹配")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	src, e := s.Store.ReferenceVideoSource(ctx, p, scope.ProjectID, in)
	if e != nil {
		return out, e
	}
	return media.InspectReferenceVideoAsset(ctx, s.Store, s.Assets, p, src, in.Budget)
}
