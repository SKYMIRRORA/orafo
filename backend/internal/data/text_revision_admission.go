package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type TextRevisionAcceptedReceipt struct {
	Kind          string         `json:"kind"`
	SchemaVersion int            `json:"schemaVersion"`
	State         string         `json:"state"`
	Request       domain.Command `json:"request"`
	RequestHash   string         `json:"requestHash"`
	Result        domain.Result  `json:"result"`
	UndoneBy      *string        `json:"undoneBy"`
}
type TextRevisionRejectedReceipt struct {
	CanonicalRequest string         `json:"-"`
	PropReceipt      bool           `json:"-"`
	Kind             string         `json:"kind"`
	SchemaVersion    int            `json:"schemaVersion"`
	State            string         `json:"state"`
	Request          domain.Command `json:"request"`
	RequestHash      string         `json:"requestHash"`
	Code             string         `json:"code"`
	Message          string         `json:"message"`
	RecordedAt       string         `json:"recordedAt"`
}

func isTextRevisionCommand(kind string) bool {
	return kind == "content.revision.apply" || kind == "content.revision.undo"
}
func canonicalCommandLockID(id string) string { return uuid.MustParse(id).String() }
func textRevisionRejectionError(r TextRevisionRejectedReceipt) error {
	return &domain.Error{Code: "text_revision_rejected", Message: "原文字修订已明确拒绝；未应用本组修改，可重新预览新计划", Details: domain.Row{"textRevisionAdmission": r}}
}
func textRevisionRejected(ctx context.Context, q querier, id string) (TextRevisionRejectedReceipt, error) {
	var out TextRevisionRejectedReceipt
	var raw []byte
	var created time.Time
	var workspace, project, branch, actor string
	e := q.QueryRow(ctx, `SELECT request,request_hash,code,message,created_at,COALESCE(request_json,''),workspace_id::text,project_id::text,branch_id::text,actor_id::text,prop_receipt FROM text_revision_admissions WHERE id=$1`, id).Scan(&raw, &out.RequestHash, &out.Code, &out.Message, &created, &out.CanonicalRequest, &workspace, &project, &branch, &actor, &out.PropReceipt)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out.Request); e != nil {
		return out, e
	}
	if out.PropReceipt || isTimelineReceiptCommand(out.Request.Type) || isReferenceReceiptCommand(out.Request.Type) || out.Request.Type == domain.ComicCommand || out.Request.Type == "take.select" || out.Request.Type == "take.clear" || out.Request.Type == "take.reuse" || isNovelEpisodeCommand(out.Request.Type) || out.Request.Type == "command.undo" || productReceiptEntity(out.Request) != "" {
		c := out.Request
		if c.CommandID != id || c.WorkspaceID != workspace || c.ProjectID != project || c.BranchID != branch || c.Actor.ID != actor || !validCompleteRejectedColumns(c, out.CanonicalRequest) {
			return out, completeCommandUnavailable()
		}
	}
	out.RecordedAt = created.UTC().Format(time.RFC3339Nano)
	out.Kind = "text-revision-command"
	out.SchemaVersion = 1
	out.State = "rejected"
	return out, nil
}
func priorTextRevisionRejection(ctx context.Context, q querier, c domain.Command, fingerprint string) error {
	r, e := textRevisionRejected(ctx, q, c.CommandID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if r.RequestHash != fingerprint || r.Request.Actor.ID != c.Actor.ID || r.Request.WorkspaceID != c.WorkspaceID || r.Request.ProjectID != c.ProjectID || r.Request.BranchID != c.BranchID {
		return domain.E("idempotency_conflict", "同一 commandId 不能用于不同内容")
	}
	if r.PropReceipt || isTimelineReceiptCommand(r.Request.Type) || isReferenceReceiptCommand(r.Request.Type) || r.Request.Type == domain.ComicCommand || r.Request.Type == "take.select" || r.Request.Type == "take.clear" || r.Request.Type == "take.reuse" || isNovelEpisodeCommand(r.Request.Type) || r.Request.Type == "command.undo" || productReceiptEntity(r.Request) != "" {
		return completeCommandRejectionError(r)
	}
	if r.Request.Type == domain.ProjectRecipeCommand {
		return recipeRejectionError(r)
	}
	if isStoryOutlineCommand(r.Request.Type) {
		return storyOutlineRejectionError(r)
	}
	if r.Request.Type == domain.FilmStepApply {
		return filmRejectionError(r)
	}
	if isPaperExistingCommand(r.Request.Type) {
		return paperExistingRejectionError(r)
	}
	return textRevisionRejectionError(r)
}
func permanentTextRevisionError(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "text_revision_changed", "text_revision_blocked", "revision_conflict", "undo_conflict", "constraint_violation", "not_found", "not_undoable", "invalid_argument", "no_change", "text_revision_speech_link_missing", "structured_script_required":
		return true
	}
	return false
}

// Runs only after Execute holds project, fresh member and canonical command locks.
// All attempted business mutations are rolled back to the savepoint before the
// permanent rejection is inserted. Transient auth/lease/DB/commit errors stay unknown.
func recordTextRevisionRejection(ctx context.Context, tx pgx.Tx, c domain.Command, fingerprint string, cause error) error {
	if _, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT text_revision_attempt"); e != nil {
		return e
	}
	var de *domain.Error
	if !errors.As(cause, &de) {
		return cause
	}
	c.EditLeases = nil
	propReceipt, e := propReceiptEligible(ctx, tx, c)
	if e != nil {
		return e
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO text_revision_admissions(id,workspace_id,project_id,branch_id,actor_id,request_hash,request,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, c.CommandID, c.WorkspaceID, c.ProjectID, c.BranchID, c.Actor.ID, fingerprint, raw, de.Code, de.Message); e != nil {
		return e
	}
	if propReceipt || isTimelineReceiptCommand(c.Type) || isReferenceReceiptCommand(c.Type) || c.Type == domain.ComicCommand || c.Type == "take.select" || c.Type == "take.clear" || c.Type == "take.reuse" || isNovelEpisodeCommand(c.Type) || c.Type == "command.undo" || productReceiptEntity(c) != "" {
		if _, e = tx.Exec(ctx, `UPDATE text_revision_admissions SET request_json=$2,prop_receipt=$3 WHERE id=$1`, c.CommandID, string(raw), propReceipt); e != nil {
			return e
		}
	}
	r, e := textRevisionRejected(ctx, tx, c.CommandID)
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	if propReceipt || isTimelineReceiptCommand(c.Type) || isReferenceReceiptCommand(c.Type) || c.Type == domain.ComicCommand || c.Type == "take.select" || c.Type == "take.clear" || c.Type == "take.reuse" || isNovelEpisodeCommand(c.Type) || c.Type == "command.undo" || productReceiptEntity(c) != "" {
		return completeCommandRejectionError(r)
	}
	if c.Type == domain.ProjectRecipeCommand {
		return recipeRejectionError(r)
	}
	if isStoryOutlineCommand(c.Type) {
		return storyOutlineRejectionError(r)
	}
	if c.Type == domain.FilmStepApply {
		return filmRejectionError(r)
	}
	if isPaperExistingCommand(c.Type) {
		return paperExistingRejectionError(r)
	}
	return textRevisionRejectionError(r)
}
func (s *Store) TextRevisionCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (TextRevisionAcceptedReceipt, error) {
	var out TextRevisionAcceptedReceipt
	if !domain.ValidID(id) || !domain.ValidID(branch) || !domain.ValidID(project) {
		return out, domain.E("invalid_argument", "需要原命令与分支身份")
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
	var undone *string
	e = tx.QueryRow(ctx, `SELECT type,payload,result,request_hash,undone_by::text,semantic_request FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type IN ('content.revision.apply','content.revision.undo')`, id, p.WorkspaceID, project, branch, p.UserID).Scan(&kind, &payload, &result, &out.RequestHash, &undone, &semantic)
	if e == nil {
		out.Kind = "text-revision-command"
		out.SchemaVersion = 1
		out.State = "accepted"
		// The original semantic envelope is stored in CommandLog, never reconstructed
		// from the current snapshot. requestHash remains the opaque Go fingerprint:
		// JSONB may reorder RawMessage object keys, so clients compare structure.
		if len(semantic) == 0 || json.Unmarshal(semantic, &out.Request) != nil ||
			out.Request.CommandID != id || out.Request.Type != kind ||
			out.Request.WorkspaceID != p.WorkspaceID || out.Request.ProjectID != project ||
			out.Request.BranchID != branch || out.Request.Actor.ID != p.UserID ||
			out.Request.Actor.Kind != "user" || out.Request.SchemaVersion != 1 ||
			len(out.Request.EditLeases) != 0 || !sameTextRevisionJSON(out.Request.Payload, payload) {
			return TextRevisionAcceptedReceipt{}, domain.E("text_revision_receipt_unavailable", "原命令的完整语义回执暂不可用；请保留原提交身份")
		}
		out.UndoneBy = undone
		if e = json.Unmarshal(result, &out.Result); e != nil {
			return out, e
		}
		if e = s.CheckProject(ctx, p, project); e != nil {
			return TextRevisionAcceptedReceipt{}, e
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	rejected, e := textRevisionRejected(ctx, tx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "服务器暂未查到原命令回执；本次只查询，不能证明从未发送")
	}
	if e != nil {
		return out, e
	}
	if !isTextRevisionCommand(rejected.Request.Type) || rejected.Request.WorkspaceID != p.WorkspaceID || rejected.Request.ProjectID != project || rejected.Request.BranchID != branch || rejected.Request.Actor.ID != p.UserID {
		return out, domain.E("not_found", "原命令回执不在当前可见范围")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return out, textRevisionRejectionError(rejected)
}

// Callers share the existing canonical command-ID advisory lock. No old payload is exposed.
func textRevisionIDAvailable(ctx context.Context, q querier, id string) error {
	var occupied bool
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM text_revision_admissions WHERE id=$1)`, id).Scan(&occupied); e != nil {
		return e
	}
	if occupied {
		return domain.E("idempotency_conflict", "原命令身份已被永久拒绝记录占用")
	}
	return nil
}

func sameTextRevisionJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
