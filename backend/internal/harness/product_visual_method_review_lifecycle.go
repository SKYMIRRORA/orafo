package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

type productVisualReviewInputKey struct{}

func (s *ProductVisualLocal) lockMethodReviewRenderTx(ctx context.Context, tx pgx.Tx, in domain.ProductVisualReviewRequestV1) error {
	var found bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_renders WHERE invocation_id=$1 AND render_id=$2)`, in.Action.InvocationID, in.Review.Output.RenderID).Scan(&found); e != nil {
		return e
	}
	if !found {
		return domain.E("product_visual_output_changed", "原成图不属于此方法")
	}
	_, e := lockProduction(ctx, tx, in.Review.Output.RenderID)
	return e
}

// A human accepted/rejected QC record closes only its original local child.
// The ordinary input primitive records the decision; it never selects a Take.
func (s *ProductVisualLocal) settleMethodHumanReviewTx(ctx context.Context, tx pgx.Tx, record data.ProductVisualMethodRecordV1, in domain.ProductVisualReviewRequestV1) error {
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT review FROM product_visual_method_reviews WHERE review_id=$1 AND invocation_id=$2 AND render_id=$3 AND actor_id=$4`, in.Review.ID, record.InvocationID, in.Review.Output.RenderID, in.Review.ReviewerID).Scan(&raw); e != nil {
		return e
	}
	var saved domain.ProductVisualReviewV1
	if json.Unmarshal(raw, &saved) != nil || !reflect.DeepEqual(saved, in.Review) {
		return productVisualLocalError("原人工检查与持久化记录不一致")
	}
	p, e := lockProduction(ctx, tx, in.Review.Output.RenderID)
	if e != nil {
		return e
	}
	b, _, e := readProductVisualRenderBinding(ctx, tx, p.Scope, p.ID)
	if e != nil {
		return e
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, b.TaskID, p.ID))
	if e != nil {
		return e
	}
	if b.Method == nil || b.Method.Request.Action.InvocationID != record.InvocationID || t.RunID != in.Review.Output.PNG.RunID || t.Generation != in.Review.Output.PNG.Generation {
		return productVisualLocalError("检查不属于原渲染任务")
	}
	kind := "accept"
	if in.Review.Decision == "rejected" {
		kind = "cancel"
	}
	// Once a local task has been reviewed it remains historical. Repeating a new
	// QC record cannot reverse its prior terminal decision; a new design render
	// has its own task. The method review ledger retains the new explicit record.
	if t.State == "accepted" || t.State == "cancelled" {
		return nil
	}
	input := ProductionInput{MessageID: domain.ProductVisualDerivedID(in.Action.MessageID, "review-input", kind), PlanID: p.ID, ActorID: in.Review.ReviewerID, Kind: kind, TaskIDs: []string{t.ID}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: map[string]int64{t.ID: t.Revision}, Text: "原商品成图人工检查 " + in.Review.ID}
	trusted := context.WithValue(ctx, productVisualReviewInputKey{}, input)
	if _, e = s.Repo.acceptProductionInputTx(trusted, tx, input, false); e != nil {
		return e
	}
	if e = s.Repo.applyProductionInputs(trusted, tx, &p); e != nil {
		return e
	}
	var receipt string
	if e = tx.QueryRow(ctx, `SELECT receipt FROM production_inputs WHERE message_id=$1`, input.MessageID).Scan(&receipt); e != nil {
		return e
	}
	if receipt != "applied" {
		return productVisualLocalError("原制作任务未应用本次人工检查")
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3),($4,$5,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, input.MessageID, record.InvocationID, "orafo-plan-"+record.InvocationID)
	return e
}
