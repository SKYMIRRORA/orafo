package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

// Discover the immutable method parent without taking the child lock first.
// Ordinary hidden renders have no such link and keep their original lock order.
func lockProductVisualRenderMethod(ctx context.Context, tx pgx.Tx, render string) error {
	var parent string
	e := tx.QueryRow(ctx, `SELECT invocation_id FROM product_visual_method_renders WHERE render_id=$1`, render).Scan(&parent)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	return productVisualMethodLock(ctx, tx, parent)
}
func (s *ProductVisualLocal) validateMethodRenderBindingTx(ctx context.Context, tx pgx.Tx, scope Scope, b productVisualRenderBinding) error {
	var parent, size string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT invocation_id,output_size,request FROM product_visual_method_renders WHERE render_id=$1`, b.Admission.PlanID).Scan(&parent, &size, &raw)
	if errors.Is(e, pgx.ErrNoRows) && b.Method == nil {
		return nil
	}
	if e != nil {
		return e
	}
	if b.Method == nil {
		return productVisualLocalError("原方法渲染缺少固定父级记录")
	}
	r := b.Method.Request
	var original CreateProductVisualMethodRenderV1
	if json.Unmarshal(raw, &original) != nil || !reflect.DeepEqual(original.Request, r) || r.Action.InvocationID != parent || r.OutputSize != size || size != b.Admission.OutputSize || r.Design != b.Admission.Design || r.Action.SourceDigest != b.Source.Digest || r.Action.PlanDigest != b.Plan.Digest || b.Admission.PlanID != domain.ProductVisualDerivedID(r.Action.MessageID, "render", "fixed-artboard") {
		return productVisualLocalError("原渲染与方法、设计或完整请求不一致")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	record, e := data.ProductVisualMethodRecordTx(ctx, tx, p, scope.ProjectID, scope.BranchID, parent)
	if e != nil {
		return e
	}
	if record.SelectedBackground == nil || *record.SelectedBackground != b.Method.Background || record.Source.Digest != b.Source.Digest || record.Plan.Digest != b.Plan.Digest || record.RendererProfileDigest != b.Admission.ProfileDigest {
		return productVisualLocalError("原方法的实际来源或背景已变化")
	}
	var control string
	if e = tx.QueryRow(ctx, `SELECT control FROM production_plans WHERE id=$1`, parent).Scan(&control); e != nil {
		return e
	}
	if control == "pause" {
		return invocationError("PRODUCT_VISUAL_RENDER_PAUSED", "原方法已暂停，本地PNG与输入保留")
	}
	// Other size admissions and reviews increment the book revision, but do not
	// change this frozen design. Gate the actual source/permissions/control and
	// exact design instead of falsely invalidating sibling outputs.
	action := r.Action
	action.ExpectedRevision = record.Revision
	if e = data.ValidateProductVisualMethodActionTx(ctx, tx, p, record, action, s.Assets.VerifyProductVisualAsset); e != nil {
		return e
	}
	if e = data.VerifyProductVisualBackgroundTx(ctx, tx, p, record, b.Method.Background, s.Assets.VerifyProductVisualAsset); e != nil {
		return e
	}
	var design, productLayer, bgLayer string
	var selected []byte
	if e = tx.QueryRow(ctx, `SELECT design_id::text,product_layer_id::text,background_layer_id::text,composed_background FROM product_visual_method_designs WHERE invocation_id=$1 AND output_size=$2`, parent, size).Scan(&design, &productLayer, &bgLayer, &selected); e != nil {
		return e
	}
	var bg domain.ProductVisualCandidateV1
	if json.Unmarshal(selected, &bg) != nil || bg != b.Method.Background || design != r.Design.EntityID || productLayer != b.Admission.ProductLayerID || bgLayer != b.Method.BackgroundLayerID {
		return productVisualLocalError("原设计绑定已经改变")
	}
	return nil
}
