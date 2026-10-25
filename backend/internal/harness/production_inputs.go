package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

func lockProduction(ctx context.Context, tx pgx.Tx, id string) (ProductionPlan, error) {
	if e := lockDramaKnowledgePlanTx(ctx, tx, id); e != nil {
		return ProductionPlan{}, e
	}
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id); e != nil {
		return ProductionPlan{}, e
	}
	return scanProductionPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, id))
}
func productionRunState(ctx context.Context, tx pgx.Tx, id string, state State, reason string) error {
	var old State
	if e := tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, id).Scan(&old); e != nil {
		return e
	}
	if old.Terminal() || old == state {
		return nil
	}
	// Coordinator states describe children and may move directly between waiting
	// and running; they do not assert that an external request was cancelled.
	_, e := tx.Exec(ctx, `UPDATE runtime_runs SET state=$2,reason=$3,revision=revision+1,updated_at=now() WHERE id=$1`, id, state, reason)
	if e != nil {
		return e
	}
	return appendEvent(ctx, tx, id, "run.state", map[string]any{"state": state, "reason": reason})
}
func signalProductionRun(ctx context.Context, tx pgx.Tx, runID, control, message string) error {
	_, e := tx.Exec(ctx, `UPDATE runtime_runs SET control=$2 WHERE id=$1 AND state NOT IN ('succeeded','failed','cancelled')`, runID, control)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) SELECT $1,'signal',$2 WHERE EXISTS(SELECT 1 FROM production_task_runs WHERE run_id=$1 AND spec->>'recipe' LIKE 'provider.%') ON CONFLICT DO NOTHING`, runID, message)
	return e
}
func (r *Repository) AcceptProductionInput(ctx context.Context, in ProductionInput) (ProductionPlan, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ProductionPlan{}, e
	}
	defer tx.Rollback(ctx)
	p, e := r.acceptProductionInputTx(ctx, tx, in, false)
	if e != nil {
		return p, e
	}
	if e = tx.Commit(ctx); e != nil {
		return p, e
	}
	return r.Production(ctx, p.ID)
}
func (r *Repository) acceptProductionInputTx(ctx context.Context, tx pgx.Tx, in ProductionInput, invocation bool) (ProductionPlan, error) {
	if _, e := uuid.Parse(in.MessageID); e != nil {
		return ProductionPlan{}, &RuntimeError{"INPUT_ID_INVALID", "需要稳定的消息 UUID"}
	}
	switch in.Kind {
	case "pause", "resume", "cancel", "takeover", "return", "correct", "accept":
	default:
		return ProductionPlan{}, &RuntimeError{"INPUT_KIND_INVALID", "不支持的制作输入"}
	}
	if len(in.TaskIDs) < 1 || len(in.TaskIDs) > 16 || len(in.Text) > 8000 {
		return ProductionPlan{}, errors.New("TASK_TARGETS_REQUIRED")
	}
	in.Receipt = ""
	in.Result = nil
	in.ReceivedAt = time.Time{}
	in.AppliedAt = nil
	digest := sha256.Sum256(marshal(in))
	hash := hex.EncodeToString(digest[:])
	p, e := lockProduction(ctx, tx, in.PlanID)
	if e != nil {
		return p, e
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == CollaborationProfile {
		return p, collaborationError("COLLABORATION_INPUT_REQUIRED", "请从原协作入口提交固定控制，不开放通用采用或改稿")
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" && !invocation {
		return p, invocationError("DRAMA_INPUT_REQUIRED", "请从原专业制作入口提交固定输入")
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "interview-program-v1" {
		return p, invocationError("INTERVIEW_METHOD_INPUT_REQUIRED", "请使用原访谈作者操作入口")
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "long-video-recut-v1" {
		return p, invocationError("LONG_VIDEO_METHOD_INPUT_REQUIRED", "请使用原长片作者操作入口")
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "comic-structure-v1" {
		return p, invocationError("COMIC_METHOD_INPUT_REQUIRED", "请使用原漫画作者操作入口")
	}
	if bound, err := storyMethodPlanTx(ctx, tx, p.ID); err != nil {
		return p, err
	} else if bound {
		return p, invocationError("STORY_METHOD_INPUT_REQUIRED", "请使用原故事方法的阶段操作入口")
	}
	if e = productionAuthority(ctx, tx, p.Scope, in.ActorID, true); e != nil {
		return p, e
	}
	bound, e := invocationPlan(ctx, tx, p.ID)
	if e != nil {
		return p, e
	}
	if bound && !invocation {
		return p, invocationError("METHOD_INVOCATION_INPUT_REQUIRED", "请使用固定方法的阶段输入入口")
	}
	var oldHash string
	e = tx.QueryRow(ctx, `SELECT request_hash FROM production_inputs WHERE message_id=$1`, in.MessageID).Scan(&oldHash)
	if e == nil {
		if oldHash != hash {
			return p, &RuntimeError{"INPUT_IDEMPOTENCY_CONFLICT", "同一消息不能提交不同内容"}
		}
		return p, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return p, e
	}
	if e := guardProductVisualInput(ctx, p, in); e != nil {
		return p, e
	}
	if e := guardReferenceVideoInput(p, in); e != nil {
		return p, e
	}
	if p.State.Terminal() {
		return p, &RuntimeError{"PLAN_CLOSED", "计划已经结束；请另建计划，已有产物继续保留"}
	}
	if in.ExpectedPlanRevision != p.Revision {
		return p, &RuntimeError{"PLAN_REVISION_CONFLICT", "计划版本已变化，请重新核对后提交"}
	}
	seen := map[string]bool{}
	inflight := []string{}
	unchanged := []string{}
	for _, id := range in.TaskIDs {
		if seen[id] {
			return p, errors.New("TASK_TARGET_DUPLICATE")
		}
		seen[id] = true
		t, err := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, id, p.ID))
		if err != nil {
			return p, err
		}
		if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" && (in.Kind == "accept" || in.Kind == "resume") {
			if e = r.checkDramaInputSourceTx(ctx, tx, t); e != nil {
				return p, e
			}
		}
		if t.Revision != in.ExpectedTaskRevisions[id] {
			return p, &RuntimeError{"TASK_REVISION_CONFLICT", "子任务已有新状态，请重新核对"}
		}
		if t.Control != "" && in.Kind != "resume" && in.Kind != "return" && in.Kind != "correct" && in.Kind != "cancel" {
			return p, &RuntimeError{"TASK_CONTROL_CONFLICT", "该任务已有待处理的控制输入"}
		}
		if t.State == "accepted" || t.State == "cancelled" {
			return p, &RuntimeError{"TASK_CLOSED", "已验收或取消的子任务不能覆盖，请另建制作任务"}
		}
		if t.State == "running" {
			inflight = append(inflight, id)
		}
		if in.Kind == "takeover" && t.AssigneeID != "" && t.AssigneeID != in.ActorID {
			return p, &RuntimeError{"HANDOFF_OWNED", "该任务由另一位创作者接管"}
		}
		if in.Kind == "return" && (t.AssigneeID != in.ActorID || t.State != "human_owned") {
			return p, &RuntimeError{"HANDOFF_REQUIRED", "只能交回本人已接管的任务"}
		}
		if in.Kind == "correct" {
			change, ok := in.Changes[id]
			if !ok || change.ExpectedObjectRevision < 1 {
				return p, errors.New("CORRECTION_BASE_REQUIRED")
			}
		}
		if in.Kind == "pause" || in.Kind == "cancel" || in.Kind == "takeover" || in.Kind == "correct" {
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET control=$2,updated_at=now() WHERE id=$1`, id, in.Kind); e != nil {
				return p, e
			}
			// Existing paid work is retained. Cancellation means no more local steps;
			// it is not a claim about provider billing or remote cancellation.
			control := "pause"
			if in.Kind == "cancel" || in.Kind == "correct" || in.Kind == "takeover" {
				control = "cancel"
			}
			if e = signalProductionRun(ctx, tx, t.RunID, control, in.MessageID); e != nil {
				return p, e
			}
		}
	}
	rows, e := tx.Query(ctx, `SELECT id FROM production_tasks WHERE plan_id=$1 ORDER BY id`, p.ID)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		var id string
		rows.Scan(&id)
		if !seen[id] {
			unchanged = append(unchanged, id)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return p, e
	}
	result := map[string]any{"affectedTaskIds": in.TaskIDs, "inFlightTaskIds": inflight, "unchangedTaskIds": unchanged, "effectiveBoundary": "next_safe_step", "externalRequests": "existing requests and costs unchanged"}
	_, e = tx.Exec(ctx, `INSERT INTO production_inputs(message_id,plan_id,actor_id,request_hash,kind,targets,expected_plan_revision,payload,result) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.MessageID, p.ID, in.ActorID, hash, in.Kind, marshal(in.TaskIDs), in.ExpectedPlanRevision, marshal(in), marshal(result))
	if e != nil {
		return p, e
	}
	return p, nil
}

func (r *Repository) applyProductionInputs(ctx context.Context, tx pgx.Tx, p *ProductionPlan, loaders ...AssetLoader) error {
	rows, e := tx.Query(ctx, `SELECT payload FROM production_inputs WHERE plan_id=$1 AND receipt='received' ORDER BY received_at,message_id`, p.ID)
	if e != nil {
		return e
	}
	inputs := []ProductionInput{}
	for rows.Next() {
		var raw []byte
		var in ProductionInput
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return e
		}
		if e = json.Unmarshal(raw, &in); e != nil {
			rows.Close()
			return e
		}
		inputs = append(inputs, in)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, in := range inputs {
		// A savepoint makes a multi-target input atomic, including rejection.
		if _, e = tx.Exec(ctx, `SAVEPOINT production_input`); e != nil {
			return e
		}
		err := productionAuthority(ctx, tx, p.Scope, in.ActorID, true)
		if err == nil {
			err = validateInvocationInputAtApply(ctx, tx, *p, in)
		}
		oldRevision := p.Revision
		var oldSpec ProductionSpec
		_ = json.Unmarshal(marshal(p.Spec), &oldSpec)
		if err == nil {
			err = r.applyProductionInput(ctx, tx, p, in, loaders...)
		}
		receipt := "applied"
		detail := map[string]any{"planRevision": p.Revision, "effectiveBoundary": "safe_boundary", "externalRequests": "existing requests and costs unchanged"}
		if err != nil {
			if _, e = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT production_input`); e != nil {
				return e
			}
			p.Revision = oldRevision
			p.Spec = oldSpec
			detail["planRevision"] = oldRevision
			receipt = "rejected"
			detail["reason"] = err.Error()
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET control='',state='blocked',reason=$3,revision=revision+1 WHERE id=ANY($1) AND plan_id=$2 AND control=$4 AND (state <> 'accepted' OR NOT EXISTS(SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$2))`, in.TaskIDs, p.ID, "INPUT_REJECTED: "+err.Error(), in.Kind); e != nil {
				return e
			}
		}
		var taskResults []byte
		if e = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object('taskId',id,'state',state,'reason',reason,'generation',generation,'runId',run_id,'revision',revision) ORDER BY id),'[]') FROM production_tasks WHERE id=ANY($1) AND plan_id=$2`, in.TaskIDs, p.ID).Scan(&taskResults); e != nil {
			return e
		}
		var taskSummary any
		_ = json.Unmarshal(taskResults, &taskSummary)
		detail["taskResults"] = taskSummary
		_, e = tx.Exec(ctx, `UPDATE production_inputs SET receipt=$2,result=result||$3::jsonb,applied_at=now() WHERE message_id=$1`, in.MessageID, receipt, marshal(detail))
		if e != nil {
			return e
		}
	}
	return nil
}
func (r *Repository) applyProductionInput(ctx context.Context, tx pgx.Tx, p *ProductionPlan, in ProductionInput, loaders ...AssetLoader) error {
	if in.ExpectedPlanRevision != p.Revision {
		return &RuntimeError{"PLAN_REVISION_CONFLICT", "收到后计划再次变化，输入未应用；请重新核对"}
	}
	if in.Kind == "correct" {
		p.Revision++
	}
	for _, id := range in.TaskIDs {
		t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, id, p.ID))
		if e != nil {
			return e
		}
		if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" && (in.Kind == "accept" || in.Kind == "resume") {
			if e = r.checkDramaInputSourceTx(ctx, tx, t); e != nil {
				return e
			}
		}
		state, reason, control := t.State, "", ""
		switch in.Kind {
		case "pause":
			state = "paused"
			control = "pause"
		case "cancel":
			state = "cancelled"
			control = "cancel"
		case "takeover":
			current, e := r.freezeProduction(ctx, tx, p.Scope, t.Spec)
			if e != nil {
				return e
			}
			var candidates []byte
			if e = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(a) ORDER BY created_at),'[]') FROM production_artifacts a WHERE task_id=$1`, t.ID).Scan(&candidates); e != nil {
				return e
			}
			var actual any
			json.Unmarshal(candidates, &actual)
			pkg := map[string]any{"taskId": t.ID, "generation": t.Generation, "goal": t.Spec.Goal, "roleId": t.Spec.RoleID, "base": t.Frozen, "current": current, "candidates": actual, "checksRequired": roleContract(t.Spec.RoleID), "allocatedBudget": t.Spec.Budget, "missing": []string{"请交回同对象、同方案的真实候选或检查报告"}, "nextStep": "交回产物后重新核对当前作品版本；不会自动采纳"}
			_, e = tx.Exec(ctx, `INSERT INTO production_handoffs(id,task_id,generation,actor_id,package) VALUES($1,$2,$3,$4,$5)`, uuid.NewString(), t.ID, t.Generation, in.ActorID, marshal(pkg))
			if e != nil {
				return e
			}
			t.AssigneeID = in.ActorID
			state = "human_owned"
			control = "takeover"
		case "resume":
			if handled, resumed, err := r.resumeInvocationStage(ctx, tx, *p, t, in); handled {
				if err != nil {
					return err
				}
				state = resumed
				break
			}
			if t.State != "paused" {
				return errors.New("TASK_NOT_PAUSED")
			}
			state = "queued"
			var passed bool
			err := tx.QueryRow(ctx, `SELECT contract_passed FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&passed)
			if err == nil {
				if !passed {
					return errors.New("TASK_CORRECTION_REQUIRED: previous output failed contract")
				}
				fresh, e := r.freezeProfessionalControlTx(ctx, tx, *p, t)
				if e != nil {
					return e
				}
				if !sameProductionSource(fresh, t.Frozen) {
					return &RuntimeError{"SOURCE_REVISION_CONFLICT", "暂停期间来源已变化，请修订任务"}
				}
				state = "delivered"
				if _, e = tx.Exec(ctx, `UPDATE production_artifacts SET disposition='delivered' WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation); e != nil {
					return e
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if e = signalProductionRun(ctx, tx, t.RunID, "", in.MessageID); e != nil {
				return e
			}
		case "correct":
			change := in.Changes[id]
			spec := t.Spec
			if strings.TrimSpace(change.Goal) != "" {
				spec.Goal = change.Goal
			}
			if len(spec.Goal) > 8000 {
				return errors.New("TASK_GOAL_TOO_LONG")
			}
			if change.SourceAssetID != "" {
				spec.SourceAssetID = change.SourceAssetID
			}
			fresh, e := r.freezeProduction(ctx, tx, p.Scope, spec)
			if e != nil {
				return e
			}
			if fresh.ObjectRevision != change.ExpectedObjectRevision {
				return &RuntimeError{"SOURCE_REVISION_CONFLICT", "作品再次变化，未应用新方向"}
			}
			var steps, images, tokens int
			if e = tx.QueryRow(ctx, `SELECT COALESCE(sum((x.spec->'budget'->>'maxSteps')::int),0),COALESCE(sum((x.spec->'budget'->>'maxImages')::int),0),COALESCE(sum((x.spec->'budget'->>'maxOutputTokens')::int),0) FROM production_task_runs x JOIN production_tasks t ON t.id=x.task_id WHERE t.plan_id=$1 AND NOT (EXISTS(SELECT 1 FROM skill_invocation_admissions i WHERE i.invocation_id=t.plan_id) AND EXISTS(SELECT 1 FROM production_artifacts a WHERE a.task_id=x.task_id AND a.generation=x.generation AND a.run_id=x.run_id AND a.kind='human_return' AND a.contract_passed))`, p.ID).Scan(&steps, &images, &tokens); e != nil {
				return e
			}
			if steps+spec.Budget.MaxSteps > p.Spec.Budget.MaxSteps || images+spec.Budget.MaxImages > p.Spec.Budget.MaxImages || tokens+spec.Budget.MaxOutputTokens > p.Spec.Budget.MaxOutputTokens {
				return errors.New("PLAN_BUDGET_EXHAUSTED: existing generations remain charged against allocation")
			}
			t.Generation++
			t.RunID = uuid.NewString()
			t.Spec = spec
			t.Frozen = fresh
			t.AssigneeID = ""
			state = "queued"
			child, err := productionProviderChildRun(ctx, tx, *p, t)
			if err != nil {
				return err
			}
			if e = insertProductionRun(ctx, tx, child); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, t.ID, t.Generation, t.RunID, p.Revision, marshal(spec), marshal(fresh)); e != nil {
				return e
			}
			for i := range p.Spec.Tasks {
				if p.Spec.Tasks[i].LocalID == spec.LocalID {
					p.Spec.Tasks[i] = spec
				}
			}
		case "accept":
			if t.State != "delivered" {
				return errors.New("TASK_ARTIFACT_NOT_DELIVERED")
			}
			fresh, e := r.freezeProfessionalControlTx(ctx, tx, *p, t)
			if e != nil {
				return e
			}
			if !sameProductionSource(fresh, t.Frozen) {
				return &RuntimeError{"SOURCE_REVISION_CONFLICT", "作品版本变化，请接管核对或修订任务，旧产物仍保留"}
			}
			var passed bool
			if e = tx.QueryRow(ctx, `SELECT contract_passed FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&passed); e != nil {
				return e
			}
			if !passed {
				return errors.New("ARTIFACT_CONTRACT_FAILED")
			}
			state = "accepted"
			_, e = tx.Exec(ctx, `UPDATE production_artifacts SET disposition='accepted' WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation)
			if e != nil {
				return e
			}
		case "return":
			ret := in.Returns[id]
			if t.AssigneeID != in.ActorID || t.State != "human_owned" {
				return errors.New("HANDOFF_OWNER_REQUIRED")
			}
			fresh, e := r.freezeProduction(ctx, tx, p.Scope, t.Spec)
			if e != nil {
				return e
			}
			if fresh.ObjectRevision != ret.ExpectedObjectRevision {
				return &RuntimeError{"SOURCE_REVISION_CONFLICT", "交回所核对的作品版本已变化"}
			}
			if fresh.Brief != nil && !fresh.Brief.Ready {
				return &RuntimeError{"BRIEF_INPUT_REQUIRED", "交回仍缺少已确认需求或必需来源，请补齐后再核对"}
			}
			if len(ret.ArtifactRefs) == 0 {
				state = "human_owned"
				control = "takeover"
				reason = "RETURN_ARTIFACT_REQUIRED: 已收到说明，仍缺少输出合同要求的真实产物"
				break
			}
			if t.Spec.Recipe == "asset.inspect" {
				return errors.New("RETURN_REPORT_REQUIRED: technical reports must be rerun from actual bytes")
			}
			checks, e := checkProductionRefs(ctx, tx, p.Scope, t.Spec, ret.ArtifactRefs)
			if e != nil {
				return e
			}
			bound, e := invocationPlan(ctx, tx, p.ID)
			if e != nil {
				return e
			}
			if bound {
				var load AssetLoader
				if len(loaders) > 0 {
					load = loaders[0]
				}
				more, err := checkInvocationAssetBytes(ctx, tx, load, p.Scope, t, ret.ArtifactRefs)
				if err != nil {
					return err
				}
				checks = append(checks, more...)
			}
			// Preserve every prior output. A human return is a new generation with its
			// own Run and artifact, not an overwrite of a late provider result.
			t.Generation++
			t.RunID = uuid.NewString()
			t.Frozen = fresh
			if e = insertProductionRun(ctx, tx, productionChildRun(*p, t)); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, t.ID, t.Generation, t.RunID, p.Revision, marshal(t.Spec), marshal(fresh)); e != nil {
				return e
			}
			if e = insertProductionArtifact(ctx, tx, t, ProductionArtifact{ID: uuid.NewString(), Kind: "human_return", Refs: ret.ArtifactRefs, Checks: checks, ContractPassed: true, Report: map[string]any{"actorId": in.ActorID, "note": ret.Note}, SourceRevision: fresh.ObjectRevision, Disposition: "delivered"}); e != nil {
				return e
			}
			if e = productionRunState(ctx, tx, t.RunID, Succeeded, "人工交回的实际候选通过技术合同，待制作验收"); e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `UPDATE production_handoffs SET status='returned',return_message_id=$2,returned_at=now() WHERE task_id=$1 AND status='open'`, t.ID, in.MessageID)
			if e != nil {
				return e
			}
			state = "delivered"
			t.AssigneeID = ""
		}
		_, e = tx.Exec(ctx, `UPDATE production_tasks SET revision=revision+1,generation=$2,run_id=$3,state=$4,control=$5,reason=$6,spec=$7,frozen=$8,assignee_id=$9,updated_at=now() WHERE id=$1`, t.ID, t.Generation, t.RunID, state, control, reason, marshal(t.Spec), marshal(t.Frozen), t.AssigneeID)
		if e != nil {
			return e
		}
	}
	if in.Kind == "correct" {
		if _, e := tx.Exec(ctx, `UPDATE production_plans SET revision=$2,spec=$3,updated_at=now() WHERE id=$1`, p.ID, p.Revision, marshal(p.Spec)); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,$2,$3,$4,$5)`, p.ID, p.Revision, marshal(p.Spec), in.ActorID, in.Text)
		return e
	}
	return nil
}
func roleContract(id string) string {
	for _, r := range ProductionRoles() {
		if r.ID == id {
			return r.OutputContract
		}
	}
	return "unknown role"
}
func checkProductionRefs(ctx context.Context, q branchQuery, scope Scope, spec ProductionTaskSpec, refs []string) ([]string, error) {
	if len(refs) < 1 || len(refs) > 8 {
		return nil, errors.New("ARTIFACT_REFS_REQUIRED")
	}
	for _, ref := range refs {
		if !strings.HasPrefix(ref, "take:") {
			return nil, errors.New("CANDIDATE_REF_REQUIRED")
		}
		var mime string
		var size int64
		e := q.QueryRow(ctx, `SELECT a.mime_type,a.size FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.entity_id::text=$2 AND t.branch_id::text=$3 AND t.project_id::text=$4 AND t.workspace_id::text=$5`, strings.TrimPrefix(ref, "take:"), spec.TargetObjectID, scope.BranchID, scope.ProjectID, scope.WorkspaceID).Scan(&mime, &size)
		if e != nil {
			return nil, &RuntimeError{"ARTIFACT_SCOPE_MISMATCH", "产物必须是同一对象、同一方案内可访问的真实候选"}
		}
		expected := "text/"
		if spec.Recipe == "provider.image" || spec.Recipe == productVisualRenderRecipe {
			expected = "image/"
		}
		if size < 1 || !strings.HasPrefix(mime, expected) {
			return nil, fmt.Errorf("ARTIFACT_CONTRACT_FAILED: expected nonempty %s candidate", expected)
		}
	}
	return []string{"same_project_branch_object", "registered_nonempty_asset", "expected_media_type", "candidate_only_no_adoption"}, nil
}
