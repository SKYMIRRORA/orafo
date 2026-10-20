package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
)

type CharacterMethodControlV1 struct {
	Action domain.CharacterMethodActionV1 `json:"action"`
	Kind   string                         `json:"kind"`
	Reason string                         `json:"reason"`
}

func (v *CharacterMethodControlV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodControlV1
	var x plain
	if e := domain.StrictFilmJSON(raw, &x, []string{"action", "kind", "reason"}); e != nil {
		return e
	}
	*v = CharacterMethodControlV1(x)
	return v.Validate()
}
func (v CharacterMethodControlV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if v.Kind != "pause" && v.Kind != "resume" && v.Kind != "cancel" || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 1000 {
		return invocationError("CHARACTER_METHOD_CONTROL_INVALID", "请选择暂停、继续原运行或取消，并写明理由")
	}
	return nil
}

type CharacterMethodControlReceiptV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Kind          string                    `json:"kind"`
	State         string                    `json:"state"`
	Scope         SkillInvocationScopeV1    `json:"scope"`
	InvocationID  string                    `json:"invocationId"`
	MessageID     string                    `json:"messageId"`
	Request       *CharacterMethodControlV1 `json:"request,omitempty"`
	RequestHash   string                    `json:"requestHash"`
	Revision      int64                     `json:"revision"`
	Control       string                    `json:"control"`
	RunIDs        []string                  `json:"runIds"`
	Code          string                    `json:"code"`
	Message       string                    `json:"message"`
}

func readCharacterControl(row rowScanner) (CharacterMethodControlReceiptV1, error) {
	var out CharacterMethodControlReceiptV1
	var raw []byte
	var canonical, hash, state string
	e := row.Scan(&canonical, &hash, &state, &raw)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.Request == nil || out.RequestHash != hash || imageHash([]byte(canonical)) != hash || out.State != state {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原控制收据无法核对")
	}
	expected, sum := invocationCanonical(Scope{WorkspaceID: out.Scope.WorkspaceID, ProjectID: out.Scope.ProjectID, BranchID: out.Scope.BranchID, ActorID: out.Scope.ActorID}, *out.Request)
	if expected != canonical || sum != hash {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原控制请求与范围无法核对")
	}
	return out, nil
}
func (r *Repository) CharacterMethodControlReceipt(ctx context.Context, scope Scope, id, message string) (CharacterMethodControlReceiptV1, error) {
	out := CharacterMethodControlReceiptV1{SchemaVersion: 1, Kind: "character-method-control-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message, Code: "CHARACTER_METHOD_RECORD_UNAVAILABLE", Message: "原控制记录暂不可读取；请保留原编号核对"}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id, false); e != nil {
		return out, e
	}
	old, e := readCharacterControl(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM character_method_actions WHERE invocation_id=$1 AND message_id=$2 AND kind IN('control.pause','control.resume','control.cancel')`, id, message))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if old.Scope != invocationIdentity(scope) || old.InvocationID != id || old.MessageID != message {
		return out, pgx.ErrNoRows
	}
	return old, nil
}
func (s *Service) ControlCharacterMethod(ctx context.Context, scope Scope, in CharacterMethodControlV1) (CharacterMethodControlReceiptV1, error) {
	var out CharacterMethodControlReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if scope.BranchID != in.Action.BranchID {
		return out, pgx.ErrNoRows
	}
	a := in.Action
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, a.InvocationID)
	if e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	record, e := data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, true)
	if e != nil {
		return out, e
	}
	canonical, hash := invocationCanonical(scope, in)
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM character_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != "control."+in.Kind {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原消息已经属于其他动作")
		}
		old, err := readCharacterControl(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM character_method_actions WHERE message_id=$1`, a.MessageID))
		if err != nil {
			return out, err
		}
		if old.Scope != invocationIdentity(scope) || old.InvocationID != a.InvocationID || old.RequestHash != hash {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "控制重试必须保留原完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out = CharacterMethodControlReceiptV1{SchemaVersion: 1, Kind: "character-method-control-receipt", State: "received", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, RequestHash: hash, RunIDs: []string{}}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt) VALUES($1,$2,$3,$4,$5,$6,'received',$7,$8)`, a.MessageID, a.InvocationID, scope.ActorID, "control."+in.Kind, canonical, hash, domain.CharacterMethodDerivedID(a.MessageID, "operation", "control."+in.Kind), marshal(out)); e != nil {
		return out, e
	}
	nested, e := tx.Begin(ctx)
	if e != nil {
		return out, e
	}
	cause := s.applyCharacterControl(ctx, nested, scope, in, p, &record, &out)
	if cause != nil {
		if e = nested.Rollback(ctx); e != nil {
			return out, e
		}
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !characterMethodDurableCode(re.Code) {
			return out, cause
		}
		out.State, out.Code, out.Message = "rejected", re.Code, re.Message
		out.RunIDs = []string{}
		out.Revision = 0
		out.Control = ""
	} else {
		if e = nested.Commit(ctx); e != nil {
			return out, e
		}
		out.State, out.Code, out.Message = "applied", "CHARACTER_METHOD_CONTROL_APPLIED", "原控制意图已登记；已发出的外部结果仍需按原运行核对"
	}
	if _, e = tx.Exec(ctx, `UPDATE character_method_actions SET state=$2,receipt=$3,applied_at=now() WHERE message_id=$1`, a.MessageID, out.State, marshal(out)); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, nil
}
func (s *Service) applyCharacterControl(ctx context.Context, tx pgx.Tx, scope Scope, in CharacterMethodControlV1, p ProductionPlan, record *data.CharacterMethodRecordV1, out *CharacterMethodControlReceiptV1) error {
	a := in.Action
	if record.Revision != a.ExpectedRevision || record.SourceDigest != a.SourceDigest {
		return invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "原方法版本已变化，请核对后操作")
	}
	if record.Stage == "complete" || p.Control == "cancel" || p.State.Terminal() {
		return invocationError("CHARACTER_METHOD_CLOSED", "原方法已经结束或取消；原产物保持可读")
	}
	control := in.Kind
	if in.Kind == "resume" {
		control = ""
		if p.Control != "pause" {
			return invocationError("CHARACTER_METHOD_CONTROL_INVALID", "只有已暂停的原方法可以继续")
		}
		// Check source/config/deadline with only the current pause intent cleared in
		// this savepoint; any failure rolls back it and the entire control effect.
		if _, e := tx.Exec(ctx, `UPDATE production_plans SET control='' WHERE id=$1`, p.ID); e != nil {
			return e
		}
		if e := characterMethodLiveTx(ctx, tx, scope, p.ID, s.Gateway); e != nil {
			return e
		}
		fresh, e := data.ResolveCharacterMethodSourceTx(s.Repo.characterMethodSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, record.SourceRequest)
		if e != nil {
			return e
		}
		if fresh.SourceDigest != record.SourceDigest {
			return invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "暂停期间原来源发生变化")
		}
	}
	rows, e := tx.Query(ctx, `SELECT g.run_id FROM character_method_generations g JOIN character_method_items i ON i.id=g.item_id WHERE g.invocation_id=$1 AND g.generation=i.generation AND g.state IN('queued','running','unknown') ORDER BY g.run_id`, p.ID)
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
		unresolved, e := invocationUnresolved(ctx, tx, id)
		if e != nil {
			return e
		}
		if in.Kind == "resume" && (unresolved || run.State == WaitingExternal || run.State == Interrupted) {
			return invocationError("CHARACTER_METHOD_RUN_UNKNOWN", "原外部结果尚未确定，只能核对原运行，不能重新派发")
		}
		if run.State.Terminal() {
			continue
		}
		message := domain.CharacterMethodDerivedID(a.MessageID, "runtime-input", id)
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
	if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2,revision=revision+1 WHERE id=$1`, p.ID, control); e != nil {
		return e
	}
	state := string(WaitingInput)
	if control == "pause" {
		state = string(Paused)
	}
	if control == "cancel" {
		state = string(CancelRequested)
	}
	if _, e = tx.Exec(ctx, `UPDATE character_method_invocations SET revision=revision+1,state=$2,reason=$3,updated_at=now() WHERE invocation_id=$1`, p.ID, state, in.Reason); e != nil {
		return e
	}
	out.Revision, out.Control = record.Revision+1, control
	return nil
}
