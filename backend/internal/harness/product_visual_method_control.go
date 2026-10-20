package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"time"
)

type ProductVisualControlV1 struct {
	Action domain.ProductVisualActionV1 `json:"action"`
	Kind   string                       `json:"kind"`
	Reason string                       `json:"reason"`
}

func (v *ProductVisualControlV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualControlV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "kind", "reason"}); e != nil {
		return e
	}
	*v = ProductVisualControlV1(p)
	return v.Validate()
}
func (v ProductVisualControlV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if (v.Kind != "pause" && v.Kind != "resume" && v.Kind != "cancel") || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 1000 {
		return invocationError("PRODUCT_VISUAL_CONTROL_INVALID", "请选择暂停、继续原运行或结束，并写明理由")
	}
	return nil
}

type ProductVisualControlReceiptV1 struct {
	SchemaVersion    int                     `json:"schemaVersion"`
	Kind             string                  `json:"kind"`
	State            string                  `json:"state"`
	Scope            SkillInvocationScopeV1  `json:"scope"`
	InvocationID     string                  `json:"invocationId"`
	MessageID        string                  `json:"messageId"`
	Request          *ProductVisualControlV1 `json:"request"`
	CanonicalRequest string                  `json:"canonicalRequest"`
	RequestHash      string                  `json:"requestHash"`
	Revision         int64                   `json:"revision"`
	Control          string                  `json:"control"`
	RunIDs           []string                `json:"runIds"`
	RenderIDs        []string                `json:"renderIds"`
	Code             string                  `json:"code"`
	Message          string                  `json:"message"`
	RecordedAt       *time.Time              `json:"recordedAt"`
}

const productVisualControlColumns = `message_id,invocation_id,actor_id::text,kind,state,canonical_request,request_hash,receipt,recorded_at`

func productVisualControlDurable(code string) bool {
	switch code {
	case "PRODUCT_VISUAL_CONTROL_INVALID", "PRODUCT_VISUAL_METHOD_CONFLICT", "PRODUCT_VISUAL_SOURCE_CHANGED", "PRODUCT_VISUAL_METHOD_CLOSED", "PRODUCT_VISUAL_RUN_UNKNOWN", "PRODUCT_VISUAL_BUDGET_EXCEEDED", "METHOD_SELECTION_CONFLICT", "METHOD_CONFIGURATION_CONFLICT":
		return true
	}
	return false
}
func scanProductVisualControl(row rowScanner) (ProductVisualControlReceiptV1, error) {
	var v ProductVisualControlReceiptV1
	var id, parent, actor, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &parent, &actor, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return v, e
	}
	if !strings.HasPrefix(kind, "control.") {
		return v, invocationError("IDEMPOTENCY_CONFLICT", "原消息已有其他操作")
	}
	if json.Unmarshal(raw, &v) != nil || v.SchemaVersion != 1 || v.Kind != "product-visual-control-receipt" || v.Request == nil || v.Request.Validate() != nil || v.MessageID != id || v.InvocationID != parent || v.Scope.ActorID != actor || v.Request.Action.MessageID != id || v.Request.Action.InvocationID != parent || v.Request.Action.BranchID != v.Scope.BranchID || kind != "control."+v.Request.Kind || v.State != state || v.CanonicalRequest != canonical || v.RequestHash != hash || imageHash([]byte(canonical)) != hash || v.RecordedAt == nil || !v.RecordedAt.Equal(at) {
		return ProductVisualControlReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原控制回执无法完整核对")
	}
	scope := Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID}
	c, h := invocationCanonical(scope, *v.Request)
	if c != canonical || h != hash || v.RunIDs == nil || v.RenderIDs == nil {
		return ProductVisualControlReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原控制请求与身份不一致")
	}
	if state == "accepted" {
		control := v.Request.Kind
		if control == "resume" {
			control = ""
		}
		if v.Control != control || v.Revision != v.Request.Action.ExpectedRevision+1 || v.Code != "PRODUCT_VISUAL_CONTROL_RECORDED" {
			return ProductVisualControlReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原控制结果不一致")
		}
	} else if state != "rejected" || v.Revision != 0 || v.Control != "" || len(v.RunIDs) != 0 || len(v.RenderIDs) != 0 || !productVisualControlDurable(v.Code) {
		return ProductVisualControlReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原控制拒绝无法核对")
	}
	return v, nil
}
func (s *ProductVisualLocal) ProductVisualControlReceipt(ctx context.Context, scope Scope, parent, id string) (ProductVisualControlReceiptV1, error) {
	out := ProductVisualControlReceiptV1{SchemaVersion: 1, Kind: "product-visual-control-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: id, RunIDs: []string{}, RenderIDs: []string{}, Code: "PRODUCT_VISUAL_RECORD_NOT_VISIBLE", Message: "当前可见快照未读到原记录；保留原ID与请求核对，不代表从未受理"}
	for _, v := range []string{scope.ProjectID, scope.BranchID, parent, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, invocationError("PRODUCT_VISUAL_CONTROL_INVALID", "原记录身份无效")
		}
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if e := s.Store.CheckProject(ctx, p, scope.ProjectID); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = data.ProductVisualMethodAuthorityTx(ctx, tx, p, scope.ProjectID, scope.BranchID, false); e != nil {
		return out, e
	}
	v, e := scanProductVisualControl(tx.QueryRow(ctx, `SELECT `+productVisualControlColumns+` FROM product_visual_method_actions WHERE message_id=$1`, id))
	if e == nil {
		if v.Scope != invocationIdentity(scope) || v.InvocationID != parent {
			return out, pgx.ErrNoRows
		}
		out = v
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = s.Store.CheckProject(ctx, p, scope.ProjectID); e != nil {
		return ProductVisualControlReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}

// Parent -> every original local child (stable order) -> project/member -> Run.
// Never wait for a child Production lock while already holding project locks.
func lockProductVisualChildren(ctx context.Context, tx pgx.Tx, parent string) ([]ProductionPlan, error) {
	rows, e := tx.Query(ctx, `SELECT render_id FROM product_visual_method_renders WHERE invocation_id=$1 ORDER BY render_id`, parent)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := []ProductionPlan{}
	for _, id := range ids {
		p, e := lockProduction(ctx, tx, id)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, nil
}
func (s *ProductVisualLocal) ControlProductVisualMethod(ctx context.Context, scope Scope, in ProductVisualControlV1, g *gateway.Gateway) (ProductVisualControlReceiptV1, error) {
	var out ProductVisualControlReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	a := in.Action
	if a.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	parent, e := lockProduction(ctx, tx, a.InvocationID)
	if e != nil {
		return out, e
	}
	children, e := lockProductVisualChildren(ctx, tx, parent.ID)
	if e != nil {
		return out, e
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if e = data.ProductVisualMethodAuthorityTx(ctx, tx, p, scope.ProjectID, scope.BranchID, true); e != nil {
		return out, e
	}
	record, e := data.ProductVisualMethodRecordTx(ctx, tx, p, scope.ProjectID, scope.BranchID, parent.ID)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "product-visual-action:"+a.MessageID); e != nil {
		return out, e
	}
	if e = data.ProductVisualNonDesignActionIDTx(ctx, tx, a.MessageID); e != nil {
		return out, e
	}
	canonical, hash := invocationCanonical(scope, in)
	old, e := scanProductVisualControl(tx.QueryRow(ctx, `SELECT `+productVisualControlColumns+` FROM product_visual_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.InvocationID != parent.ID || old.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "同一控制身份必须保留完整原请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out = ProductVisualControlReceiptV1{SchemaVersion: 1, Kind: "product-visual-control-receipt", State: "accepted", Scope: invocationIdentity(scope), InvocationID: parent.ID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, RunIDs: []string{}, RenderIDs: []string{}, Code: "PRODUCT_VISUAL_CONTROL_RECORDED", Message: "原控制意图已登记；外部结果与本地渲染仍按原任务核对"}
	nested, e := tx.Begin(ctx)
	if e != nil {
		return out, e
	}
	cause := s.applyProductVisualControl(ctx, nested, scope, in, parent, children, record, g, &out)
	if cause != nil {
		if e = nested.Rollback(ctx); e != nil {
			return out, e
		}
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !productVisualControlDurable(re.Code) {
			return out, cause
		}
		out.State, out.Code, out.Message = "rejected", re.Code, re.Message
		out.Revision = 0
		out.Control = ""
		out.RunIDs = []string{}
		out.RenderIDs = []string{}
	} else if e = nested.Commit(ctx); e != nil {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out.RecordedAt = &at
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_actions(message_id,invocation_id,actor_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, a.MessageID, parent.ID, scope.ActorID, "control."+in.Kind, out.State, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanProductVisualControl(tx.QueryRow(ctx, `SELECT `+productVisualControlColumns+` FROM product_visual_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *ProductVisualLocal) applyProductVisualControl(ctx context.Context, tx pgx.Tx, scope Scope, in ProductVisualControlV1, parent ProductionPlan, children []ProductionPlan, record data.ProductVisualMethodRecordV1, g *gateway.Gateway, out *ProductVisualControlReceiptV1) error {
	a := in.Action
	if a.ExpectedRevision != record.Revision || a.SourceDigest != record.Source.Digest || a.PlanDigest != record.Plan.Digest {
		return invocationError("PRODUCT_VISUAL_METHOD_CONFLICT", "原方法版本已经变化，请核对当前记录")
	}
	var published bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_packages WHERE invocation_id=$1 AND registered_at IS NOT NULL)`, parent.ID).Scan(&published); e != nil {
		return e
	}
	if parent.State.Terminal() || parent.Control == "cancel" || published {
		return invocationError("PRODUCT_VISUAL_METHOD_CLOSED", "原方法已结束或已经成包；原件和回执保留")
	}
	control := in.Kind
	if control == "resume" {
		control = ""
		if g == nil {
			return invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "图片服务核对暂不可用")
		}
		if parent.Control != "pause" {
			return invocationError("PRODUCT_VISUAL_CONTROL_INVALID", "只有已暂停的原方法可以继续")
		}
		if _, e := tx.Exec(ctx, `UPDATE production_plans SET control='' WHERE id=$1`, parent.ID); e != nil {
			return e
		}
		if e := productVisualMethodLiveTx(ctx, tx, scope, parent.ID, g); e != nil {
			return e
		}
		if e := data.ValidateProductVisualMethodActionTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, record, a, s.Assets.VerifyProductVisualAsset); e != nil {
			return e
		}
	}
	rows, e := tx.Query(ctx, `SELECT run_id FROM product_visual_method_backgrounds WHERE invocation_id=$1 ORDER BY run_id`, parent.ID)
	if e != nil {
		return e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, id := range ids {
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, id))
		if e != nil {
			return e
		}
		if run.ProductVisualBackground == nil || run.ProductVisualBackground.InvocationID != parent.ID || invocationIdentity(run.Scope) != invocationIdentity(scope) {
			return invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原背景身份不一致")
		}
		unresolved, e := invocationUnresolved(ctx, tx, id)
		if e != nil {
			return e
		}
		if in.Kind == "resume" && (unresolved || run.State == WaitingExternal || run.State == Interrupted) {
			return invocationError("PRODUCT_VISUAL_RUN_UNKNOWN", "原外部结果仍不明；只能核对原运行，不能重新派发")
		}
		if run.State.Terminal() {
			continue
		}
		message := domain.ProductVisualDerivedID(a.MessageID, "runtime-input", id)
		input := Input{MessageID: message, RunID: id, Kind: in.Kind, Text: in.Reason, ExpectedPlanRevision: run.PlanRevision}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,$3,$4,$5)`, message, id, in.Kind, in.Reason, run.PlanRevision); e != nil {
			return e
		}
		if in.Kind != "resume" {
			if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET control=$2,revision=revision+1,updated_at=now() WHERE id=$1`, id, control); e != nil {
				return e
			}
		}
		if e = appendEvent(ctx, tx, id, "input.received", input); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, id, message); e != nil {
			return e
		}
		out.RunIDs = append(out.RunIDs, id)
	}
	for _, child := range children {
		if child.State.Terminal() {
			continue
		}
		b, _, e := readProductVisualRenderBinding(ctx, tx, child.Scope, child.ID)
		if e != nil {
			return e
		}
		if b.Method == nil || b.Method.Request.Action.InvocationID != parent.ID || invocationIdentity(child.Scope) != invocationIdentity(scope) {
			return productVisualLocalError("原本地子任务身份不一致")
		}
		task, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, b.TaskID, child.ID))
		if e != nil {
			return e
		}
		if task.State == "accepted" || task.State == "cancelled" {
			continue
		}
		if in.Kind == "resume" && task.Control == "" {
			continue
		}
		input := ProductionInput{MessageID: domain.ProductVisualDerivedID(a.MessageID, "render-control", child.ID), PlanID: child.ID, ActorID: scope.ActorID, Kind: in.Kind, TaskIDs: []string{task.ID}, ExpectedPlanRevision: child.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}, Text: in.Reason}
		if _, e = s.Repo.acceptProductionInputTx(ctx, tx, input, false); e != nil {
			return e
		}
		if e = s.Repo.applyProductionInputs(ctx, tx, &child); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, child.ID, "orafo-plan-"+child.ID, input.MessageID); e != nil {
			return e
		}
		out.RenderIDs = append(out.RenderIDs, child.ID)
	}
	if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2,revision=revision+1 WHERE id=$1`, parent.ID, control); e != nil {
		return e
	}
	if e = tx.QueryRow(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, parent.ID, record.Revision).Scan(&out.Revision); e != nil {
		return e
	}
	out.Control = control
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, parent.ID, "orafo-plan-"+parent.ID, a.MessageID)
	return e
}
