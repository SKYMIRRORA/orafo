package harness

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
)

func (s *Service) personalIdentity(r *http.Request) (Scope, error) {
	workspace, actor, e := s.identity(r)
	return Scope{WorkspaceID: workspace, ActorID: actor}, e
}

func decodePersonalJSON(w http.ResponseWriter, r *http.Request, dst any, required []string) error {
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if e != nil {
		return personalError("PERSONAL_INPUT_INVALID", "个人请求超出读取范围")
	}
	if e = domain.StrictFilmJSON(raw, dst, required); e != nil {
		return personalError("PERSONAL_INPUT_INVALID", "个人请求必须是完整单一JSON对象，不能含重复或未知字段")
	}
	return nil
}
func (s *Service) personalChildAccess(r *http.Request, run Run) error {
	if run.PersonalImageProposalID == "" {
		return nil
	}
	current, actor, e := s.identity(r)
	if e != nil {
		return e
	}
	if current != run.Scope.WorkspaceID || actor != run.Scope.ActorID {
		return pgx.ErrNoRows
	}
	var persona string
	if e = s.Repo.Pool.QueryRow(r.Context(), `SELECT c.persona_id FROM personal_agent_proposals p JOIN personal_agent_conversations c ON c.id=p.conversation_id WHERE p.id=$1`, run.PersonalImageProposalID).Scan(&persona); e != nil {
		return e
	}
	if persona != "" {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}
func (s *Service) personalRoutes(router chi.Router) {
	router.Get("/personal/conversations", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		cursor, limit, e := personalHistoryQuery(r, 30, true)
		if e != nil {
			writeError(w, e)
			return
		}
		scope.conversationPersonaID = r.URL.Query().Get("personaId")
		if scope.conversationPersonaID != "" {
			if e = s.requireProfessionalDeveloperHTTP(r); e != nil {
				writeError(w, e)
				return
			}
		}
		page, e := s.Repo.PersonalConversationsPage(r.Context(), scope, cursor, limit, r.URL.Query().Get("q"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, page)
	})
	router.Post("/personal/conversations", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in struct {
			ID        string `json:"id"`
			Title     string `json:"title,omitempty"`
			PersonaID string `json:"personaId,omitempty"`
		}
		if e = decodePersonalJSON(w, r, &in, []string{"id"}); e != nil {
			writeError(w, e)
			return
		}
		if in.Title == "" {
			in.Title = "新对话"
		}
		if in.PersonaID != "" {
			if e = s.requireProfessionalDeveloperHTTP(r); e != nil {
				writeError(w, e)
				return
			}
		}
		conversation, created, e := s.Repo.CreatePersonalConversation(r.Context(), scope, in.ID, in.Title, in.PersonaID)
		if e != nil {
			writeError(w, e)
			return
		}
		status := 200
		if created {
			status = 201
		}
		writeJSON(w, status, map[string]any{"conversation": conversation})
	})
	router.Get("/personal/conversations/{conversationID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		id := chi.URLParam(r, "conversationID")
		cursor, limit, e := personalHistoryQuery(r, 50)
		if e != nil {
			writeError(w, e)
			return
		}
		if e = s.authorizeMemberConversationHTTP(r, scope, id); e != nil {
			writeError(w, e)
			return
		}
		page, e := s.Repo.PersonalTurnsPage(r.Context(), scope, id, cursor, limit)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, page)
	})
	router.Get("/personal/conversations/{conversationID}/turns/{turnID}", func(w http.ResponseWriter, r *http.Request) {
		s.personalHistoryTurnRead(w, r, false)
	})
	router.Get("/personal/conversations/{conversationID}/turns/by-run/{runID}", func(w http.ResponseWriter, r *http.Request) {
		s.personalHistoryTurnRead(w, r, true)
	})
	router.Post("/personal/conversations/{conversationID}/messages", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in PersonalMessageRequest
		if e = decodePersonalJSON(w, r, &in, []string{"id", "runId", "text"}); e != nil {
			writeError(w, e)
			return
		}
		if e = s.authorizeMemberConversationHTTP(r, scope, chi.URLParam(r, "conversationID")); e != nil {
			writeError(w, e)
			return
		}
		_, _, e = s.Repo.CreatePersonalTurn(r.Context(), scope, chi.URLParam(r, "conversationID"), in)
		if e != nil {
			writeError(w, e)
			return
		}
		turn, e := s.Repo.PersonalHistoryTurn(r.Context(), scope, chi.URLParam(r, "conversationID"), in.ID)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, map[string]any{"turn": turn})
	})
	router.Delete("/personal/conversations/{conversationID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in struct {
			ExpectedRevision int64 `json:"expectedRevision"`
		}
		if e = decodePersonalJSON(w, r, &in, []string{"expectedRevision"}); e != nil {
			writeError(w, e)
			return
		}
		id := chi.URLParam(r, "conversationID")
		persona, e := s.Repo.personalConversationPersona(r.Context(), scope, id)
		if e != nil {
			writeError(w, e)
			return
		}
		if persona != "" {
			if e = s.requireProfessionalDeveloperHTTP(r); e != nil {
				writeError(w, e)
				return
			}
		}
		out, e := s.Repo.DeletePersonalConversation(r.Context(), scope, id, in.ExpectedRevision)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{
			"deletion": out,
			"deletionMarker": map[string]any{
				"processingState":  "pending",
				"asyncCleanup":     "not_ready",
				"exportRevoke":     "not_ready",
				"outboxTombstone":  "not_ready",
				"note":             "DeletionMarker pending at DELETE; async cleanup ProcessPersonalDeletionMarkerOnce; export revoke ProcessPersonalDeletionMarkerExportRevokeOnce; outbox tombstone ProcessPersonalDeletionMarkerOutboxTombstoneOnce; mixed-kind honesty InspectPersonalDeletionMarkerMixedKindOnce (partial/refused, stays pending); cron/full chain not claimed",
			},
		})
	})
	router.Put("/personal/conversations/{conversationID}/read-state", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in personalReadStatePut
		if e = decodePersonalJSON(w, r, &in, []string{"expectedRevision", "deviceId", "anchorItemId", "lastReadSeq"}); e != nil {
			writeError(w, e)
			return
		}
		id := chi.URLParam(r, "conversationID")
		if e = s.authorizeMemberConversationHTTP(r, scope, id); e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.PutPersonalConversationReadState(r.Context(), scope, id, in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"readState": out})
	})
	router.Get("/personal/conversations/{conversationID}/read-state", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		deviceID := r.URL.Query().Get("deviceId")
		if deviceID == "" {
			writeError(w, personalError("PERSONAL_INPUT_INVALID", "请提供 deviceId"))
			return
		}
		id := chi.URLParam(r, "conversationID")
		if e = s.authorizeMemberConversationHTTP(r, scope, id); e != nil {
			writeError(w, e)
			return
		}
		state, tip, e := s.Repo.GetPersonalConversationReadState(r.Context(), scope, id, deviceID)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"readState": state, "tip": tip})
	})
	router.Post("/personal/conversations/{conversationID}/forks", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.personalIdentity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in personalForkPut
		if e = decodePersonalJSON(w, r, &in, []string{"id", "requestId", "throughTurnId", "expectedSourceDigest"}); e != nil {
			writeError(w, e)
			return
		}
		sourceID := chi.URLParam(r, "conversationID")
		if e = s.authorizeMemberConversationHTTP(r, scope, sourceID); e != nil {
			writeError(w, e)
			return
		}
		conversation, fork, created, e := s.Repo.ForkPersonalConversation(r.Context(), scope, sourceID, in)
		if e != nil {
			writeError(w, e)
			return
		}
		status := 200
		if created {
			status = 201
		}
		writeJSON(w, status, map[string]any{"conversation": conversation, "fork": fork})
	})
	router.Post("/personal/conversations/{conversationID}/proposals/{proposalID}/confirm", func(w http.ResponseWriter, r *http.Request) { s.personalProposalInput(w, r, "confirm") })
	router.Post("/personal/conversations/{conversationID}/proposals/{proposalID}/reject", func(w http.ResponseWriter, r *http.Request) { s.personalProposalInput(w, r, "reject") })
}

func (s *Service) personalHistoryTurnRead(w http.ResponseWriter, r *http.Request, byRun bool) {
	scope, err := s.personalIdentity(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if r.URL.RawQuery != "" {
		writeError(w, personalError("PERSONAL_HISTORY_PAGE_INVALID", "原记录读取不接受额外查询参数"))
		return
	}
	if err = s.authorizeMemberConversationHTTP(r, scope, chi.URLParam(r, "conversationID")); err != nil {
		writeError(w, err)
		return
	}
	var turn PersonalTurn
	if byRun {
		turn, err = s.Repo.PersonalHistoryTurnByRun(r.Context(), scope, chi.URLParam(r, "conversationID"), chi.URLParam(r, "runID"))
	} else {
		turn, err = s.Repo.PersonalHistoryTurn(r.Context(), scope, chi.URLParam(r, "conversationID"), chi.URLParam(r, "turnID"))
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"turn": turn})
}

func (s *Service) personalProposalInput(w http.ResponseWriter, r *http.Request, kind string) {
	scope, e := s.personalIdentity(r)
	if e != nil {
		writeError(w, e)
		return
	}
	var in struct {
		MessageID        string `json:"messageId"`
		ExpectedRevision int64  `json:"expectedRevision"`
		QuoteToken       string `json:"quoteToken"`
	}
	if e = decodePersonalJSON(w, r, &in, []string{"messageId", "expectedRevision"}); e != nil {
		writeError(w, e)
		return
	}
	if !personalID(in.MessageID) || in.ExpectedRevision < 1 {
		writeError(w, personalError("PERSONAL_INPUT_INVALID", "请提供原提案修订和稳定消息身份"))
		return
	}
	conversation := chi.URLParam(r, "conversationID")
	if e = s.authorizeMemberConversationHTTP(r, scope, conversation); e != nil {
		writeError(w, e)
		return
	}
	if _, e = s.Repo.PersonalConversation(r.Context(), scope, conversation); e != nil {
		writeError(w, e)
		return
	}
	// The ordinary Brief loader may borrow its own transaction. Read it before
	// opening our transaction; admission and dispatch still fence its revisions.
	var childBrief *domain.BriefInputSnapshot
	if kind == "confirm" {
		seed, _, err := scanPersonalProposal(s.Repo.Pool.QueryRow(r.Context(), `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE id=$1 AND conversation_id=$2`, chi.URLParam(r, "proposalID"), conversation))
		if err != nil {
			writeError(w, err)
			return
		}
		if seed.State == "pending" {
			childBrief, e = s.Repo.freezeBrief(r.Context(), Scope{WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: seed.ProjectID, BranchID: seed.BranchID, ObjectIDs: []string{seed.TargetObjectID}})
			if e != nil {
				writeError(w, e)
				return
			}
		}
	}
	tx, e := s.Repo.Pool.Begin(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	defer tx.Rollback(r.Context())
	if e = personalAuthority(r.Context(), tx, scope, true); e != nil {
		writeError(w, e)
		return
	}
	if _, e = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,837215))`, in.MessageID); e != nil {
		writeError(w, e)
		return
	}
	p, f, e := scanPersonalProposal(tx.QueryRow(r.Context(), `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE id=$1 AND conversation_id=$2`, chi.URLParam(r, "proposalID"), conversation))
	if e != nil {
		writeError(w, e)
		return
	}
	var oldProposal, oldKind string
	var oldRevision int64
	e = tx.QueryRow(r.Context(), `SELECT proposal_id,kind,expected_revision FROM personal_agent_proposal_inputs WHERE message_id=$1`, in.MessageID).Scan(&oldProposal, &oldKind, &oldRevision)
	replay := e == nil
	if replay && (oldProposal != p.ID || oldKind != kind || oldRevision != in.ExpectedRevision) {
		writeError(w, personalError("IDEMPOTENCY_CONFLICT", "原消息身份已用于另一决定"))
		return
	}
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		writeError(w, e)
		return
	}
	// Domain admission locks project before proposal; keep the same order.
	if !replay && kind == "confirm" {
		if e = projectAuthoringAuthority(r.Context(), tx, Scope{WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: p.ProjectID, BranchID: p.BranchID}); e != nil {
			writeError(w, e)
			return
		}
	}
	p, f, e = scanPersonalProposal(tx.QueryRow(r.Context(), `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE id=$1 AND conversation_id=$2 FOR UPDATE`, p.ID, conversation))
	if e != nil {
		writeError(w, e)
		return
	}
	if !replay {
		if p.Revision != in.ExpectedRevision || p.State != "pending" {
			writeError(w, personalError("PERSONAL_PROPOSAL_CONFLICT", "提案已处理或已更新，请重新读取"))
			return
		}
		parent, e := scanRun(tx.QueryRow(r.Context(), `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, p.RunID))
		if e != nil {
			writeError(w, e)
			return
		}
		if kind == "confirm" {
			if e = checkMemberConfigurationTx(r.Context(), tx, parent); e != nil {
				writeError(w, e)
				return
			}
			if in.QuoteToken == "" || in.QuoteToken != p.QuoteToken || checkPersonalFrozenQuote(s.Gateway, f, gateway.Request{Modality: "image", Count: 1, Size: p.Size, MaxOutputTokens: 4000}) != nil {
				writeError(w, personalQuoteConflict())
				return
			}
			if parent.State != Succeeded || parent.Control != "" {
				writeError(w, personalError("PERSONAL_PROPOSAL_CONFLICT", "请等本轮答复完成后核对提案；已停止任务不能继续制作"))
				return
			}
			if s.Gateway == nil {
				writeError(w, personalError("CAPABILITY_UNAVAILABLE", "图片服务尚未就绪"))
				return
			}
			_, configuration, e := s.Gateway.MethodConfiguration("image.generate")
			if e != nil || configuration != f.Configuration {
				writeError(w, personalError("PERSONAL_PROPOSAL_CONFLICT", "图片服务已变化，请重新准备提案"))
				return
			}
			var rev, brief int64
			if e = tx.QueryRow(r.Context(), `SELECT e.revision,b.revision FROM creative_entities e JOIN briefs b ON b.project_id=e.project_id AND b.branch_id=e.branch_id WHERE e.id::text=$1 AND e.project_id::text=$2 AND e.branch_id::text=$3 FOR SHARE OF e,b`, p.TargetObjectID, p.ProjectID, p.BranchID).Scan(&rev, &brief); e != nil {
				writeError(w, e)
				return
			}
			if rev != p.TargetRevision || brief != f.BriefRevision {
				writeError(w, personalError("PERSONAL_TARGET_CONFLICT", "目标或项目画幅已变化，请重新准备提案"))
				return
			}
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO personal_agent_proposal_inputs(message_id,proposal_id,kind,expected_revision) VALUES($1,$2,$3,$4)`, in.MessageID, p.ID, kind, in.ExpectedRevision); e != nil {
			writeError(w, e)
			return
		}
		p.State = "rejected"
		if kind == "confirm" {
			p.State = "confirmed"
		}
		p.Revision++
		if _, e = tx.Exec(r.Context(), `UPDATE personal_agent_proposals SET state=$2,revision=$3 WHERE id=$1`, p.ID, p.State, p.Revision); e != nil {
			writeError(w, e)
			return
		}
		if kind == "confirm" {
			child := Run{ID: p.ChildRunID, SessionID: conversation, PersonalImageProposalID: p.ID, Scope: Scope{WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: p.ProjectID, BranchID: p.BranchID, ObjectIDs: []string{p.TargetObjectID}, AllowedTools: []string{}, AllowGeneration: true}, Goal: p.Prompt, Modality: "image", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Size: p.Size, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 4000, MaxDurationSeconds: 900}, TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: p.TargetObjectID, Revision: p.TargetRevision}}
			child.Brief = childBrief
			if e = s.Repo.createRunTx(r.Context(), tx, child); e != nil {
				writeError(w, e)
				return
			}
		}
	}
	if replay && kind == "confirm" && in.QuoteToken != p.QuoteToken {
		writeError(w, personalQuoteConflict())
		return
	}
	if e = tx.Commit(r.Context()); e != nil {
		writeError(w, e)
		return
	}
	if e = s.Repo.projectPersonalProposal(r.Context(), &p); e != nil {
		writeError(w, e)
		return
	}
	writeJSON(w, 200, map[string]any{"proposal": p})
}

func (a *Activities) checkPersonalChildDispatch(ctx context.Context, run Run) error {
	if run.PersonalImageProposalID == "" {
		return nil
	}
	p, f, e := scanPersonalProposal(a.Repo.Pool.QueryRow(ctx, `SELECT `+personalProposalColumns+` FROM personal_agent_proposals WHERE child_run_id=$1`, run.ID))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if a.Gateway == nil {
		return personalError("CAPABILITY_UNAVAILABLE", "图片服务尚未就绪")
	}
	_, configuration, e := a.Gateway.MethodConfiguration("image.generate")
	if e != nil || configuration != f.Configuration {
		return personalError("PERSONAL_PROPOSAL_CONFLICT", "原图片服务已变化，没有重新派发")
	}
	if p.State != "confirmed" {
		return personalError("CONTROL_PENDING", "图片提案尚未确认")
	}
	return nil
}

// Prevent private child statuses from leaking through a project-scoped read tool.
func personalChildFilterSQL() string {
	return strings.TrimSpace(`NOT EXISTS(SELECT 1 FROM personal_agent_proposals pp JOIN personal_agent_conversations pc ON pc.id=pp.conversation_id WHERE pp.child_run_id=runtime_runs.id AND pc.actor_id<>$4)`)
}
