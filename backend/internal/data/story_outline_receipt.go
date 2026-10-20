package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type StoryOutlineAcceptedReceipt struct {
	Kind          string         `json:"kind"`
	SchemaVersion int            `json:"schemaVersion"`
	State         string         `json:"state"`
	Request       domain.Command `json:"request"`
	RequestHash   string         `json:"requestHash"`
	Result        domain.Result  `json:"result"`
	UndoneBy      *string        `json:"undoneBy"`
}

func isStoryOutlineCommand(kind string) bool {
	return kind == domain.StoryOutlineApply || kind == domain.StoryOutlineUndo
}
func storyOutlineRejectionError(r TextRevisionRejectedReceipt) error {
	r.Kind = "story-outline-command"
	return &domain.Error{Code: "story_outline_rejected", Message: "原起稿请求已明确拒绝，未应用本组修改；可核对新计划", Details: domain.Row{"storyOutlineAdmission": r}}
}
func permanentStoryOutlineError(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "story_outline_changed", "story_outline_output_conflict", "scope_mismatch", "revision_conflict", "undo_conflict", "not_undoable", "not_found", "invalid_argument", "project_archived", "constraint_violation", "structured_script_required":
		return true
	}
	return false
}

func validStoryOutlineReceiptRequest(c domain.Command, hash string) bool {
	if !isStoryOutlineCommand(c.Type) || c.SchemaVersion != 1 || c.Validate() != nil || len(c.EditLeases) != 0 {
		return false
	}
	payload, e := domain.CanonicalStoryOutlinePayload(c.Type, c.Payload)
	if e != nil {
		return false
	}
	c.Payload = payload
	raw, e := json.Marshal(c)
	return e == nil && Hash(string(raw)) == hash
}
func (s *Store) StoryOutlineCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (StoryOutlineAcceptedReceipt, error) {
	var out StoryOutlineAcceptedReceipt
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
	e = tx.QueryRow(ctx, `SELECT type,semantic_request,payload,result,request_hash,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type IN ('script.outline.apply','script.outline.undo')`, id, p.WorkspaceID, project, branch, p.UserID).Scan(&kind, &semantic, &payload, &result, &out.RequestHash, &out.UndoneBy)
	if e == nil {
		if len(semantic) == 0 || json.Unmarshal(semantic, &out.Request) != nil || out.Request.CommandID != id || out.Request.Type != kind || out.Request.WorkspaceID != p.WorkspaceID || out.Request.ProjectID != project || out.Request.BranchID != branch || out.Request.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) || out.Request.SchemaVersion != 1 || len(out.Request.EditLeases) != 0 || !sameTextRevisionJSON(payload, out.Request.Payload) {
			return out, domain.E("story_outline_receipt_unavailable", "原完整语义回执暂不可用，请保留原提交身份")
		}
		if !validStoryOutlineReceiptRequest(out.Request, out.RequestHash) {
			return out, domain.E("story_outline_receipt_unavailable", "原计划暂不可核对")
		}
		if e = json.Unmarshal(result, &out.Result); e != nil {
			return out, e
		}
		if out.Result.CommandID != id || out.Result.BranchID != branch || out.Result.ProjectRevision < 1 || out.Result.BranchHeadRevision < 1 || out.Result.EventID < 1 || len(out.Result.Changes) == 0 || out.Result.Replayed {
			return out, domain.E("story_outline_receipt_unavailable", "原结果身份或变更组暂不可核对")
		}
		out.Kind = "story-outline-command"
		out.SchemaVersion = 1
		out.State = "accepted"
		if e = s.CheckProject(ctx, p, project); e != nil {
			return StoryOutlineAcceptedReceipt{}, e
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
	if !isStoryOutlineCommand(c.Type) || c.CommandID != id || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || c.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) {
		return out, domain.E("not_found", "原回执不在当前可见范围")
	}
	if !validStoryOutlineReceiptRequest(c, rejected.RequestHash) {
		return out, domain.E("story_outline_receipt_unavailable", "原拒绝回执的完整请求暂不可核对")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return out, storyOutlineRejectionError(rejected)
}
