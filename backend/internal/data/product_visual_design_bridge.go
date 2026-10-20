package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type productVisualDesignBridge struct {
	plan         domain.ProductVisualDesignPlanV1
	verify       ProductVisualAssetVerifier
	designVerify ProductVisualDesignVerifier
}

func (b *productVisualDesignBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var parent, actor, workspace, project, branch string
	e := tx.QueryRow(ctx, `SELECT o.invocation_id,o.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text FROM product_visual_method_commands o JOIN production_plans p ON p.id=o.invocation_id WHERE o.command_id=$1 AND o.actor_id::text=p.actor_id`, c.CommandID).Scan(&parent, &actor, &workspace, &project, &branch)
	if e != nil {
		return e
	}
	if parent != b.plan.Request.Action.InvocationID || actor != p.UserID || workspace != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID {
		return domain.E("forbidden", "原构图不属于此方法与身份")
	}
	return lockProductVisualMethod(ctx, tx, parent)
}
func (b *productVisualDesignBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	a := b.plan.Request.Action
	receipt, e := scanProductVisualDesignReceipt(tx.QueryRow(ctx, `SELECT `+productVisualDesignReceiptColumns+` FROM product_visual_method_commands WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	semantic := c
	semantic.EditLeases = nil
	if receipt.State != "received" || receipt.Request == nil || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) || !sameTextRevisionJSON(marshalJSON(semantic), marshalJSON(b.plan.Command)) {
		return productVisualMethodConflict("原构图操作已改变，整次未写入")
	}
	compiled, e := compileProductVisualDesign(ctx, tx, p, project, b.plan.Request, b.verify, b.designVerify)
	if e != nil {
		return e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(b.plan)) {
		return productVisualMethodConflict("原构图完整变化或依赖已改变，整次未写入")
	}
	return removeProductVisualUndoneDesignBinding(ctx, tx, b.plan.Request)
}
func (b *productVisualDesignBridge) prepare(x *commandTx) {
	x.ctx = productVisualBrandContext(x.ctx, x.c, b.plan.DesignID, b.plan.Request)
	x.film = newFilmExecution(productVisualDesignPrimitive(b.plan.Request.Kind))
	x.film.collect = false
}
func (b *productVisualDesignBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return productVisualMethodConflict("实际构图完整变更与核对计划不一致")
	}
	return nil
}
func (b *productVisualDesignBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.plan.Request.Action
	receipt, e := scanProductVisualDesignReceipt(tx.QueryRow(ctx, `SELECT `+productVisualDesignReceiptColumns+` FROM product_visual_method_commands WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	if receipt.State != "received" || receipt.Request == nil || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) {
		return productVisualMethodConflict("原构图记录已改变")
	}
	switch b.plan.Request.Kind {
	case "design.create":
		_, e = tx.Exec(ctx, `INSERT INTO product_visual_method_designs(invocation_id,output_size,design_id,product_layer_id,background_layer_id,composed_background,command_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, a.InvocationID, b.plan.Request.OutputSize, b.plan.DesignID, b.plan.ProductLayerID, b.plan.BackgroundLayerID, marshalJSON(b.plan.Background), c.CommandID)
	case "design.update", "design.undo":
		// Undo-create removed the binding before the original entity delete. An
		// update/undo-update retains the design identity and its fixed background.
		_, e = tx.Exec(ctx, `UPDATE product_visual_method_designs SET command_id=$3 WHERE invocation_id=$1 AND output_size=$2`, a.InvocationID, b.plan.Request.OutputSize, c.CommandID)
	}
	if e != nil {
		return e
	}
	var revision int64
	if e = tx.QueryRow(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, a.InvocationID, a.ExpectedRevision).Scan(&revision); e != nil {
		return e
	}
	var storedHash string
	if e = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, c.CommandID).Scan(&storedHash); e != nil {
		return e
	}
	if storedHash != Hash(string(canonical)) {
		return productVisualMethodConflict("原命令完整摘要与构图记录不一致")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	receipt.State = "applied"
	receipt.Revision = revision
	receipt.Result = &result
	receipt.AppliedAt = &at
	receipt.Code = "PRODUCT_VISUAL_DESIGN_APPLIED"
	receipt.Message = "原构图已保存，实际图片仍须渲染并逐项核对"
	if _, e = tx.Exec(ctx, `UPDATE product_visual_method_commands SET state='applied',receipt=$2,applied_at=$3 WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(receipt), at); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID)
	return e
}
