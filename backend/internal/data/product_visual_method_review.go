package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

// The execution owner supplies this capability. Requests cannot supply or
// bypass the actual render/Run/Sink/source and saved-design verification.
type ProductVisualOutputVerifier func(context.Context, pgx.Tx, Principal, ProductVisualMethodRecordV1, domain.ProductVisualOutputPinV1) error

// Server-owned lifecycle bridge. Lock runs after the method parent and before
// project/member locks; Commit joins the exact same human-review transaction.
type ProductVisualReviewHooks struct {
	Lock   func(context.Context, pgx.Tx, domain.ProductVisualReviewRequestV1) error
	Commit func(context.Context, pgx.Tx, ProductVisualMethodRecordV1, domain.ProductVisualReviewRequestV1) error
}

type ProductVisualReviewReceiptV1 struct {
	SchemaVersion    int                                  `json:"schemaVersion"`
	Kind             string                               `json:"kind"`
	State            string                               `json:"state"`
	Scope            domain.ProductVisualScopeV1          `json:"scope"`
	InvocationID     string                               `json:"invocationId"`
	MessageID        string                               `json:"messageId"`
	Request          *domain.ProductVisualReviewRequestV1 `json:"request"`
	CanonicalRequest string                               `json:"canonicalRequest"`
	RequestHash      string                               `json:"requestHash"`
	Revision         int64                                `json:"revision"`
	Code             string                               `json:"code"`
	Message          string                               `json:"message"`
	RecordedAt       *time.Time                           `json:"recordedAt"`
}

func productVisualReviewCanonical(scope domain.ProductVisualScopeV1, r domain.ProductVisualReviewRequestV1) string {
	return string(marshalJSON(struct {
		Scope   domain.ProductVisualScopeV1         `json:"scope"`
		Request domain.ProductVisualReviewRequestV1 `json:"request"`
	}{scope, r}))
}
func productVisualReviewDurable(code string) bool {
	switch code {
	case "product_visual_method_conflict", "product_visual_source_changed", "product_visual_review_invalid", "product_visual_review_incomplete", "product_visual_review_unresolved", "product_visual_unknown_inferred", "product_visual_output_invalid", "product_visual_output_changed", "product_visual_plan_changed":
		return true
	}
	return false
}
func scanProductVisualReviewReceipt(row interface{ Scan(...any) error }) (ProductVisualReviewReceiptV1, error) {
	var out ProductVisualReviewReceiptV1
	var id, invocation, actor, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &invocation, &actor, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	if kind != "output.review" {
		return out, domain.E("idempotency_conflict", "原动作身份已用于另一种操作")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "product-visual-review-receipt" || out.State != state || out.MessageID != id || out.InvocationID != invocation || out.Scope.ActorID != actor || out.Request == nil || out.Request.Action.MessageID != id || out.Request.Action.InvocationID != invocation || out.Request.Action.BranchID != out.Scope.BranchID || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || Hash(canonical) != hash || productVisualReviewCanonical(out.Scope, *out.Request) != canonical {
		return ProductVisualReviewReceiptV1{}, productVisualMethodUnverifiable("原逐图检查回执无法完整核对")
	}
	if state == "accepted" {
		if out.Code != "PRODUCT_VISUAL_REVIEW_RECORDED" || out.Revision != out.Request.Action.ExpectedRevision+1 || out.Request.Review.ReviewerID != actor {
			return ProductVisualReviewReceiptV1{}, productVisualMethodUnverifiable("原接受记录身份不一致")
		}
	} else if state != "rejected" || out.Revision != 0 || !productVisualReviewDurable(out.Code) {
		return ProductVisualReviewReceiptV1{}, productVisualMethodUnverifiable("原拒绝记录不可核对")
	}
	return out, nil
}

const productVisualReviewColumns = `message_id,invocation_id,actor_id::text,kind,state,canonical_request,request_hash,receipt,recorded_at`

func (s *Store) ProductVisualReviewReceipt(ctx context.Context, p Principal, project, branch, invocation, id string) (ProductVisualReviewReceiptV1, error) {
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
	out := ProductVisualReviewReceiptV1{SchemaVersion: 1, Kind: "product-visual-review-receipt", State: "not_found", Scope: scope, InvocationID: invocation, MessageID: id, Code: "PRODUCT_VISUAL_RECORD_NOT_VISIBLE", Message: "当前可见快照未读到原记录；保留原ID和请求核对，不代表从未受理"}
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
	v, e := scanProductVisualReviewReceipt(tx.QueryRow(ctx, `SELECT `+productVisualReviewColumns+` FROM product_visual_method_actions WHERE message_id=$1`, id))
	if e == nil {
		if v.Scope != scope || v.InvocationID != invocation {
			return out, domain.E("not_found", "原回执不属于当前身份范围")
		}
		out = v
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ProductVisualReviewReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}

func (s *Store) ReviewProductVisualOutput(ctx context.Context, p Principal, project string, in domain.ProductVisualReviewRequestV1, sourceVerifier ProductVisualAssetVerifier, outputVerifier ProductVisualOutputVerifier, hooks ...ProductVisualReviewHooks) (ProductVisualReviewReceiptV1, error) {
	var out ProductVisualReviewReceiptV1
	if e := in.Action.Validate(); e != nil {
		return out, e
	}
	if sourceVerifier == nil || outputVerifier == nil {
		return out, domain.E("capability_unavailable", "实际来源与成图校验暂不可用")
	}
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: in.Action.BranchID, ActorID: p.UserID}
	canonical := productVisualReviewCanonical(scope, in)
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
	if len(hooks) > 1 {
		return out, domain.E("capability_unavailable", "检查收尾配置无效")
	}
	if len(hooks) == 1 && hooks[0].Lock != nil {
		if e = hooks[0].Lock(ctx, tx, in); e != nil {
			return out, e
		}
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
	old, e := scanProductVisualReviewReceipt(tx.QueryRow(ctx, `SELECT `+productVisualReviewColumns+` FROM product_visual_method_actions WHERE message_id=$1`, in.Action.MessageID))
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
		if in.Review.ID != domain.ProductVisualDerivedID(in.Action.MessageID, "review", "output") || in.Review.ReviewerID != p.UserID || in.Review.Output.InvocationID != record.InvocationID || record.SelectedBackground == nil || in.Review.Output.Background != *record.SelectedBackground || in.Review.Output.RenderProfileDigest != record.RendererProfileDigest {
			e = domain.E("product_visual_review_invalid", "检查不属于本次作者、已选择背景或固定环境")
		}
	}
	if e == nil {
		e = outputVerifier(ctx, tx, p, record, in.Review.Output)
	}
	if e == nil {
		e = domain.ValidateProductVisualReviewV1(record.Source, record.Plan, in.Review.Output, in.Review)
	}
	state, code, message := "accepted", "PRODUCT_VISUAL_REVIEW_RECORDED", "逐项人工检查已记录；是否可成包仍以当前完整来源与全部尺寸为准"
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || !productVisualReviewDurable(de.Code) {
			return out, e
		}
		state, code, message = "rejected", de.Code, de.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualReviewReceiptV1{SchemaVersion: 1, Kind: "product-visual-review-receipt", State: state, Scope: scope, InvocationID: record.InvocationID, MessageID: in.Action.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		_, e = tx.Exec(ctx, `INSERT INTO product_visual_method_reviews(review_id,invocation_id,render_id,actor_id,review,review_hash,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.Review.ID, record.InvocationID, in.Review.Output.RenderID, p.UserID, marshalJSON(in.Review), domain.ProductVisualHash(in.Review), at)
		if e != nil {
			return ProductVisualReviewReceiptV1{}, e
		}
		if len(hooks) == 1 && hooks[0].Commit != nil {
			if e = hooks[0].Commit(ctx, tx, record, in); e != nil {
				return ProductVisualReviewReceiptV1{}, e
			}
		}
		if e = tx.QueryRow(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, record.InvocationID, record.Revision).Scan(&out.Revision); e != nil {
			return ProductVisualReviewReceiptV1{}, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO product_visual_method_actions(message_id,invocation_id,actor_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,'output.review',$4,$5,$6,$7,$8)`, in.Action.MessageID, record.InvocationID, p.UserID, state, canonical, hash, marshalJSON(out), at)
	if e != nil {
		return ProductVisualReviewReceiptV1{}, e
	}
	out, e = scanProductVisualReviewReceipt(tx.QueryRow(ctx, `SELECT `+productVisualReviewColumns+` FROM product_visual_method_actions WHERE message_id=$1`, in.Action.MessageID))
	if e != nil {
		return ProductVisualReviewReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}
