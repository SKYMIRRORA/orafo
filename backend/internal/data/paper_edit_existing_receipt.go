package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type PaperExistingAcceptedReceipt struct {
	Kind          string         `json:"kind"`
	SchemaVersion int            `json:"schemaVersion"`
	State         string         `json:"state"`
	Request       domain.Command `json:"request"`
	RequestHash   string         `json:"requestHash"`
	Result        domain.Result  `json:"result"`
	UndoneBy      *string        `json:"undoneBy"`
}

func isPaperExistingCommand(kind string) bool {
	return kind == domain.PaperExistingApply || kind == domain.PaperExistingUndo
}
func paperExistingRejectionError(r TextRevisionRejectedReceipt) error {
	r.Kind = "paper-edit-existing-command"
	return &domain.Error{Code: "paper_existing_rejected", Message: "原纸剪请求已明确拒绝，未应用本组修改；可核对新计划", Details: domain.Row{"paperExistingAdmission": r}}
}
func permanentPaperExistingError(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "paper_existing_changed", "paper_existing_source_changed", "paper_existing_unsupported", "paper_existing_alignment_required", "paper_existing_partial_segment", "paper_existing_companion_changed", "paper_existing_companion_conflict", "paper_existing_companion_required", "paper_existing_caption_conflict", "paper_existing_output_conflict", "scope_mismatch", "revision_conflict", "undo_conflict", "not_undoable", "not_found", "invalid_argument", "project_archived", "track_locked", "timeline_overlap", "constraint_violation", "source_range_exceeded", "source_precision", "track_media_mismatch":
		return true
	}
	return false
}
func (s *Store) PaperExistingCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (PaperExistingAcceptedReceipt, error) {
	var out PaperExistingAcceptedReceipt
	for _, v := range []string{project, branch, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, domain.E("invalid_argument", "需要规范的原命令与项目分支身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return out, e
	}
	var semantic, payload, result []byte
	var kind string
	e = tx.QueryRow(ctx, `SELECT type,semantic_request,payload,result,request_hash,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type IN ('paperEdit.existing.apply','paperEdit.existing.undo')`, id, p.WorkspaceID, project, branch, p.UserID).Scan(&kind, &semantic, &payload, &result, &out.RequestHash, &out.UndoneBy)
	if e == nil {
		if len(semantic) == 0 || json.Unmarshal(semantic, &out.Request) != nil || out.Request.CommandID != id || out.Request.Type != kind || out.Request.WorkspaceID != p.WorkspaceID || out.Request.ProjectID != project || out.Request.BranchID != branch || out.Request.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) || out.Request.SchemaVersion != 1 || len(out.Request.EditLeases) != 0 || !sameTextRevisionJSON(payload, out.Request.Payload) {
			return out, domain.E("paper_existing_receipt_unavailable", "原完整语义回执暂不可用，请保留原提交身份")
		}
		if _, e = domain.CanonicalPaperExistingPayload(kind, out.Request.Payload); e != nil {
			return out, domain.E("paper_existing_receipt_unavailable", "原计划暂不可核对")
		}
		if e = json.Unmarshal(result, &out.Result); e != nil {
			return out, e
		}
		out.Kind = "paper-edit-existing-command"
		out.SchemaVersion = 1
		out.State = "accepted"
		if e = s.CheckProject(ctx, p, project); e != nil {
			return PaperExistingAcceptedReceipt{}, e
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	rejected, e := textRevisionRejected(ctx, tx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "暂未查到原回执；不能证明原请求从未提交")
	}
	if e != nil {
		return out, e
	}
	c := rejected.Request
	if !isPaperExistingCommand(c.Type) || c.CommandID != id || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || c.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) {
		return out, domain.E("not_found", "原回执不在当前可见范围")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return out, paperExistingRejectionError(rejected)
}
