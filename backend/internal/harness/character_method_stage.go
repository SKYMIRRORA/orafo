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

func (r *Repository) characterStageReady(ctx context.Context, tx pgx.Tx, scope Scope, a domain.CharacterMethodActionV1) (data.CharacterMethodRecordV1, error) {
	record, e := data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, a.BranchID, a.InvocationID, true)
	if e != nil {
		return record, runtimeDomainError(e)
	}
	if record.Revision != a.ExpectedRevision || record.SourceDigest != a.SourceDigest {
		return record, invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "原计划版本或来源已变化，不能覆盖原动作")
	}
	if e = characterMethodLiveTx(ctx, tx, scope, a.InvocationID, nil); e != nil {
		return record, e
	}
	source, e := data.ResolveCharacterMethodSourceTx(r.characterMethodSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, record.SourceRequest)
	if e != nil {
		return record, runtimeDomainError(e)
	}
	if source.SourceDigest != record.SourceDigest {
		return record, invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "原来源已有方法外修改")
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_actions WHERE invocation_id=$1 AND state='received' AND message_id<>$2)`, a.InvocationID, a.MessageID).Scan(&pending); e != nil {
		return record, e
	}
	if pending {
		return record, invocationError("CHARACTER_METHOD_ACTION_PENDING", "原动作仍待核对，请先读取原编号结果")
	}
	return record, nil
}
func (r *Repository) characterViewPlanTx(ctx context.Context, tx pgx.Tx, record data.CharacterMethodRecordV1) (domain.CharacterMethodViewPlanV1, error) {
	var out domain.CharacterMethodViewPlanV1
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT selection FROM character_method_direction_selections WHERE invocation_id=$1`, record.InvocationID).Scan(&raw); e != nil {
		return out, e
	}
	var d domain.CharacterMethodDirectionPinV1
	if e := json.Unmarshal(raw, &d); e != nil {
		return out, e
	}
	input := record.Input
	return domain.CompileCharacterMethodViewPlanV1(record.Source, domain.CharacterMethodViewPlanRequestV1{SchemaVersion: 1, InvocationID: record.InvocationID, SourceDigest: record.SourceDigest, Direction: d, Directions: input.Directions, IdentityProposalTokens: input.IdentityProposalTokens, MaxRedoImages: input.MaxRedoImages, Slots: input.Slots, Size: input.Size, Budget: input.Budget})
}
func (r *Repository) PreviewCharacterMethodViewPlan(ctx context.Context, scope Scope, a domain.CharacterMethodActionV1) (domain.CharacterMethodViewPlanV1, error) {
	var out domain.CharacterMethodViewPlanV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	record, e := r.characterStageReady(ctx, tx, scope, a)
	if e != nil {
		return out, e
	}
	if record.Stage != "view-plan" {
		return out, invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "当前不是视图计划确认阶段")
	}
	return r.characterViewPlanTx(ctx, tx, record)
}
func scanCharacterStageReceipt(row rowScanner) (CharacterMethodStageReceiptV1, error) {
	var out CharacterMethodStageReceiptV1
	var raw []byte
	var canonical, hash, state, id, message string
	if e := row.Scan(&canonical, &hash, &state, &id, &message, &raw); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "character-method-stage-receipt" || out.Request == nil || out.CanonicalRequest != canonical || out.RequestHash != hash || out.State != state || out.InvocationID != id || out.MessageID != message || out.Request.Action.InvocationID != id || out.Request.Action.MessageID != message {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原阶段动作收据不完整")
	}
	c, h := invocationCanonical(invocationScope(out.Scope), *out.Request)
	if c != canonical || h != hash {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原阶段动作输入无法完整核对")
	}
	return out, nil
}
func (r *Repository) CharacterMethodStageReceipt(ctx context.Context, scope Scope, id, message string) (CharacterMethodStageReceiptV1, error) {
	out := CharacterMethodStageReceiptV1{SchemaVersion: 1, Kind: "character-method-stage-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message, Code: "CHARACTER_METHOD_RECORD_UNAVAILABLE", Message: "未读到原动作记录；不能据此声称没有发生，保留原编号核对"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id, false); e != nil {
		return out, e
	}
	saved, e := scanCharacterStageReceipt(tx.QueryRow(ctx, `SELECT `+characterMediaReceiptColumns+` FROM character_method_actions WHERE message_id=$1 AND kind IN('direction.select','view-plan.confirm','view.review','image.redo')`, message))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != out.Scope || saved.InvocationID != id {
		return out, pgx.ErrNoRows
	}
	return saved, nil
}
func (r *Repository) ExecuteCharacterMethodStage(ctx context.Context, scope Scope, in CharacterMethodStageRequestV1) (CharacterMethodStageReceiptV1, error) {
	var out CharacterMethodStageReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if in.Action.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	a := in.Action
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if _, e = data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	canonical, hash := invocationCanonical(scope, in)
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM character_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != in.Kind {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原消息已经登记其他动作")
		}
		old, err := scanCharacterStageReceipt(tx.QueryRow(ctx, `SELECT `+characterMediaReceiptColumns+` FROM character_method_actions WHERE message_id=$1`, a.MessageID))
		if err != nil {
			return out, err
		}
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原动作必须保留完整输入")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out = CharacterMethodStageReceiptV1{SchemaVersion: 1, Kind: "character-method-stage-receipt", State: "received", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt) VALUES($1,$2,$3,$4,$5,$6,'received',$7,$8)`, a.MessageID, a.InvocationID, scope.ActorID, in.Kind, canonical, hash, domain.CharacterMethodDerivedID(a.MessageID, "operation", in.Kind), marshal(out)); e != nil {
		return CharacterMethodStageReceiptV1{}, e
	}
	nested, e := tx.Begin(ctx)
	if e != nil {
		return CharacterMethodStageReceiptV1{}, e
	}
	record, cause := r.characterStageReady(ctx, nested, scope, a)
	if cause == nil {
		cause = r.characterStageApply(ctx, nested, scope, in, &record, &out)
	}
	if cause != nil {
		if e = nested.Rollback(ctx); e != nil {
			return CharacterMethodStageReceiptV1{}, e
		}
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !characterMethodDurableCode(re.Code) {
			return CharacterMethodStageReceiptV1{}, cause
		}
		out.State, out.Code, out.Message = "rejected", re.Code, re.Message
		out.Direction = nil
		out.Plan = nil
		out.Review = nil
		out.NextGeneration = 0
		out.Revision = 0
		out.Stage = ""
	} else {
		if e = nested.Commit(ctx); e != nil {
			return CharacterMethodStageReceiptV1{}, e
		}
		out.State, out.Code, out.Message = "applied", "CHARACTER_METHOD_ACTION_APPLIED", "原阶段动作已登记"
		out.Revision, out.Stage = record.Revision, record.Stage
	}
	if _, e = tx.Exec(ctx, `UPDATE character_method_actions SET state=$2,receipt=$3,applied_at=now() WHERE message_id=$1`, a.MessageID, out.State, marshal(out)); e != nil {
		return CharacterMethodStageReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return CharacterMethodStageReceiptV1{}, e
	}
	return out, nil
}
func (r *Repository) characterStageApply(ctx context.Context, tx pgx.Tx, scope Scope, in CharacterMethodStageRequestV1, record *data.CharacterMethodRecordV1, out *CharacterMethodStageReceiptV1) error {
	a := in.Action
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	charge := func(kind string) error {
		return runtimeDomainError(data.ConsumeCharacterMethodBudgetTx(ctx, tx, record, kind))
	}
	setStage := func(stage string) error {
		_, e := tx.Exec(ctx, `UPDATE character_method_invocations SET stage=$2,reason='',updated_at=now() WHERE invocation_id=$1`, a.InvocationID, stage)
		if e == nil {
			record.Stage = stage
		}
		return e
	}
	if in.Kind == "view-plan.confirm" {
		if record.Stage != "view-plan" {
			return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "当前不是视图计划确认阶段")
		}
		plan, e := r.characterViewPlanTx(ctx, tx, *record)
		if e != nil {
			return e
		}
		if plan.Digest != in.ExpectedPlanDigest {
			return invocationError("CHARACTER_METHOD_PLAN_CHANGED", "原视图计划已经变化")
		}
		if e = r.verifyCharacterImageTx(ctx, tx, p, record.Source.Scope, plan.Request.Direction.Candidate); e != nil {
			return e
		}
		if e = charge(in.Kind); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO character_method_view_plans(invocation_id,action_id,digest,plan) VALUES($1,$2,$3,$4)`, a.InvocationID, a.MessageID, plan.Digest, marshal(plan)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_items SET state='waiting_input',revision=revision+1 WHERE invocation_id=$1 AND kind='view' AND state='blocked'`, a.InvocationID); e != nil {
			return e
		}
		out.Plan = &plan
		return setStage("images")
	}
	var itemKind, itemState, genState, runID string
	var generation int
	var raw, spec []byte
	e := tx.QueryRow(ctx, `SELECT i.kind,i.state,i.generation,i.spec,g.state,g.run_id,g.candidate FROM character_method_items i JOIN character_method_generations g ON g.item_id=i.id AND g.generation=$3 WHERE i.invocation_id=$1 AND i.id=$2`, a.InvocationID, in.ItemID, in.Generation).Scan(&itemKind, &itemState, &generation, &spec, &genState, &runID, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return invocationError("CHARACTER_METHOD_CANDIDATE_UNAVAILABLE", "原候选尚不可读取，未虚构已完成")
	}
	if e != nil {
		return e
	}
	if generation != in.Generation {
		return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "图像槽已进入另一代次")
	}
	var proof CharacterMethodMediaResultV1
	if len(raw) > 0 && string(raw) != "null" {
		if e = json.Unmarshal(raw, &proof); e != nil {
			return e
		}
	}
	switch in.Kind {
	case "direction.select":
		if record.Stage != "direction" || record.Source.Identity == nil || itemKind != "direction" || itemState != "candidate" || genState != "candidate" || proof.Image == nil || proof.Image.SHA256 != in.ImageSHA256 {
			return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "需在方向阶段选择这张实际候选")
		}
		var pending bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_items WHERE invocation_id=$1 AND kind='direction' AND state NOT IN('candidate','failed','cancelled'))`, a.InvocationID).Scan(&pending); e != nil {
			return e
		}
		if pending {
			return invocationError("CHARACTER_METHOD_ACTION_PENDING", "原声明方向仍有未完成或未知候选，请先核对")
		}
		if e = r.verifyCharacterImageTx(ctx, tx, p, record.Source.Scope, *proof.Image); e != nil {
			return e
		}
		var d domain.CharacterMethodDirectionV1
		if e = json.Unmarshal(spec, &d); e != nil {
			return e
		}
		pin := domain.CharacterMethodDirectionPinV1{Direction: d, SourceDigest: record.SourceDigest, IdentityVersionID: record.Source.Identity.VersionID, IdentityContentHash: record.Source.Identity.ContentHash, Candidate: *proof.Image, SelectionID: domain.CharacterMethodDerivedID(a.MessageID, "selection", "direction"), SelectedBy: scope.ActorID}
		if e = pin.Validate(record.Source); e != nil {
			return e
		}
		if e = charge(in.Kind); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO character_method_direction_selections(invocation_id,action_id,item_id,generation,selection) VALUES($1,$2,$3,$4,$5)`, a.InvocationID, a.MessageID, in.ItemID, in.Generation, marshal(pin)); e != nil {
			return e
		}
		out.Direction = &pin
		return setStage("view-plan")
	case "view.review":
		if (record.Stage != "images" && record.Stage != "consistency") || itemKind != "view" || itemState != "candidate" || genState != "candidate" || proof.Candidate == nil {
			return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "本代视图尚未形成可检查的实际候选")
		}
		plan, e := r.characterViewPlanTx(ctx, tx, *record)
		if e != nil {
			return e
		}
		if in.Review.ReviewerID != scope.ActorID {
			return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "检查必须明确当前实际操作者")
		}
		if e = domain.ValidateCharacterMethodReviewV1(plan, *proof.Candidate, *in.Review); e != nil {
			return runtimeDomainError(e)
		}
		if e = r.verifyCharacterImageTx(ctx, tx, p, record.Source.Scope, proof.Candidate.Image); e != nil {
			return e
		}
		if e = r.verifyCharacterImageTx(ctx, tx, p, record.Source.Scope, plan.Request.Direction.Candidate); e != nil {
			return e
		}
		if e = charge(in.Kind); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO character_method_reviews(id,invocation_id,action_id,item_id,generation,reviewer_id,decision,review) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.Review.ID, a.InvocationID, a.MessageID, in.ItemID, in.Generation, scope.ActorID, in.Review.Decision, marshal(in.Review)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_items SET state=$2,revision=revision+1 WHERE id=$1`, in.ItemID, in.Review.Decision); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_generations SET state=$2 WHERE item_id=$1 AND generation=$3`, in.ItemID, in.Review.Decision, in.Generation); e != nil {
			return e
		}
		out.Review = in.Review
		var remaining int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM character_method_items WHERE invocation_id=$1 AND kind='view' AND state<>'accepted'`, a.InvocationID).Scan(&remaining); e != nil {
			return e
		}
		if remaining == 0 {
			return setStage("package")
		}
		return setStage("consistency")
	case "image.redo":
		if itemKind == "identity-proposal" || record.Stage == "package" || record.Stage == "complete" || itemKind == "direction" && record.Stage != "direction" || itemKind == "view" && record.Stage != "images" && record.Stage != "consistency" {
			return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "此阶段不允许替换该原候选")
		}
		unresolved, err := invocationUnresolved(ctx, tx, runID)
		if err != nil {
			return err
		}
		if unresolved || genState == "unknown" || genState == "queued" || genState == "running" {
			return invocationError("CHARACTER_METHOD_OUTCOME_UNKNOWN", "原结果仍待核对，不能通过新代次重复外部制作")
		}
		if itemState != "failed" && itemState != "cancelled" && itemState != "rejected" && !(itemKind == "direction" && itemState == "candidate") {
			return invocationError("CHARACTER_METHOD_ACTION_CONFLICT", "视图需先逐项检查并拒绝，已接受视图不自动替换")
		}
		if e = charge("redo"); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_items SET generation=generation+1,state='waiting_input',reason=$2,redo_note=$3,revision=revision+1 WHERE id=$1`, in.ItemID, in.Reason, in.RedoNote); e != nil {
			return e
		}
		out.NextGeneration = in.Generation + 1
		return nil
	}
	return invocationError("CHARACTER_METHOD_ACTION_INVALID", "未知阶段动作")
}
func (r *Repository) verifyCharacterImageTx(ctx context.Context, tx pgx.Tx, p data.Principal, scope domain.CharacterMethodScopeV1, pin domain.CharacterMethodImagePinV1) error {
	actual, e := data.CharacterMethodOriginalImageTx(r.characterMethodSourceContext(ctx), tx, p, scope, pin.TakeID)
	if e != nil {
		return runtimeDomainError(e)
	}
	if !reflect.DeepEqual(actual, pin) {
		return invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "原候选图片与固定版本不一致")
	}
	return nil
}
