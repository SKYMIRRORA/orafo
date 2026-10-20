package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"time"
)

type ResearchMethodControlV1 struct {
	Action domain.ResearchMethodActionV1 `json:"action"`
	Kind   string                        `json:"kind"`
	Reason string                        `json:"reason"`
}

func (v ResearchMethodControlV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if v.Kind != "pause" && v.Kind != "resume" && v.Kind != "end" || strings.TrimSpace(v.Reason) == "" || len(v.Reason) > 4000 {
		return invocationError("RESEARCH_CONTROL_INVALID", "请选择暂停、继续原制作或结束，并写明理由")
	}
	return nil
}
func (v *ResearchMethodControlV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodControlV1
	if e := domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "kind", "reason"}, nil); e != nil {
		return e
	}
	return v.Validate()
}

type ResearchMethodControlReceiptV1 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	Kind             string                   `json:"kind"`
	State            string                   `json:"state"`
	Scope            SkillInvocationScopeV1   `json:"scope"`
	InvocationID     string                   `json:"invocationId"`
	MessageID        string                   `json:"messageId"`
	Request          *ResearchMethodControlV1 `json:"request,omitempty"`
	CanonicalRequest string                   `json:"canonicalRequest"`
	RequestHash      string                   `json:"requestHash"`
	Revision         int64                    `json:"revision"`
	Control          string                   `json:"control"`
	RunIDs           []string                 `json:"runIds"`
	Code             string                   `json:"code"`
	Message          string                   `json:"message"`
	RecordedAt       *time.Time               `json:"recordedAt,omitempty"`
}

func scanResearchControl(row rowScanner) (ResearchMethodControlReceiptV1, error) {
	var v ResearchMethodControlReceiptV1
	var msg, id, actor, kind, canonical, hash, state, op, ws, project, branch string
	var raw []byte
	var at time.Time
	if e := row.Scan(&msg, &id, &actor, &kind, &canonical, &hash, &state, &op, &raw, &at, &ws, &project, &branch); e != nil {
		return v, e
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	if v.SchemaVersion != 1 || v.Kind != "research-control-receipt" || v.State != state || v.Scope != (SkillInvocationScopeV1{WorkspaceID: ws, ProjectID: project, BranchID: branch, ActorID: actor}) || v.InvocationID != id || v.MessageID != msg || v.Request == nil || v.Request.Validate() != nil || kind != "control."+v.Request.Kind || v.Request.Action.InvocationID != id || v.Request.Action.MessageID != msg || v.Request.Action.BranchID != branch || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.CanonicalRequest != canonical || v.RequestHash != hash || op != domain.ResearchMethodDerivedID(msg, "operation", kind) {
		return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原控制回执身份不能完整核对")
	}
	c, h := invocationCanonical(invocationScope(v.Scope), *v.Request)
	if c != canonical || h != hash {
		return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原控制完整请求不同")
	}
	if state == "applied" {
		control := v.Request.Kind
		if control == "resume" {
			control = ""
		}
		if control == "end" {
			control = "cancel"
		}
		if v.Revision != v.Request.Action.ExpectedRevision+1 || v.Control != control || v.RunIDs == nil || v.Code != "RESEARCH_CONTROL_APPLIED" {
			return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原控制已应用证明不同")
		}
	}
	if state != "applied" && (state != "rejected" || v.Code != "RESEARCH_CONTROL_REJECTED" || v.Revision != 0 || v.Control != "" || len(v.RunIDs) != 0) {
		return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原控制拒绝证明不同")
	}
	seen := map[string]bool{}
	for _, id := range v.RunIDs {
		if !domain.ValidProjectRecipeID(id) || seen[id] {
			return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原控制运行清单不同")
		}
		seen[id] = true
	}
	return v, nil
}
func (r *Repository) ResearchMethodControlReceipt(ctx context.Context, scope Scope, id, message string) (ResearchMethodControlReceiptV1, error) {
	out := ResearchMethodControlReceiptV1{SchemaVersion: 1, Kind: "research-control-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message, RunIDs: []string{}, Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原控制记录；请保留原身份查询"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("RESEARCH_CONTROL_INVALID", "原控制身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = data.ResearchMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id, false); e != nil {
		return out, runtimeDomainError(e)
	}
	v, e := scanResearchControl(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.message_id=$1 AND a.kind IN('control.pause','control.resume','control.end')`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != invocationIdentity(scope) || v.InvocationID != id {
			return out, pgx.ErrNoRows
		}
		out = v
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ResearchMethodControlReceiptV1{}, e
	}
	return out, nil
}
func (s *Service) ControlResearchMethod(ctx context.Context, scope Scope, in ResearchMethodControlV1) (ResearchMethodControlReceiptV1, error) {
	var out ResearchMethodControlReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if in.Action.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	a := in.Action
	canonical, hash := invocationCanonical(scope, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, a.InvocationID)
	if e != nil {
		return out, e
	}
	if e = researchAdmissionLock(ctx, tx, scope, a.InvocationID); e != nil {
		return out, e
	}
	r, e := data.ResearchMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, true)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "research-message:"+a.MessageID); e != nil {
		return out, e
	}
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM research_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != "control."+in.Kind {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原操作身份已属于另一动作")
		}
		old, e := scanResearchControl(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.message_id=$1`, a.MessageID))
		if e != nil {
			return out, e
		}
		if old.Scope != invocationIdentity(scope) || old.InvocationID != a.InvocationID || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原控制请求不能替换内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = ResearchMethodControlReceiptV1{SchemaVersion: 1, Kind: "research-control-receipt", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, RunIDs: []string{}, RecordedAt: &at}
	nested, e := tx.Begin(ctx)
	if e != nil {
		return out, e
	}
	cause := s.applyResearchControl(ctx, nested, scope, in, p, r, &out)
	if cause != nil {
		if e = nested.Rollback(ctx); e != nil {
			return out, e
		}
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !researchControlDurable(re.Code) {
			return out, cause
		}
		out.State = "rejected"
		out.Code = "RESEARCH_CONTROL_REJECTED"
		out.Message = re.Error()
		out.Revision = 0
		out.Control = ""
		out.RunIDs = []string{}
	} else {
		if e = nested.Commit(ctx); e != nil {
			return out, e
		}
		out.State = "applied"
		out.Code = "RESEARCH_CONTROL_APPLIED"
		out.Message = "原控制已登记，原文与已发出结果保留；未知结果不当作已结束"
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.MessageID, a.InvocationID, scope.ActorID, "control."+in.Kind, canonical, hash, out.State, domain.ResearchMethodDerivedID(a.MessageID, "operation", "control."+in.Kind), marshal(out), at); e != nil {
		return out, e
	}
	if out.State == "applied" {
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,action_id,current_plan,source_preview,working_state,working_digest) SELECT invocation_id,revision,$2,current_plan,source_preview,working_state,working_digest FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID, a.MessageID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=records_revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	out, e = scanResearchControl(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Service) applyResearchControl(ctx context.Context, tx pgx.Tx, scope Scope, in ResearchMethodControlV1, p ProductionPlan, r data.ResearchMethodRecordV1, out *ResearchMethodControlReceiptV1) error {
	if r.Revision != in.Action.ExpectedRevision || r.CurrentPlan.SourcesDigest != in.Action.SourcesDigest {
		return invocationError("RESEARCH_CONTROL_CHANGED", "原制作修订或资料已变化")
	}
	if r.Lifecycle != "active" || p.State.Terminal() || p.Control == "cancel" {
		return invocationError("RESEARCH_CONTROL_CLOSED", "原制作已结束或正在结束，保留原记录")
	}
	var received bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_actions WHERE invocation_id=$1 AND state='received')`, p.ID).Scan(&received); e != nil {
		return e
	}
	if in.Kind == "end" && received {
		return invocationError("RESEARCH_CONTROL_PENDING", "仍有已收到但未完成的原保存，请先核对并明确继续原操作，不能把未知保存当作不存在")
	}
	control := in.Kind
	if in.Kind == "end" {
		control = "cancel"
	}
	if in.Kind == "resume" {
		control = ""
		if p.Control != "pause" {
			return invocationError("RESEARCH_CONTROL_INVALID", "只有已暂停的原制作可以继续")
		}
		var within bool
		if e := tx.QueryRow(ctx, `SELECT now()<created_at+make_interval(secs=>(initial_plan->'input'->'budget'->>'maxDurationSeconds')::int) FROM research_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&within); e != nil {
			return e
		}
		if !within {
			return invocationError("RESEARCH_CONTROL_EXPIRED", "原制作时限已到，不能延长原时限")
		}
		fresh, e := data.ResolveResearchMethodSourcesTx(s.Repo.researchSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: scope.BranchID, Sources: r.CurrentPlan.Input.Sources, NoSources: r.CurrentPlan.Input.NoSources})
		if e != nil {
			return runtimeDomainError(e)
		}
		if fresh.Digest != r.Sources.Digest {
			return invocationError("RESEARCH_SOURCE_CHANGED", "原资料或权限已变化，未继续")
		}
	}
	rows, e := tx.Query(ctx, `SELECT run_id FROM research_method_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown') ORDER BY run_id`, p.ID)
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
		if e = validateResearchMethodModelRun(run); e != nil {
			return e
		}
		unknown, e := invocationUnresolved(ctx, tx, id)
		if e != nil {
			return e
		}
		if in.Kind == "resume" && (unknown || run.State == WaitingExternal || run.State == Interrupted) {
			return invocationError("RESEARCH_MODEL_PENDING", "原模型结果仍未知，只能核对原运行")
		}
		if run.State.Terminal() {
			continue
		}
		if in.Kind == "resume" {
			if s.Gateway == nil {
				return invocationError("RESEARCH_METHOD_CONFIGURATION_UNAVAILABLE", "文字服务暂不可核对")
			}
			_, config, e := s.Gateway.DomainMethodConfiguration("text.generate")
			if e != nil {
				return e
			}
			if config != run.ResearchMethodModel.ConfigurationID {
				return invocationError("RESEARCH_METHOD_CONFIGURATION_CHANGED", "原运行服务配置已变化")
			}
		}
		kind := in.Kind
		if kind == "end" {
			kind = "cancel"
		}
		message := domain.ResearchMethodDerivedID(in.Action.MessageID, "runtime-input", id)
		input := Input{MessageID: message, RunID: id, Kind: kind, Text: in.Reason, ExpectedPlanRevision: run.PlanRevision}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision)VALUES($1,$2,$3,$4,$5)`, message, id, kind, in.Reason, run.PlanRevision); e != nil {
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
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id)VALUES($1,'signal',$2)`, id, message); e != nil {
			return e
		}
		out.RunIDs = append(out.RunIDs, id)
	}
	if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2,revision=revision+1 WHERE id=$1`, p.ID, control); e != nil {
		return e
	}
	lifecycle := "active"
	if in.Kind == "end" {
		lifecycle = "ending"
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET revision=revision+1,lifecycle=$2,reason=$3,updated_at=now() WHERE invocation_id=$1`, p.ID, lifecycle, in.Reason); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, in.Action.MessageID); e != nil {
		return e
	}
	out.Revision = r.Revision + 1
	out.Control = control
	return nil
}

func researchControlDurable(code string) bool {
	switch code {
	case "RESEARCH_CONTROL_CHANGED", "RESEARCH_CONTROL_CLOSED", "RESEARCH_CONTROL_PENDING", "RESEARCH_CONTROL_INVALID", "RESEARCH_CONTROL_EXPIRED", "RESEARCH_MODEL_PENDING", "RESEARCH_SOURCE_CHANGED", "RESEARCH_METHOD_CONFIGURATION_CHANGED":
		return true
	}
	return false
}
