package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type ProductVisualBackgroundActionReceiptV1 struct {
	SchemaVersion    int                                     `json:"schemaVersion"`
	Kind             string                                  `json:"kind"`
	State            string                                  `json:"state"`
	Scope            domain.ProductVisualScopeV1             `json:"scope"`
	InvocationID     string                                  `json:"invocationId"`
	MessageID        string                                  `json:"messageId"`
	Request          *domain.ProductVisualBackgroundActionV1 `json:"request"`
	CanonicalRequest string                                  `json:"canonicalRequest"`
	RequestHash      string                                  `json:"requestHash"`
	Revision         int64                                   `json:"revision"`
	Code             string                                  `json:"code"`
	Message          string                                  `json:"message"`
	RecordedAt       *time.Time                              `json:"recordedAt"`
}

func productVisualBackgroundActionCanonical(scope domain.ProductVisualScopeV1, r domain.ProductVisualBackgroundActionV1) string {
	return string(marshalJSON(struct {
		Scope   domain.ProductVisualScopeV1            `json:"scope"`
		Request domain.ProductVisualBackgroundActionV1 `json:"request"`
	}{scope, r}))
}
func productVisualBackgroundActionDurable(code string) bool {
	switch code {
	case "product_visual_method_conflict", "product_visual_source_changed", "product_visual_background_invalid":
		return true
	}
	return false
}
func scanProductVisualBackgroundActionReceipt(row interface{ Scan(...any) error }) (ProductVisualBackgroundActionReceiptV1, error) {
	var out ProductVisualBackgroundActionReceiptV1
	var id, invocation, actor, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &invocation, &actor, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	if kind != "background.select" && kind != "background.reject" {
		return out, domain.E("idempotency_conflict", "原动作身份已用于另一种操作")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "product-visual-background-action-receipt" || out.State != state || out.MessageID != id || out.InvocationID != invocation || out.Scope.ActorID != actor || out.Request == nil || out.Request.Action.MessageID != id || out.Request.Action.InvocationID != invocation || out.Request.Action.BranchID != out.Scope.BranchID || kind != out.Request.Kind || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || Hash(canonical) != hash || productVisualBackgroundActionCanonical(out.Scope, *out.Request) != canonical {
		return ProductVisualBackgroundActionReceiptV1{}, productVisualMethodUnverifiable("原背景决定回执无法完整核对")
	}
	if state == "accepted" {
		if out.Code != "PRODUCT_VISUAL_BACKGROUND_DECIDED" || out.Revision != out.Request.Action.ExpectedRevision+1 {
			return ProductVisualBackgroundActionReceiptV1{}, productVisualMethodUnverifiable("原接受记录身份不一致")
		}
	} else if state != "rejected" || out.Revision != 0 || !productVisualBackgroundActionDurable(out.Code) {
		return ProductVisualBackgroundActionReceiptV1{}, productVisualMethodUnverifiable("原拒绝记录不可核对")
	}
	return out, nil
}

const productVisualBackgroundActionColumns = `message_id,invocation_id,actor_id::text,kind,state,canonical_request,request_hash,receipt,recorded_at`

func (s *Store) ProductVisualBackgroundActionReceipt(ctx context.Context, p Principal, project, branch, invocation, id string) (ProductVisualBackgroundActionReceiptV1, error) {
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
	out := ProductVisualBackgroundActionReceiptV1{SchemaVersion: 1, Kind: "product-visual-background-action-receipt", State: "not_found", Scope: scope, InvocationID: invocation, MessageID: id, Code: "PRODUCT_VISUAL_RECORD_NOT_VISIBLE", Message: "当前可见快照未读到原记录；保留原ID和请求核对，不代表从未受理"}
	for _, v := range []string{project, branch, invocation, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, domain.E("product_visual_action_invalid", "原回执身份无效")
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
	v, e := scanProductVisualBackgroundActionReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundActionColumns+` FROM product_visual_method_actions WHERE message_id=$1`, id))
	if e == nil {
		if v.Scope != scope || v.InvocationID != invocation {
			return out, domain.E("not_found", "原回执不属于当前身份范围")
		}
		out = v
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ProductVisualBackgroundActionReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}

func (s *Store) DecideProductVisualBackground(ctx context.Context, p Principal, project string, in domain.ProductVisualBackgroundActionV1, sourceVerifier ProductVisualAssetVerifier) (ProductVisualBackgroundActionReceiptV1, error) {
	var out ProductVisualBackgroundActionReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if sourceVerifier == nil {
		return out, domain.E("capability_unavailable", "实际来源与成图校验暂不可用")
	}
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.Action.BranchID, ActorID: p.UserID}
	canonical := productVisualBackgroundActionCanonical(scope, in)
	hash := Hash(canonical)
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualMethod(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = ProductVisualMethodAuthorityTx(ctx, tx, p, project, in.Action.BranchID, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "product-visual-action:"+in.Action.MessageID); e != nil {
		return out, e
	}
	if e = ProductVisualNonDesignActionIDTx(ctx, tx, in.Action.MessageID); e != nil {
		return out, e
	}
	old, e := scanProductVisualBackgroundActionReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundActionColumns+` FROM product_visual_method_actions WHERE message_id=$1`, in.Action.MessageID))
	if e == nil {
		if old.Scope != scope || old.InvocationID != in.Action.InvocationID || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "同一动作必须保留原身份和完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	record, e := ProductVisualMethodRecordTx(ctx, tx, p, project, in.Action.BranchID, in.Action.InvocationID)
	if e != nil {
		return out, e
	}
	if e = ValidateProductVisualMethodActionTx(ctx, tx, p, record, in.Action, sourceVerifier); e == nil {
		e = VerifyProductVisualBackgroundTx(ctx, tx, p, record, in.Candidate, sourceVerifier)
	}
	if e == nil {
		var dependent bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_designs WHERE invocation_id=$1)`, record.InvocationID).Scan(&dependent)
		if e == nil && dependent {
			e = productVisualMethodConflict("已有构图使用固定背景；不能静默替换，请保留原任务另行制作")
		}
	}
	state, code, message := "accepted", "PRODUCT_VISUAL_BACKGROUND_DECIDED", "人工背景决定已记录；原图仅作为背景，不采用到商品对象"
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || !productVisualBackgroundActionDurable(de.Code) {
			return out, e
		}
		state, code, message = "rejected", de.Code, de.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualBackgroundActionReceiptV1{SchemaVersion: 1, Kind: "product-visual-background-action-receipt", State: state, Scope: scope, InvocationID: record.InvocationID, MessageID: in.Action.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		if in.Kind == "background.select" {
			_, e = tx.Exec(ctx, `UPDATE product_visual_method_invocations SET selected_background=$2 WHERE invocation_id=$1`, record.InvocationID, marshalJSON(in.Candidate))
		} else {
			_, e = tx.Exec(ctx, `UPDATE product_visual_method_backgrounds SET state='rejected',reason=$2,updated_at=now() WHERE operation_id=$1`, in.Candidate.OperationID, in.Reason)
			if e == nil && record.SelectedBackground != nil && *record.SelectedBackground == in.Candidate {
				_, e = tx.Exec(ctx, `UPDATE product_visual_method_invocations SET selected_background=NULL WHERE invocation_id=$1`, record.InvocationID)
			}
		}
		if e != nil {
			return ProductVisualBackgroundActionReceiptV1{}, e
		}
		if e = tx.QueryRow(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, record.InvocationID, record.Revision).Scan(&out.Revision); e != nil {
			return ProductVisualBackgroundActionReceiptV1{}, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO product_visual_method_actions(message_id,invocation_id,actor_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.Action.MessageID, record.InvocationID, p.UserID, in.Kind, state, canonical, hash, marshalJSON(out), at)
	if e != nil {
		return ProductVisualBackgroundActionReceiptV1{}, e
	}
	out, e = scanProductVisualBackgroundActionReceipt(tx.QueryRow(ctx, `SELECT `+productVisualBackgroundActionColumns+` FROM product_visual_method_actions WHERE message_id=$1`, in.Action.MessageID))
	if e != nil {
		return ProductVisualBackgroundActionReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}

// Candidate proof comes from the original completed Run and Sink, not arbitrary
// Take IDs supplied by a browser. Selecting it never calls take.select.
func VerifyProductVisualBackgroundTx(ctx context.Context, tx pgx.Tx, p Principal, r ProductVisualMethodRecordV1, pin domain.ProductVisualCandidateV1, verify ProductVisualAssetVerifier) error {
	var actual []byte
	var state string
	var valid bool
	e := tx.QueryRow(ctx, `SELECT b.candidate,b.state,b.request->'source'=$6::jsonb AND b.request->'plan'=$7::jsonb AND x.state='succeeded' AND x.workspace_id=$8 AND x.project_id=$9 AND x.actor_id=$10 AND x.result->'artifactRefs'=$11::jsonb AND EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=x.id AND a.operation_id=x.id||'-step-0001' AND a.step=1 AND a.status='succeeded') AND NOT EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=x.id AND a.status IN('dispatching','unknown_outcome','accepted_pending')) AND NOT EXISTS(SELECT 1 FROM product_visual_method_backgrounds n WHERE n.invocation_id=b.invocation_id AND n.item_id=b.item_id AND n.generation>b.generation) FROM product_visual_method_backgrounds b JOIN runtime_runs x ON x.id=b.run_id WHERE b.invocation_id=$1 AND b.item_id=$2 AND b.generation=$3 AND b.operation_id=$4 AND b.run_id=$5`, r.InvocationID, pin.ItemID, pin.Generation, pin.OperationID, pin.RunID, marshalJSON(r.Source), marshalJSON(r.Plan), p.WorkspaceID, r.Source.Scope.ProjectID, p.UserID, marshalJSON([]string{"take:" + pin.TakeID})).Scan(&actual, &state, &valid)
	if errors.Is(e, pgx.ErrNoRows) {
		return productVisualMethodConflict("原背景候选已变化或不可读取")
	}
	if e != nil {
		return e
	}
	var stored domain.ProductVisualCandidateV1
	if json.Unmarshal(actual, &stored) != nil || stored != pin || !valid || state != "succeeded" || pin.Width != 1024 || pin.Height != 1024 || pin.AssetID == r.Source.Original.AssetID {
		return productVisualMethodConflict("原背景候选、代次或结果不能完整核对")
	}
	return VerifyProductVisualCandidateTx(ctx, tx, p, r.Source.Scope, pin, r.Source.Selection.Product.EntityID, pin.RunID+"-step-0001-output-0", verify)
}
