package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"time"
)

func (s *ProductVisualLocal) productVisualBackgroundPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in ProductVisualBackgroundRequestV1, g *gateway.Gateway) (Run, error) {
	if e := in.validate(scope); e != nil {
		return Run{}, e
	}
	if e := projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return Run{}, e
	}
	if e := validateBranch(ctx, tx, scope, true); e != nil {
		return Run{}, e
	}
	if e := productVisualMethodLiveTx(ctx, tx, scope, in.Action.InvocationID, g); e != nil {
		return Run{}, e
	}
	actor := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	record, e := data.ProductVisualMethodRecordTx(ctx, tx, actor, scope.ProjectID, scope.BranchID, in.Action.InvocationID)
	if e != nil {
		return Run{}, runtimeDomainError(e)
	}
	if s.Assets == nil {
		return Run{}, invocationError("PRODUCT_VISUAL_METHOD_UNAVAILABLE", "原件读取暂不可用")
	}
	if e = data.ValidateProductVisualMethodActionTx(ctx, tx, actor, record, in.Action, s.Assets.VerifyProductVisualAsset); e != nil {
		return Run{}, runtimeDomainError(e)
	}
	var latest, used, redo int
	var open bool
	e = tx.QueryRow(ctx, `SELECT COALESCE((SELECT max(generation) FROM product_visual_method_backgrounds WHERE invocation_id=$1 AND item_id=$2),0),i.image_operations_used,(SELECT count(*) FROM product_visual_method_backgrounds WHERE invocation_id=$1 AND generation>1),EXISTS(SELECT 1 FROM product_visual_method_backgrounds b WHERE b.invocation_id=$1 AND (b.state IN('queued','running','waiting_external') OR EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=b.run_id AND a.status IN('dispatching','unknown_outcome','accepted_pending')))) FROM product_visual_method_invocations i WHERE i.invocation_id=$1`, record.InvocationID, in.DirectionID).Scan(&latest, &used, &redo, &open)
	if e != nil {
		return Run{}, e
	}
	if open {
		return Run{}, invocationError("PRODUCT_VISUAL_IMAGE_PENDING", "先核对原执行结果；不同时重做或重复派发")
	}
	if latest+1 != in.Generation {
		return Run{}, invocationError("PRODUCT_VISUAL_IMAGE_CONFLICT", "本方向代次已变化，不能覆盖旧图")
	}
	if used >= record.Plan.Cost.MaxExternalImageOperations || (in.Generation > 1 && redo >= record.Plan.Input.Budget.MaxRedoImages) {
		return Run{}, invocationError("PRODUCT_VISUAL_BUDGET_EXCEEDED", "本方法明确图片预算已用完")
	}
	if latest > 0 {
		var state string
		if e = tx.QueryRow(ctx, `SELECT state FROM product_visual_method_backgrounds WHERE invocation_id=$1 AND item_id=$2 AND generation=$3`, record.InvocationID, in.DirectionID, latest).Scan(&state); e != nil {
			return Run{}, e
		}
		if state != "failed" && state != "rejected" {
			return Run{}, invocationError("PRODUCT_VISUAL_IMAGE_CONFLICT", "仅明确失败或人工否决的背景可重做")
		}
	}
	if g == nil {
		return Run{}, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "图片服务暂不可用")
	}
	_, configuration, e := g.MethodConfiguration("image.generate")
	if e != nil {
		return Run{}, e
	}
	f := ProductVisualBackgroundSelectionV1{SchemaVersion: 1, InvocationID: record.InvocationID, OperationID: domain.ProductVisualDerivedID(in.Action.MessageID, "operation", "background"), RunID: domain.ProductVisualDerivedID(in.Action.MessageID, "run", "background"), SessionID: in.SessionID, DirectionID: in.DirectionID, Generation: in.Generation, RedoNote: in.RedoNote, Source: record.Source, Plan: record.Plan, ConfigurationID: configuration}
	f.Digest = productVisualBackgroundDigest(f)
	run, e := productVisualBackgroundRun(f)
	if e != nil {
		return run, e
	}
	_, request, e := compileProductVisualBackground(f)
	if e != nil {
		return run, e
	}
	return run, g.Validate(request)
}
func (s *ProductVisualLocal) PreviewProductVisualBackground(ctx context.Context, scope Scope, in ProductVisualBackgroundRequestV1, g *gateway.Gateway) (ProductVisualBackgroundPreviewV1, error) {
	var out ProductVisualBackgroundPreviewV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = productVisualMethodLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	run, e := s.productVisualBackgroundPreviewTx(ctx, tx, scope, in, g)
	if e != nil {
		return out, e
	}
	return productVisualBackgroundPreview(in, run), nil
}

const productVisualBackgroundReceiptColumns = `message_id,invocation_id,actor_id::text,kind,state,canonical_request,request_hash,receipt,recorded_at`

func scanProductVisualBackgroundReceipt(row rowScanner) (ProductVisualBackgroundReceiptV1, error) {
	var out ProductVisualBackgroundReceiptV1
	var id, invocation, actor, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &invocation, &actor, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "product-visual-background-receipt" || kind != "background.generate" || out.MessageID != id || out.InvocationID != invocation || out.Scope.ActorID != actor || out.State != state || out.Request == nil || out.Request.Request.Action.MessageID != id || out.Request.Request.Action.InvocationID != invocation || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景受理身份不完整")
	}
	c, h := invocationCanonical(invocationScope(out.Scope), *out.Request)
	if c != canonical || h != hash {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景完整请求无法核对")
	}
	if state == "accepted" {
		if out.Preview == nil || out.Code != "PRODUCT_VISUAL_IMAGE_ACCEPTED" || out.Revision != out.Request.Request.Action.ExpectedRevision+1 || !reflect.DeepEqual(out.Preview.Request, out.Request.Request) || out.Preview.Digest != out.Request.ExpectedPreviewDigest {
			return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景受理计划不完整")
		}
		run, e := productVisualBackgroundRun(out.Preview.Selection)
		if e != nil {
			return out, e
		}
		expected := productVisualBackgroundPreview(out.Request.Request, run)
		if !reflect.DeepEqual(expected, *out.Preview) {
			return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景预览摘要不一致")
		}
	} else if state != "rejected" || out.Preview != nil || out.Revision != 0 || !productVisualBackgroundDurableCode(out.Code) {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景拒绝状态不完整")
	}
	return out, nil
}
func productVisualBackgroundDurableCode(code string) bool {
	if productVisualMethodDurableCode(code) {
		return true
	}
	switch code {
	case "PRODUCT_VISUAL_METHOD_CONFLICT", "PRODUCT_VISUAL_IMAGE_INVALID", "PRODUCT_VISUAL_IMAGE_CONFLICT", "PRODUCT_VISUAL_BUDGET_EXCEEDED":
		return true
	}
	return false
}
func (s *ProductVisualLocal) ProductVisualBackgroundReceipt(ctx context.Context, scope Scope, id, message string) (ProductVisualBackgroundReceiptV1, error) {
	out := ProductVisualBackgroundReceiptV1{SchemaVersion: 1, Kind: "product-visual-background-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message, Code: "PRODUCT_VISUAL_RECORD_UNAVAILABLE", Message: "当前可见快照无原操作；保留原请求，仅显式使用原身份重试"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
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
	if _, e = data.ProductVisualMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id); e != nil {
		return out, e
	}
	saved, e := scanProductVisualBackgroundReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundReceiptColumns+` FROM product_visual_method_actions WHERE message_id=$1 AND kind='background.generate'`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if saved.Scope != out.Scope || saved.InvocationID != id {
			return out, pgx.ErrNoRows
		}
		out = saved
	}
	if e = readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return ProductVisualBackgroundReceiptV1{}, e
	}
	return out, nil
}
func (s *ProductVisualLocal) CreateProductVisualBackground(ctx context.Context, scope Scope, in CreateProductVisualBackgroundV1, g *gateway.Gateway) (ProductVisualBackgroundReceiptV1, error) {
	var out ProductVisualBackgroundReceiptV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "请先核对本次实际图片预览")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	action := in.Request.Action
	if e = productVisualMethodLock(ctx, tx, action.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if _, e = data.ProductVisualMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, action.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "product-visual-action:"+action.MessageID); e != nil {
		return out, e
	}
	if e = data.ProductVisualNonDesignActionIDTx(ctx, tx, action.MessageID); e != nil {
		return out, e
	}
	canonical, hash := invocationCanonical(scope, in)
	old, e := scanProductVisualBackgroundReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundReceiptColumns+` FROM product_visual_method_actions WHERE message_id=$1`, action.MessageID))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("PRODUCT_VISUAL_IMAGE_ID_CONFLICT", "原身份必须保留原范围与完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	runID := domain.ProductVisualDerivedID(action.MessageID, "run", "background")
	if e = rejectTextRunIDReuse(ctx, tx, runID); e != nil {
		return out, e
	}
	var used bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, runID).Scan(&used); e != nil {
		return out, e
	}
	if used {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_ID_CONFLICT", "原运行身份已有其他记录")
	}
	run, cause := s.productVisualBackgroundPreviewTx(ctx, tx, scope, in.Request, g)
	var preview ProductVisualBackgroundPreviewV1
	if cause == nil {
		preview = productVisualBackgroundPreview(in.Request, run)
		if preview.Digest != in.ExpectedPreviewDigest {
			cause = invocationError("PRODUCT_VISUAL_IMAGE_CONFLICT", "当前来源、参数与原预览不一致")
		}
	}
	state, code, message := "accepted", "PRODUCT_VISUAL_IMAGE_ACCEPTED", "背景已受理，原制作工作流执行；候选不等于人工选择"
	if cause != nil {
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !productVisualBackgroundDurableCode(re.Code) {
			return out, cause
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualBackgroundReceiptV1{SchemaVersion: 1, Kind: "product-visual-background-receipt", State: state, Scope: invocationIdentity(scope), InvocationID: action.InvocationID, MessageID: action.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &preview
		out.Revision = action.ExpectedRevision + 1
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return ProductVisualBackgroundReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_backgrounds(invocation_id,item_id,generation,operation_id,run_id,state,request) VALUES($1,$2,$3,$4,$5,'queued',$6)`, action.InvocationID, in.Request.DirectionID, in.Request.Generation, run.ProductionDomain.OperationID, run.ID, marshal(run.ProductVisualBackground)); e != nil {
			return ProductVisualBackgroundReceiptV1{}, e
		}
		tag, err := tx.Exec(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,image_operations_used=image_operations_used+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2`, action.InvocationID, action.ExpectedRevision)
		if err != nil {
			return ProductVisualBackgroundReceiptV1{}, err
		}
		if tag.RowsAffected() != 1 {
			return ProductVisualBackgroundReceiptV1{}, invocationError("PRODUCT_VISUAL_IMAGE_CONFLICT", "原方法修订已变化")
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_actions(message_id,invocation_id,actor_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,'background.generate',$4,$5,$6,$7,$8)`, action.MessageID, action.InvocationID, scope.ActorID, state, canonical, hash, marshal(out), at); e != nil {
		return ProductVisualBackgroundReceiptV1{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_run_admissions(run_id,message_id,invocation_id,state) VALUES($1,$2,$3,$4)`, runID, action.MessageID, action.InvocationID, state); e != nil {
		return ProductVisualBackgroundReceiptV1{}, e
	}
	out, e = scanProductVisualBackgroundReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundReceiptColumns+` FROM product_visual_method_actions WHERE message_id=$1`, action.MessageID))
	if e != nil {
		return ProductVisualBackgroundReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return ProductVisualBackgroundReceiptV1{}, e
	}
	return out, nil
}
