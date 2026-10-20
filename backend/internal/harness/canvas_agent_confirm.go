package harness

import (
	"io"
	"net/http"
	"reflect"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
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
		b := old.CanvasGeneration
		if b == nil || b.ParentRunID != parent.ID || b.ProposalID != proposal.ID || b.QuoteToken != proposal.QuoteToken || old.Scope.ActorID != parent.Scope.ActorID || old.Scope.WorkspaceID != parent.Scope.WorkspaceID || old.Scope.ProjectID != parent.Scope.ProjectID || old.Scope.BranchID != parent.Scope.BranchID || !reflect.DeepEqual(old.Scope.ObjectIDs, parent.Scope.ObjectIDs) {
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
