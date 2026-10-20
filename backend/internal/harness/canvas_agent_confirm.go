package harness

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type CanvasGenerationConfirmationV1 struct {
	ID         string `json:"id"`
	ProjectID  string `json:"projectId"`
	ProposalID string `json:"proposalId"`
	QuoteToken string `json:"quoteToken"`
}

func (s *Service) confirmCanvasGeneration(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var in CanvasGenerationConfirmationV1
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if e != nil || !utf8.Valid(raw) || r.URL.RawQuery != "" || domain.StrictFilmJSON(raw, &in, []string{"id", "projectId", "proposalId", "quoteToken"}) != nil || !personalID(in.ID) || !personalID(in.ProjectID) || !personalID(in.ProposalID) || !domain.ValidSHA256(in.QuoteToken) {
		writeError(w, &RuntimeError{"CANVAS_CONFIRMATION_INVALID", "请按原完整提案确认，不能自带制作参数"})
		return
	}
	parent, e := s.accessibleRun(r)
	if e != nil {
		writeError(w, e)
		return
	}
	if parent.CanvasAgent == nil || parent.CanvasAgent.SchemaVersion != 2 || parent.Scope.ProjectID != in.ProjectID {
		writeError(w, &RuntimeError{"CANVAS_CONFIRMATION_INVALID", "原画布任务与当前项目不一致"})
		return
	}
	proposal, e := s.Repo.GetCanvasGenerationProposal(r.Context(), parent, in.ProposalID)
	if e != nil {
		writeError(w, e)
		return
	}
	if in.ID != proposal.ChildRunID || in.QuoteToken != proposal.QuoteToken {
		writeError(w, &RuntimeError{"CANVAS_QUOTE_CONFLICT", "确认必须沿原提案身份与完整报价"})
		return
	}
	// Recover an accepted original before checking today's target/configuration.
	// A later edit or price change cannot manufacture a replacement child.
	if old, readErr := s.Repo.Get(r.Context(), in.ID); readErr == nil {
		if !canvasGenerationMatchesProposal(old, parent, proposal) {
			writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原图片身份已绑定不同提案"})
			return
		}
		writeJSON(w, 202, old)
		return
	} else if readErr != pgx.ErrNoRows {
		writeError(w, readErr)
		return
	}
	request, e := s.Repo.CanvasGenerationCreateRequest(r.Context(), s.Gateway, parent, in.ProposalID, in.QuoteToken)
	if e != nil {
		writeError(w, e)
		return
	}
	s.createRunRequest(w, r, request)
}

func canvasGenerationMatchesProposal(old, parent Run, proposal CanvasActionProposalV1) bool {
	r := proposal.Request
	b := &CanvasGenerationBindingV1{SchemaVersion: 1, ParentRunID: parent.ID, ProposalID: proposal.ID, QuoteToken: proposal.QuoteToken, TargetRevision: proposal.TargetRevision, BriefRevision: proposal.BriefRevision, ModelConfigurationID: proposal.ModelConfigurationID}
	return r != nil && reflect.DeepEqual(old.CanvasGeneration, b) && old.CanvasAgent == nil && old.CouncilReportID == "" && old.PersonalAgent == nil && old.Scope.ActorID == parent.Scope.ActorID && old.Scope.WorkspaceID == parent.Scope.WorkspaceID && old.Scope.ProjectID == parent.Scope.ProjectID && old.Scope.BranchID == parent.Scope.BranchID && reflect.DeepEqual(old.Scope.ObjectIDs, parent.Scope.ObjectIDs) && old.Scope.AllowGeneration && old.ID == r.ID && old.SessionID == r.SessionID && old.Goal == r.Goal && old.Modality == r.Modality && old.Mode == r.Mode && old.Budget == r.Budget && old.Size == r.Size && old.ImageCapabilityID == r.ImageCapabilityID && old.ImageProvider == r.ImageProvider
}

// Only the ordinary lifecycle may have advanced while the losing admission
// waited. All persisted request, scope, snapshot and binding fields must match.
func sameCanvasGenerationAdmission(old, expected Run) bool {
	if old.CanvasGeneration == nil || expected.CanvasGeneration == nil {
		return false
	}
	old.State, old.Revision, old.PlanRevision = expected.State, expected.Revision, expected.PlanRevision
	old.Control, old.Reason, old.Step = expected.Control, expected.Reason, expected.Step
	old.Result = expected.Result
	old.CreatedAt, old.UpdatedAt = expected.CreatedAt, expected.UpdatedAt
	return string(marshal(old)) == string(marshal(expected))
}

func canvasGenerationRunIDCollision(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.TableName == "runtime_runs" && pg.ConstraintName == "runtime_runs_pkey"
}

func (s *Service) canvasGenerationCreateError(w http.ResponseWriter, r *http.Request, expected Run, createErr error) {
	if canvasGenerationRunIDCollision(createErr) {
		if old, readErr := s.Repo.Get(r.Context(), expected.ID); readErr == nil {
			if sameCanvasGenerationAdmission(old, expected) {
				writeJSON(w, http.StatusAccepted, old)
			} else {
				writeError(w, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原图片身份已绑定不同请求，请核对原任务"})
			}
			return
		}
	}
	var runtime *RuntimeError
	var provider *gateway.Error
	if errors.As(createErr, &runtime) {
		writeError(w, &RuntimeError{runtime.Code, safeCanvasToolError(createErr)})
		return
	}
	if errors.As(createErr, &provider) {
		writeError(w, &RuntimeError{provider.Code, safeCanvasToolError(createErr)})
		return
	}
	// A database/transport failure is not evidence that no commit occurred.
	// Keep the original child identity and expose neither SQL nor connection data.
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]string{"code": "CANVAS_CONFIRMATION_UNKNOWN", "message": "确认结果暂时无法核对，请保留原图片任务身份并只查询原任务"}})
}
