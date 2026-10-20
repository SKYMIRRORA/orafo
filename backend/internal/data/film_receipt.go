package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func permanentFilmError(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	return de.Code == "film_source_changed" || de.Code == "film_step_conflict" || de.Code == "film_step_invalid"
}
func filmRejectionReceipt(r TextRevisionRejectedReceipt) domain.FilmStepRejectedReceiptV1 {
	return domain.FilmStepRejectedReceiptV1{Kind: "film-step-command", SchemaVersion: 1, State: "rejected", Request: r.Request, RequestHash: r.RequestHash, Code: r.Code, Message: r.Message, Retryable: false, RecordedAt: r.RecordedAt}
}
func filmRejectionError(r TextRevisionRejectedReceipt) error {
	return &domain.Error{Code: "film_step_rejected", Message: "原制作步骤已明确拒绝，未写入本次变更；请保留原记录并核对新计划", Details: domain.Row{"filmStepAdmission": filmRejectionReceipt(r)}}
}
func validFilmReceiptRequest(c domain.Command, hash string) bool {
	if c.Type != domain.FilmStepApply || c.SchemaVersion != 1 || c.Validate() != nil || len(c.EditLeases) != 0 {
		return false
	}
	payload, e := domain.CanonicalFilmStepPayload(c.Payload)
	if e != nil {
		return false
	}
	c.Payload = payload
	raw, e := json.Marshal(c)
	return e == nil && Hash(string(raw)) == hash
}

func (s *Store) FilmStepCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (any, error) {
	for _, v := range []string{project, branch, id} {
		if !domain.ValidProjectRecipeID(v) {
			return nil, filmInvalid("需要规范的原提交及项目分支身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return nil, e
	}
	var semantic, payload, result []byte
	var hash, kind string
	var undone *string
	var recorded time.Time
	e = tx.QueryRow(ctx, `SELECT semantic_request,payload,result,request_hash,type,undone_by::text,created_at FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='film.step.apply'`, id, p.WorkspaceID, project, branch).Scan(&semantic, &payload, &result, &hash, &kind, &undone, &recorded)
	if e == nil {
		var c domain.Command
		var value domain.Result
		if json.Unmarshal(semantic, &c) != nil || json.Unmarshal(result, &value) != nil || c.CommandID != id || c.Type != kind || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || !sameTextRevisionJSON(c.Payload, payload) || !validFilmReceiptRequest(c, hash) {
			return nil, domain.E("film_receipt_unavailable", "原完整语义回执暂不可核对，请保留提交身份")
		}
		plan, e := domain.DecodeFilmStepPayload(c.Payload)
		if e != nil {
			return nil, e
		}
		if value.CommandID != id || value.BranchID != branch || value.ProjectRevision < 1 || value.BranchHeadRevision < 1 || value.EventID < 1 || value.Replayed || len(value.Changes) == 0 || !sameFilmChanges(normalizedFilmChanges(value.Changes), plan.Plan.Changes) {
			return nil, domain.E("film_receipt_unavailable", "原完整变更组暂不可核对")
		}
		seen := map[string]bool{}
		for _, change := range value.Changes {
			k := change.ResourceType + ":" + change.ResourceID
			if seen[k] {
				return nil, domain.E("film_receipt_unavailable", "原变更组出现重复资源")
			}
			seen[k] = true
		}
		if e = s.CheckProject(ctx, p, project); e != nil {
			return nil, e
		}
		out := domain.FilmStepAcceptedReceiptV1{Kind: "film-step-command", SchemaVersion: 1, State: "accepted", Request: c, RequestHash: hash, Result: value, RecordedAt: recorded.UTC().Format(time.RFC3339Nano), UndoneBy: undone}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	rejected, e := textRevisionRejected(ctx, tx, id)
	if e == nil {
		c := rejected.Request
		if c.Type != domain.FilmStepApply || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch {
			return nil, domain.E("idempotency_conflict", "原身份已由其他范围或操作占用")
		}
		if !validFilmReceiptRequest(c, rejected.RequestHash) || !permanentFilmError(domain.E(rejected.Code, rejected.Message)) {
			return nil, domain.E("film_receipt_unavailable", "原耐久拒绝暂不可核对")
		}
		if e = s.CheckProject(ctx, p, project); e != nil {
			return nil, e
		}
		return filmRejectionReceipt(rejected), tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	// A global identity collision is an error, never a false scoped not_found.
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, id).Scan(&occupied); e != nil {
		return nil, e
	}
	if occupied {
		return nil, domain.E("idempotency_conflict", "原身份不属于本次制作范围")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	out := domain.FilmStepNotFoundReceiptV1{Kind: "film-step-command", SchemaVersion: 1, State: "not_found", Identity: domain.FilmCommandIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, CommandID: id}}
	return out, tx.Commit(ctx)
}

func sameFilmChanges(a, b []domain.Change) bool {
	ra, e := json.Marshal(a)
	if e != nil {
		return false
	}
	rb, e := json.Marshal(b)
	return e == nil && sameTextRevisionJSON(ra, rb)
}
