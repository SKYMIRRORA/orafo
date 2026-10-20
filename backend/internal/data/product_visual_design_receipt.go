package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type ProductVisualDesignReceiptV1 struct {
	SchemaVersion    int                               `json:"schemaVersion"`
	Kind             string                            `json:"kind"`
	State            string                            `json:"state"`
	Scope            domain.ProductVisualScopeV1       `json:"scope"`
	InvocationID     string                            `json:"invocationId"`
	MessageID        string                            `json:"messageId"`
	Request          *domain.ProductVisualDesignPlanV1 `json:"request"`
	CanonicalRequest string                            `json:"canonicalRequest"`
	RequestHash      string                            `json:"requestHash"`
	Revision         int64                             `json:"revision"`
	Result           *domain.Result                    `json:"result"`
	Code             string                            `json:"code"`
	Message          string                            `json:"message"`
	RecordedAt       *time.Time                        `json:"recordedAt"`
	AppliedAt        *time.Time                        `json:"appliedAt"`
}
type ExecuteProductVisualDesignV1 struct {
	Plan       domain.ProductVisualDesignPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof          `json:"editLeases"`
}

func (v *ExecuteProductVisualDesignV1) UnmarshalJSON(raw []byte) error {
	type plain ExecuteProductVisualDesignV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"plan", "editLeases"}); e != nil {
		return e
	}
	*v = ExecuteProductVisualDesignV1(p)
	return nil
}
func productVisualDesignCanonical(scope domain.ProductVisualScopeV1, p domain.ProductVisualDesignPlanV1) (string, string) {
	p = normalizeProductVisualDesignPlan(p)
	b := marshalJSON(struct {
		Scope domain.ProductVisualScopeV1      `json:"scope"`
		Plan  domain.ProductVisualDesignPlanV1 `json:"plan"`
	}{scope, p})
	return string(b), Hash(string(b))
}

const productVisualDesignReceiptColumns = `message_id,invocation_id,actor_id::text,command_id::text,canonical_request,request_hash,state,receipt,received_at,applied_at`

func scanProductVisualDesignReceipt(row pgx.Row) (ProductVisualDesignReceiptV1, error) {
	var out ProductVisualDesignReceiptV1
	var id, parent, actor, command, canonical, hash, state string
	var raw []byte
	var at time.Time
	var applied *time.Time
	if e := row.Scan(&id, &parent, &actor, &command, &canonical, &hash, &state, &raw, &at, &applied); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "product-visual-design-receipt" || out.InvocationID != parent || out.MessageID != id || out.Scope.ActorID != actor || out.State != state || out.Request == nil || out.Request.Command.CommandID != command || out.Request.Request.Action.InvocationID != parent || out.Request.Request.Action.MessageID != id || out.Request.Command.Actor.ID != actor || out.Request.Command.WorkspaceID != out.Scope.WorkspaceID || out.Request.Command.ProjectID != out.Scope.ProjectID || out.Request.Command.BranchID != out.Scope.BranchID || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, productVisualMethodUnverifiable("原构图记录身份不完整")
	}
	normalized := normalizeProductVisualDesignPlan(*out.Request)
	out.Request = &normalized
	c, h := productVisualDesignCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash {
		return out, productVisualMethodUnverifiable("原构图完整请求摘要不一致")
	}
	if e := validProductVisualDesignPlan(*out.Request); e != nil {
		return out, e
	}
	if state == "applied" {
		if out.Code != "PRODUCT_VISUAL_DESIGN_APPLIED" || out.Revision != out.Request.Request.Action.ExpectedRevision+1 || out.Result == nil || out.Result.Replayed || out.Result.CommandID != command || out.Result.EventID < 1 || out.Result.BranchID != out.Scope.BranchID || out.AppliedAt == nil || applied == nil || !out.AppliedAt.Equal(*applied) || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(out.Result.Changes)), marshalJSON(out.Request.Changes)) {
			return out, productVisualMethodUnverifiable("原构图完整写入事实不一致")
		}
	} else if (state != "received" && state != "rejected") || out.Result != nil || out.AppliedAt != nil || applied != nil || out.Revision != 0 || (state == "rejected" && !permanentProductVisualDesignCode(out.Code)) {
		return out, productVisualMethodUnverifiable("原构图受理状态不一致")
	}
	return out, nil
}
func (s *Store) ProductVisualDesignReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (ProductVisualDesignReceiptV1, error) {
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
	out := ProductVisualDesignReceiptV1{SchemaVersion: 1, Kind: "product-visual-design-receipt", State: "not_found", Scope: scope, InvocationID: parent, MessageID: id, Code: "PRODUCT_VISUAL_RECORD_UNAVAILABLE", Message: "当前可见快照未读到原构图；保留原身份与完整请求"}
	for _, v := range []string{project, branch, parent, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, productVisualDesignInvalid("原构图身份无效")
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
	if e = ProductVisualMethodAuthorityTx(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	v, e := scanProductVisualDesignReceipt(tx.QueryRow(ctx, `SELECT `+productVisualDesignReceiptColumns+` FROM product_visual_method_commands WHERE message_id=$1`, id))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != scope || v.InvocationID != parent {
			return out, domain.E("not_found", "原构图不属于当前身份")
		}
		out = v
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ProductVisualDesignReceiptV1{}, e
	}
	return out, nil
}
func (s *Store) ReserveProductVisualDesign(ctx context.Context, p Principal, project string, plan domain.ProductVisualDesignPlanV1, verify ProductVisualAssetVerifier, designVerify ProductVisualDesignVerifier) (ProductVisualDesignReceiptV1, error) {
	var out ProductVisualDesignReceiptV1
	plan = normalizeProductVisualDesignPlan(plan)
	if e := validProductVisualDesignPlan(plan); e != nil {
		return out, e
	}
	a := plan.Request.Action
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}
	canonical, hash := productVisualDesignCanonical(scope, plan)
	if plan.Command.WorkspaceID != p.WorkspaceID || plan.Command.ProjectID != project || plan.Command.Actor.ID != p.UserID {
		return out, domain.E("forbidden", "原命令不属于当前身份")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualMethod(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, a.BranchID)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "product-visual-action:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanProductVisualDesignReceipt(tx.QueryRow(ctx, `SELECT `+productVisualDesignReceiptColumns+` FROM product_visual_method_commands WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原构图身份不能换用其他输入")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var used bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_actions WHERE message_id=$1 UNION ALL SELECT 1 FROM product_visual_method_package_operations WHERE message_id=$1)`, a.MessageID).Scan(&used); e != nil {
		return out, e
	}
	if used {
		return out, domain.E("idempotency_conflict", "原动作身份已有其他操作")
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(plan.Command.CommandID)); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1 UNION ALL SELECT 1 FROM product_visual_method_commands WHERE command_id=$1)`, plan.Command.CommandID).Scan(&used); e != nil {
		return out, e
	}
	if used {
		return out, domain.E("idempotency_conflict", "原命令身份已有记录")
	}
	compiled, e := compileProductVisualDesign(ctx, tx, p, row, plan.Request, verify, designVerify)
	if e != nil {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(plan)) {
		return out, productVisualMethodConflict("核对后的来源或完整构图变化已改变")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualDesignReceiptV1{SchemaVersion: 1, Kind: "product-visual-design-receipt", State: "received", Scope: scope, InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &plan, CanonicalRequest: canonical, RequestHash: hash, Code: "PRODUCT_VISUAL_DESIGN_RECEIVED", Message: "原完整构图操作已保存，尚未写入设计", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_commands(message_id,invocation_id,actor_id,command_id,canonical_request,request_hash,state,receipt,received_at) VALUES($1,$2,$3,$4,$5,$6,'received',$7,$8)`, a.MessageID, a.InvocationID, p.UserID, plan.Command.CommandID, canonical, hash, marshalJSON(out), at); e != nil {
		return out, e
	}
	out, e = scanProductVisualDesignReceipt(tx.QueryRow(ctx, `SELECT `+productVisualDesignReceiptColumns+` FROM product_visual_method_commands WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ExecuteProductVisualDesign(ctx context.Context, p Principal, project string, in ExecuteProductVisualDesignV1, verify ProductVisualAssetVerifier, designVerify ProductVisualDesignVerifier) (ProductVisualDesignReceiptV1, error) {
	in.Plan = normalizeProductVisualDesignPlan(in.Plan)
	receipt, e := s.ReserveProductVisualDesign(ctx, p, project, in.Plan, verify, designVerify)
	if e != nil {
		return receipt, e
	}
	if receipt.State != "received" {
		return receipt, nil
	}
	c := in.Plan.Command
	c.EditLeases = in.EditLeases
	if _, e = s.execute(ctx, p, c, &productVisualDesignBridge{plan: in.Plan, verify: verify, designVerify: designVerify}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && permanentProductVisualDesignCode(de.Code) {
			return s.rejectProductVisualDesign(ctx, p, project, in.Plan, de)
		}
		return receipt, e
	}
	a := in.Plan.Request.Action
	return s.ProductVisualDesignReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}
func permanentProductVisualDesignCode(code string) bool {
	switch code {
	case "product_visual_method_conflict", "product_visual_source_changed", "product_visual_design_invalid", "revision_conflict", "constraint_violation", "undo_conflict", "not_undoable", "no_change":
		return true
	}
	return false
}
func (s *Store) rejectProductVisualDesign(ctx context.Context, p Principal, project string, plan domain.ProductVisualDesignPlanV1, cause *domain.Error) (ProductVisualDesignReceiptV1, error) {
	var out ProductVisualDesignReceiptV1
	a := plan.Request.Action
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualMethod(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	out, e = scanProductVisualDesignReceipt(tx.QueryRow(ctx, `SELECT `+productVisualDesignReceiptColumns+` FROM product_visual_method_commands WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	canonical, hash := productVisualDesignCanonical(domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}, plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, domain.E("idempotency_conflict", "原构图身份不可更改")
	}
	if out.State != "received" {
		return out, nil
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, productVisualMethodConflict("原命令已有写入，不能改记为拒绝")
	}
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE product_visual_method_commands SET state='rejected',receipt=$2 WHERE message_id=$1`, a.MessageID, marshalJSON(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// Shared action identities span authoring, generation and human review. A
// received design retains the same message ID even before its command applies.
func ProductVisualNonDesignActionIDTx(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_commands WHERE message_id=$1 UNION ALL SELECT 1 FROM product_visual_method_package_operations WHERE message_id=$1)`, id).Scan(&used); e != nil {
		return e
	}
	if used {
		return domain.E("idempotency_conflict", "原动作身份已用于构图，请核对原回执")
	}
	return nil
}
func rejectReservedProductVisualCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_commands WHERE command_id=$1 UNION ALL SELECT 1 FROM product_visual_method_package_operations WHERE command_id=$1)`, id).Scan(&used); e != nil {
		return e
	}
	if used {
		return productVisualMethodConflict("此命令属于原商品构图操作，请从原方法核对")
	}
	return nil
}
