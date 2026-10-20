package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func invocationUnresolved(ctx context.Context, q branchQuery, runID string) (bool, error) {
	var unresolved bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN ('dispatching','accepted_pending','unknown_outcome'))`, runID).Scan(&unresolved)
	return unresolved, e
}

// Admission and execution are separate durable boundaries. Two inputs can both
// have been received against one task revision; only the first still-current
// input may apply. Ordinary Production plans retain their existing semantics.
func validateInvocationInputAtApply(ctx context.Context, tx pgx.Tx, p ProductionPlan, pi ProductionInput) error {
	bound, e := invocationPlan(ctx, tx, p.ID)
	if e != nil || !bound {
		return e
	}
	var raw []byte
	var canonical, hash, actor string
	if e = tx.QueryRow(ctx, `SELECT request,canonical_request,request_hash,actor_id FROM skill_invocation_inputs WHERE message_id=$1 AND invocation_id=$2`, pi.MessageID, p.ID).Scan(&raw, &canonical, &hash, &actor); e != nil {
		return e
	}
	var in SkillInvocationInputV1
	if e = json.Unmarshal(raw, &in); e != nil {
		return e
	}
	scope := p.Scope
	scope.ActorID = actor
	c, h := invocationCanonical(scope, in)
	if c != canonical || h != hash || actor != pi.ActorID || in.MessageID != pi.MessageID || in.InvocationID != p.ID || len(pi.TaskIDs) != 1 || pi.TaskIDs[0] != in.TaskID || in.ExpectedPlanRevision != pi.ExpectedPlanRevision || in.ExpectedTaskRevision != pi.ExpectedTaskRevisions[in.TaskID] {
		return errors.New("METHOD_INPUT_RECEIPT_CORRUPT")
	}
	if in.Kind != pi.Kind && !(in.Kind == "redo" && pi.Kind == "correct") {
		return errors.New("METHOD_INPUT_RECEIPT_CORRUPT")
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, in.TaskID, p.ID))
	if e != nil {
		return e
	}
	if t.State == "accepted" {
		return invocationError("METHOD_STAGE_ACCEPTED_IMMUTABLE", "已确认的阶段保持不变；后收到的输入未应用")
	}
	if p.Revision != in.ExpectedPlanRevision || t.Revision != in.ExpectedTaskRevision || t.Generation != in.Generation || t.RunID != in.RunID || t.Spec.LocalID != in.StageID {
		return invocationError("METHOD_STAGE_CONFLICT", "收到后阶段已变化，原输入未应用")
	}
	unknown, e := invocationUnresolved(ctx, tx, t.RunID)
	if e != nil {
		return e
	}
	if unknown && (in.Kind == "accept" || in.Kind == "redo" || in.Kind == "takeover" || in.Kind == "return") {
		return invocationError("METHOD_STAGE_UNKNOWN", "外部结果尚未明确，只能核对原任务")
	}
	if in.Kind == "takeover" || in.Kind == "return" {
		if e = validateInvocationManualText(ctx, tx, p, t, in, pi.ActorID); e != nil {
			return e
		}
		if in.Kind == "return" {
			ret, ok := pi.Returns[t.ID]
			if !ok || ret.ExpectedObjectRevision != in.ExpectedObjectRevision || len(ret.ArtifactRefs) != 1 || ret.ArtifactRefs[0] != in.Ref || ret.Note != in.Text {
				return errors.New("METHOD_INPUT_RECEIPT_CORRUPT")
			}
		}
	}
	if in.Kind == "accept" {
		proof, e := selectedInvocationArtifact(ctx, tx, p, t, in.ArtifactID, in.Ref)
		if e != nil {
			return e
		}
		var selected SkillInvocationResultV1
		var saved []byte
		if e = tx.QueryRow(ctx, `SELECT proof FROM skill_invocation_selected WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&saved); e != nil {
			return e
		}
		if json.Unmarshal(saved, &selected) != nil || string(marshal(selected)) != string(marshal(proof)) {
			return invocationError("METHOD_ARTIFACT_CONFLICT", "原确认的候选已无法核验")
		}
	}
	return nil
}
func selectedInvocationArtifact(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask, id, ref string) (SkillInvocationResultV1, error) {
	out := SkillInvocationResultV1{StageID: t.Spec.LocalID, Generation: t.Generation, RunID: t.RunID, ArtifactID: id, Ref: ref}
	var refs []byte
	var runID string
	var generation int
	var passed bool
	var disposition string
	e := tx.QueryRow(ctx, `SELECT refs,run_id,generation,contract_passed,disposition FROM production_artifacts WHERE id=$1 AND task_id=$2 FOR SHARE`, id, t.ID).Scan(&refs, &runID, &generation, &passed, &disposition)
	if e != nil {
		return out, e
	}
	var actual []string
	if e = json.Unmarshal(refs, &actual); e != nil {
		return out, e
	}
	if runID != t.RunID || generation != t.Generation || !passed || disposition != "delivered" || len(actual) != 1 || actual[0] != ref || !strings.HasPrefix(ref, "take:") {
		return out, invocationError("METHOD_ARTIFACT_CONFLICT", "仅可核对这一阶段、这一代次的唯一真实候选")
	}
	if _, e = checkProductionRefs(ctx, tx, p.Scope, t.Spec, actual); e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT a.id,a.sha256,a.mime_type,a.size FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id::text=$5 FOR SHARE OF t,a`, strings.TrimPrefix(ref, "take:"), p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID, t.Spec.TargetObjectID).Scan(&out.AssetID, &out.SHA256, &out.MIME, &out.Size)
	return out, e
}

// Resume advances the same Creative Run. Clearing only its control flag leaves
// a paused workflow asleep; creating a new Run would lose the paid operation.
func (r *Repository) resumeInvocationStage(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask, in ProductionInput) (bool, string, error) {
	bound, e := invocationPlan(ctx, tx, p.ID)
	if e != nil || !bound {
		return bound, "", e
	}
	if t.State != "paused" && t.State != "waiting_input" && t.State != "interrupted" && t.State != "blocked" {
		return true, "", invocationError("METHOD_RESUME_INVALID", "当前阶段不能继续，请核对原任务")
	}
	var runState State
	if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID).Scan(&runState); e != nil {
		return true, "", e
	}
	var unknown bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN ('unknown_outcome','accepted_pending'))`, t.RunID).Scan(&unknown); e != nil {
		return true, "", e
	}
	if unknown || runState == WaitingExternal {
		return true, "", invocationError("METHOD_STAGE_UNKNOWN", "外部结果尚未明确，只能核对原任务")
	}
	fresh, e := r.freezeProduction(ctx, tx, p.Scope, t.Spec)
	if e != nil {
		return true, "", e
	}
	if !sameProductionSource(fresh, t.Frozen) {
		return true, "", invocationError("METHOD_SOURCE_CONFLICT", "原阶段来源已变化，未继续派发")
	}
	a, e := scanInvocationAdmission(tx.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, p.ID))
	if e != nil {
		return true, "", e
	}
	var enabled bool
	if e = tx.QueryRow(ctx, `SELECT status='enabled' FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, a.Request.Request.MethodSelection.InstallID, p.Scope.WorkspaceID, p.Scope.ProjectID).Scan(&enabled); e != nil {
		return true, "", e
	}
	if !enabled {
		return true, "", invocationError("METHOD_NOT_ENABLED", "方法已停用，原任务保持")
	}
	if _, e = methodSkillTx(ctx, tx, p.Scope, a.Request.Request.SkillRef, true); e != nil {
		return true, "", e
	}
	var passed bool
	e = tx.QueryRow(ctx, `SELECT contract_passed FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&passed)
	if e == nil {
		if !passed {
			return true, "", invocationError("METHOD_ARTIFACT_CONFLICT", "原候选未通过检查，需要明确修订")
		}
		if _, e = tx.Exec(ctx, `UPDATE production_artifacts SET disposition='delivered' WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation); e != nil {
			return true, "", e
		}
		if e = signalProductionRun(ctx, tx, t.RunID, "", in.MessageID); e != nil {
			return true, "", e
		}
		return true, "delivered", nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return true, "", e
	}
	if runState.Terminal() {
		return true, "", invocationError("METHOD_RESUME_INVALID", "原任务已结束，需要核对其候选或明确修订")
	}
	if runState != Paused && runState != WaitingInput && runState != Interrupted && runState != Queued && runState != Running && runState != Pausing {
		return true, "", invocationError("METHOD_RESUME_INVALID", "原任务状态尚不能继续")
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET control='',state='queued',reason='',revision=revision+1,updated_at=now() WHERE id=$1`, t.RunID); e != nil {
		return true, "", e
	}
	if e = appendEvent(ctx, tx, t.RunID, "invocation.stage_resumed", map[string]any{"messageId": in.MessageID, "generation": t.Generation, "operationIdentity": "unchanged"}); e != nil {
		return true, "", e
	}
	if e = signalProductionRun(ctx, tx, t.RunID, "", in.MessageID); e != nil {
		return true, "", e
	}
	return true, "running", nil
}
func (r *Repository) AcceptSkillInvocationInput(ctx context.Context, scope Scope, in SkillInvocationInputV1) (SkillInvocationInputReceiptV1, error) {
	empty := SkillInvocationInputReceiptV1{}
	for _, id := range []string{in.MessageID, in.InvocationID, in.TaskID, in.RunID} {
		if _, e := uuid.Parse(id); e != nil {
			return empty, e
		}
	}
	if in.SchemaVersion != 1 || in.Generation < 1 || in.ExpectedPlanRevision < 1 || in.ExpectedTaskRevision < 1 || len(in.Text) > 8000 {
		return empty, invocationError("METHOD_INPUT_INVALID", "阶段输入不完整")
	}
	switch in.Kind {
	case "accept":
		if in.ArtifactID == "" || in.Ref == "" || in.Text != "" || in.ExpectedObjectRevision != 0 {
			return empty, invocationError("METHOD_INPUT_INVALID", "确认需要固定的唯一候选")
		}
	case "redo":
		if strings.TrimSpace(in.Text) == "" || in.ExpectedObjectRevision < 1 || in.ArtifactID != "" || in.Ref != "" {
			return empty, invocationError("METHOD_INPUT_INVALID", "重做需要明确阶段说明及当前目标版本")
		}
	case "return":
		if in.ArtifactID != "" || !strings.HasPrefix(in.Ref, "take:") || in.ExpectedObjectRevision < 1 {
			return empty, invocationError("METHOD_INPUT_INVALID", "人工交回需要同对象的唯一文稿候选和当前版本")
		}
		if _, e := uuid.Parse(strings.TrimPrefix(in.Ref, "take:")); e != nil {
			return empty, e
		}
	case "pause", "resume", "cancel", "takeover":
		if in.ArtifactID != "" || in.Ref != "" || in.ExpectedObjectRevision != 0 {
			return empty, invocationError("METHOD_INPUT_INVALID", "控制请求不能替换候选或来源")
		}
	default:
		return empty, invocationError("METHOD_INPUT_INVALID", "不支持这个阶段操作")
	}
	canonical, hash := invocationCanonical(scope, in)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, in.InvocationID)
	if e != nil {
		return empty, e
	}
	if e = productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return empty, e
	}
	a, e := scanInvocationAdmission(tx.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, in.InvocationID))
	if e != nil {
		return empty, e
	}
	if a.State != "accepted" || a.Scope != invocationIdentity(scope) {
		return empty, pgx.ErrNoRows
	}
	var oldCanonical, oldHash string
	e = tx.QueryRow(ctx, `SELECT canonical_request,request_hash FROM skill_invocation_inputs WHERE message_id=$1`, in.MessageID).Scan(&oldCanonical, &oldHash)
	if e == nil {
		if oldCanonical != canonical || oldHash != hash {
			return empty, invocationError("METHOD_INPUT_IDEMPOTENCY_CONFLICT", "原阶段输入身份已绑定其他内容")
		}
		_ = tx.Rollback(ctx)
		return r.SkillInvocationInput(ctx, scope, in.InvocationID, in.MessageID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, in.TaskID, p.ID))
	if e != nil {
		return empty, e
	}
	if t.Spec.LocalID != in.StageID || t.Generation != in.Generation || t.RunID != in.RunID {
		return empty, invocationError("METHOD_STAGE_CONFLICT", "阶段已变化，不能替换原代次")
	}
	if t.State == "accepted" {
		return empty, invocationError("METHOD_STAGE_ACCEPTED_IMMUTABLE", "已确认的上游结果保持；新的方向需要另一份方法制作")
	}
	unresolved, e := invocationUnresolved(ctx, tx, t.RunID)
	if e != nil {
		return empty, e
	}
	if (in.Kind == "redo" || in.Kind == "accept" || in.Kind == "takeover" || in.Kind == "return") && unresolved {
		return empty, invocationError("METHOD_STAGE_UNKNOWN", "外部结果尚未明确，只能核对原任务")
	}
	if in.Kind == "takeover" || in.Kind == "return" {
		if e = validateInvocationManualText(ctx, tx, p, t, in, scope.ActorID); e != nil {
			return empty, e
		}
	}
	if in.Kind == "redo" {
		if t.State != "failed" && t.State != "delivered" && t.State != "interrupted" && t.State != "blocked" {
			return empty, invocationError("METHOD_STAGE_NOT_SETTLED", "先等待或核对原阶段")
		}
		var state State
		if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID).Scan(&state); e != nil {
			return empty, e
		}
		if !state.Terminal() && state != Interrupted {
			return empty, invocationError("METHOD_STAGE_NOT_SETTLED", "原任务尚未明确结束")
		}
	}
	pi := ProductionInput{MessageID: in.MessageID, PlanID: p.ID, ActorID: scope.ActorID, Kind: in.Kind, TaskIDs: []string{t.ID}, ExpectedPlanRevision: in.ExpectedPlanRevision, ExpectedTaskRevisions: map[string]int64{t.ID: in.ExpectedTaskRevision}, Text: in.Text}
	if in.Kind == "return" {
		pi.Returns = map[string]ProductionReturn{t.ID: {ExpectedObjectRevision: in.ExpectedObjectRevision, ArtifactRefs: []string{in.Ref}, Note: in.Text}}
	}
	if in.Kind == "redo" {
		pi.Kind = "correct"
		baseGoal := ""
		for _, original := range a.Preview.Compilation.Spec.Tasks {
			if original.LocalID == t.Spec.LocalID {
				baseGoal = original.Goal
			}
		}
		if baseGoal == "" || len(baseGoal)+len(in.Text)+40 > 8000 {
			return empty, invocationError("METHOD_STAGE_CONTEXT_TOO_LARGE", "阶段原输入和修订说明过长，未截断原资料")
		}
		pi.Changes = map[string]ProductionTaskChange{t.ID: {Goal: baseGoal + "\n\n本阶段明确修订说明：\n" + in.Text, ExpectedObjectRevision: in.ExpectedObjectRevision}}
	}
	if in.Kind == "accept" {
		if t.State != "delivered" {
			return empty, invocationError("METHOD_ARTIFACT_NOT_DELIVERED", "当前阶段没有待确认的合格候选")
		}
		proof, e := selectedInvocationArtifact(ctx, tx, p, t, in.ArtifactID, in.Ref)
		if e != nil {
			return empty, e
		}
		var original []byte
		e = tx.QueryRow(ctx, `SELECT proof FROM skill_invocation_selected WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&original)
		if e == nil && string(marshal(proof)) != string(original) {
			var decoded SkillInvocationResultV1
			if json.Unmarshal(original, &decoded) != nil || string(marshal(decoded)) != string(marshal(proof)) {
				return empty, invocationError("METHOD_ARTIFACT_CONFLICT", "该代次已经核对另一份产物")
			}
		}
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return empty, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO skill_invocation_selected(task_id,generation,invocation_id,artifact_id,proof) VALUES($1,$2,$3,$4,$5) ON CONFLICT(task_id,generation) DO NOTHING`, t.ID, t.Generation, p.ID, in.ArtifactID, marshal(proof)); e != nil {
			return empty, e
		}
	}
	if _, e = r.acceptProductionInputTx(ctx, tx, pi, true); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO skill_invocation_inputs(message_id,invocation_id,actor_id,request,canonical_request,request_hash) VALUES($1,$2,$3,$4,$5,$6)`, in.MessageID, p.ID, scope.ActorID, marshal(in), canonical, hash); e != nil {
		return empty, e
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return r.SkillInvocationInput(ctx, scope, p.ID, in.MessageID)
}
func (r *Repository) SkillInvocationInput(ctx context.Context, scope Scope, id, message string) (SkillInvocationInputReceiptV1, error) {
	out := SkillInvocationInputReceiptV1{SchemaVersion: 1, Kind: "skill-invocation-input", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message}
	a, e := r.SkillInvocationAdmission(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if a.State != "accepted" {
		return out, pgx.ErrNoRows
	}
	var request, result []byte
	var actor string
	e = r.Pool.QueryRow(ctx, `SELECT i.actor_id,i.request,i.canonical_request,i.request_hash,i.received_at,p.receipt,p.result FROM skill_invocation_inputs i JOIN production_inputs p ON p.message_id=i.message_id WHERE i.message_id=$1 AND i.invocation_id=$2`, message, id).Scan(&actor, &request, &out.CanonicalRequest, &out.RequestHash, &out.RecordedAt, &out.State, &result)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	if e = json.Unmarshal(request, &out.Request); e != nil {
		return out, e
	}
	if e = json.Unmarshal(result, &out.Result); e != nil {
		return out, e
	}
	canonical, hash := invocationCanonical(scope, out.Request)
	if out.Request == nil || out.Request.MessageID != message || out.Request.InvocationID != id || canonical != out.CanonicalRequest || hash != out.RequestHash {
		return out, errors.New("METHOD_INPUT_RECEIPT_CORRUPT")
	}
	return out, nil
}
