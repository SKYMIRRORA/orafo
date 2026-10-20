package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type productVisualMethodRenderPrepared struct {
	preview   ProductVisualMethodRenderPreviewV1
	record    data.ProductVisualMethodRecordV1
	admission ProductVisualRenderAdmissionV1
	method    productVisualMethodRenderParent
	profile   artboard.Profile
	image     domain.ProductVisualImageV1
}

func (s *ProductVisualLocal) prepareMethodRenderTx(ctx context.Context, tx pgx.Tx, scope Scope, r ProductVisualMethodRenderRequestV1) (productVisualMethodRenderPrepared, error) {
	var out productVisualMethodRenderPrepared
	if e := r.validate(scope); e != nil {
		return out, e
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	record, e := data.ProductVisualMethodRecordTx(ctx, tx, p, scope.ProjectID, scope.BranchID, r.Action.InvocationID)
	if e != nil {
		return out, e
	}
	if e = data.ValidateProductVisualMethodActionTx(ctx, tx, p, record, r.Action, s.Assets.VerifyProductVisualAsset); e != nil {
		return out, e
	}
	if record.SelectedBackground == nil {
		return out, invocationError("PRODUCT_VISUAL_RENDER_CONFLICT", "本方法尚未选定实际背景")
	}
	if e = data.VerifyProductVisualBackgroundTx(ctx, tx, p, record, *record.SelectedBackground, s.Assets.VerifyProductVisualAsset); e != nil {
		return out, e
	}
	var design, productLayer, bgLayer string
	var selected []byte
	if e = tx.QueryRow(ctx, `SELECT design_id::text,product_layer_id::text,background_layer_id::text,composed_background FROM product_visual_method_designs WHERE invocation_id=$1 AND output_size=$2`, record.InvocationID, r.OutputSize).Scan(&design, &productLayer, &bgLayer, &selected); e != nil {
		return out, e
	}
	var bg domain.ProductVisualCandidateV1
	if json.Unmarshal(selected, &bg) != nil || bg != *record.SelectedBackground || design != r.Design.EntityID {
		return out, invocationError("PRODUCT_VISUAL_RENDER_CONFLICT", "原设计或已选背景不一致")
	}
	// One original render for each saved design revision. A changed design is a
	// new explicit request; an unchanged design recovers the original task.
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_renders WHERE invocation_id=$1 AND output_size=$2 AND request->'request'->'design'->>'entityId'=$3 AND (request->'request'->'design'->>'revision')::bigint=$4)`, record.InvocationID, r.OutputSize, r.Design.EntityID, r.Design.Revision).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, invocationError("PRODUCT_VISUAL_RENDER_CONFLICT", "此设计版本已有原渲染，请查询原任务")
	}
	profile, e := s.ready(ctx)
	if e != nil {
		return out, e
	}
	if profile.Digest != record.RendererProfileDigest {
		return out, invocationError("PRODUCT_VISUAL_RENDER_UNAVAILABLE", "固定本地环境尚不可用")
	}
	var mime string
	if e = tx.QueryRow(ctx, `SELECT mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, bg.AssetID, scope.WorkspaceID, scope.ProjectID).Scan(&mime); e != nil {
		return out, e
	}
	proof, e := s.Assets.VerifyProductVisualAsset(ctx, p, domain.ProductVisualAssetV1{AssetID: bg.AssetID, SHA256: bg.SHA256, Bytes: bg.Bytes, MIMEType: mime, Width: bg.Width, Height: bg.Height})
	if e != nil {
		return out, e
	}
	if proof.Image == nil {
		return out, productVisualLocalError("原背景实际图像不可核验")
	}
	admission := ProductVisualRenderAdmissionV1{PlanID: domain.ProductVisualDerivedID(r.Action.MessageID, "render", "fixed-artboard"), Design: r.Design, Input: record.Plan.Input, ExpectedSourceDigest: record.Source.Digest, ExpectedPlanDigest: record.Plan.Digest, OutputSize: r.OutputSize, ProductLayerID: productLayer, ProfileDigest: profile.Digest}
	saved, e := s.Repo.freezeProduction(ctx, tx, scope, ProductionTaskSpec{TargetObjectID: design})
	if e != nil {
		return out, e
	}
	compiled, images, e := s.compileSavedDesignWithBackground(ctx, admission, record.Source, record.Plan, saved, profile, proof.Image, bgLayer)
	if e != nil {
		return out, e
	}
	preview := ProductVisualMethodRenderPreviewV1{SchemaVersion: 1, Kind: "product-visual-render-preview", Request: r, RenderID: admission.PlanID, Width: compiled.Board.Width, Height: compiled.Board.Height, Background: bg, ProfileDigest: profile.Digest, SavedDesignSHA256: domain.ProductVisualHash(saved.Properties), RenderSpecificationSHA256: domain.ProductVisualHash(struct {
		Request artboard.Request           `json:"request"`
		Images  []productVisualRenderImage `json:"images"`
	}{compiled, images})}
	preview.Digest = domain.ProductVisualHash(preview)
	out = productVisualMethodRenderPrepared{preview: preview, record: record, admission: admission, method: productVisualMethodRenderParent{Request: r, Background: bg, BackgroundLayerID: bgLayer}, profile: profile, image: *proof.Image}
	return out, nil
}
func (s *ProductVisualLocal) PreviewProductVisualMethodRender(ctx context.Context, scope Scope, r ProductVisualMethodRenderRequestV1) (ProductVisualMethodRenderPreviewV1, error) {
	var out ProductVisualMethodRenderPreviewV1
	if e := r.validate(scope); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = productVisualMethodLock(ctx, tx, r.Action.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	prepared, e := s.prepareMethodRenderTx(ctx, tx, scope, r)
	return prepared.preview, e
}
func productVisualRenderDurable(code string) bool {
	switch code {
	case "PRODUCT_VISUAL_RENDER_CONFLICT", "PRODUCT_VISUAL_RENDER_INVALID", "PRODUCT_VISUAL_METHOD_CONFLICT", "PRODUCT_VISUAL_SOURCE_CHANGED", "PRODUCT_VISUAL_PLAN_CHANGED":
		return true
	}
	return false
}
func scanProductVisualMethodRenderReceipt(row pgx.Row) (ProductVisualMethodRenderReceiptV1, error) {
	var out ProductVisualMethodRenderReceiptV1
	var id, parent, actor, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &parent, &actor, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	if kind != "render.start" {
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原身份已用于另一种操作")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "product-visual-render-receipt" || out.State != state || out.InvocationID != parent || out.MessageID != id || out.Scope.ActorID != actor || out.Request == nil || out.Request.Request.Action.InvocationID != parent || out.Request.Request.Action.MessageID != id || out.Request.Request.Action.BranchID != out.Scope.BranchID || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原渲染完整记录不可核对")
	}
	scope := Scope{WorkspaceID: out.Scope.WorkspaceID, ProjectID: out.Scope.ProjectID, BranchID: out.Scope.BranchID, ActorID: actor}
	c, h := invocationCanonical(scope, *out.Request)
	if c != canonical || h != hash {
		return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原渲染完整请求摘要不一致")
	}
	if state == "accepted" {
		if out.Preview == nil || out.Revision != out.Request.Request.Action.ExpectedRevision+1 || out.Code != "PRODUCT_VISUAL_RENDER_ACCEPTED" || !reflect.DeepEqual(out.Preview.Request, out.Request.Request) || out.Preview.Digest != out.Request.ExpectedPreviewDigest || out.Preview.RenderID != domain.ProductVisualDerivedID(id, "render", "fixed-artboard") {
			return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原接受渲染身份不一致")
		}
		v := *out.Preview
		v.Digest = ""
		if domain.ProductVisualHash(v) != out.Preview.Digest {
			return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原渲染预览摘要不一致")
		}
	} else if state != "rejected" || out.Preview != nil || out.Revision != 0 || !productVisualRenderDurable(out.Code) {
		return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原渲染拒绝记录不一致")
	}
	return out, nil
}
func (s *ProductVisualLocal) CreateProductVisualMethodRender(ctx context.Context, scope Scope, in CreateProductVisualMethodRenderV1) (ProductVisualMethodRenderReceiptV1, error) {
	var out ProductVisualMethodRenderReceiptV1
	r := in.Request
	a := r.Action
	if e := r.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("PRODUCT_VISUAL_RENDER_INVALID", "请先核对固定渲染计划")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = productVisualMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if _, e = data.ProductVisualMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "product-visual-action:"+a.MessageID); e != nil {
		return out, e
	}
	if e = data.ProductVisualNonDesignActionIDTx(ctx, tx, a.MessageID); e != nil {
		return out, e
	}
	canonical, hash := invocationCanonical(scope, in)
	old, e := scanProductVisualMethodRenderReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundReceiptColumns+` FROM product_visual_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash || old.Scope != invocationIdentity(scope) {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原渲染身份不能更换请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	prepared, cause := s.prepareMethodRenderTx(ctx, tx, scope, r)
	if cause == nil && prepared.preview.Digest != in.ExpectedPreviewDigest {
		cause = invocationError("PRODUCT_VISUAL_RENDER_CONFLICT", "原构图或渲染输入已改变")
	}
	state, code, message := "accepted", "PRODUCT_VISUAL_RENDER_ACCEPTED", "本地渲染已受理，仍需查看实际PNG并逐项核对"
	if cause != nil {
		var typed *RuntimeError
		if !errors.As(runtimeDomainError(cause), &typed) || !productVisualRenderDurable(typed.Code) {
			return out, cause
		}
		state, code, message = "rejected", typed.Code, typed.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualMethodRenderReceiptV1{SchemaVersion: 1, Kind: "product-visual-render-receipt", State: state, Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+prepared.admission.PlanID); e != nil {
			return out, e
		}
		var used bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_plans WHERE id=$1)`, prepared.admission.PlanID).Scan(&used); e != nil {
			return out, e
		}
		if used {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原渲染计划身份已有其他记录")
		}
		if _, e = s.admitProductVisualRenderTx(ctx, tx, scope, prepared.admission, prepared.record.Source, prepared.record.Plan, prepared.profile, &prepared.method, &prepared.image, prepared.method.BackgroundLayerID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_renders(render_id,invocation_id,output_size,request) VALUES($1,$2,$3,$4)`, prepared.admission.PlanID, a.InvocationID, r.OutputSize, marshal(in)); e != nil {
			return out, e
		}
		if e = tx.QueryRow(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, a.InvocationID, a.ExpectedRevision).Scan(&out.Revision); e != nil {
			return out, e
		}
		out.Preview = &prepared.preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_actions(message_id,invocation_id,actor_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,'render.start',$4,$5,$6,$7,$8)`, a.MessageID, a.InvocationID, scope.ActorID, state, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanProductVisualMethodRenderReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundReceiptColumns+` FROM product_visual_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *ProductVisualLocal) ProductVisualMethodRenderReceipt(ctx context.Context, scope Scope, parent, id string) (ProductVisualMethodRenderReceiptV1, error) {
	out := ProductVisualMethodRenderReceiptV1{SchemaVersion: 1, Kind: "product-visual-render-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: id, Code: "PRODUCT_VISUAL_RECORD_UNAVAILABLE", Message: "当前可见快照无原渲染；保留原身份和请求"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, pgx.ErrNoRows
	}
	if e := readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = data.ProductVisualMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, parent); e != nil {
		return out, e
	}
	old, e := scanProductVisualMethodRenderReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundReceiptColumns+` FROM product_visual_method_actions WHERE message_id=$1`, id))
	if e == nil {
		if old.Scope != out.Scope || old.InvocationID != parent {
			return out, pgx.ErrNoRows
		}
		out = old
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return ProductVisualMethodRenderReceiptV1{}, e
	}
	return out, nil
}
