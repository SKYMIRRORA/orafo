package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type CollaborationDetail struct {
	Plan         ProductionPlan           `json:"plan"`
	Prepared     CollaborationPrepared    `json:"prepared"`
	Contexts     []CollaborationContext   `json:"contexts"`
	ToolReceipts []CollaborationReceipt   `json:"toolReceipts"`
	ModelCalls   []CollaborationModelCall `json:"modelCalls"`
	Budget       map[string]any           `json:"budget"`
}

func (r *Repository) CollaborationDetail(ctx context.Context, id string, scope Scope) (CollaborationDetail, error) {
	var out CollaborationDetail
	p, e := r.Production(ctx, id)
	if e != nil {
		return out, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != CollaborationProfile || !collaborationSameScope(p.Scope, scope) {
		return out, pgx.ErrNoRows
	}
	if e = productionAuthority(ctx, r.Pool, p.Scope, scope.ActorID, false); e != nil {
		return out, e
	}
	out.Plan = p
	var prep string
	var calls int
	var tokens, credits int64
	e = r.Pool.QueryRow(ctx, `SELECT prepare_id,used_calls,reserved_tokens,reserved_credits FROM collaboration_plans WHERE plan_id=$1`, id).Scan(&prep, &calls, &tokens, &credits)
	if e != nil {
		return out, e
	}
	out.Prepared, e = collaborationPreparedTx(ctx, r.Pool, prep)
	if e != nil {
		return out, e
	}
	out.Budget = map[string]any{"usedCalls": calls, "reservedTokens": tokens, "reservedCredits": credits, "maxModelCalls": out.Prepared.Request.Limits.MaxModelCalls, "maxTotalTokens": out.Prepared.Request.Limits.MaxTotalTokens, "maxCredits": out.Prepared.Quote.MaxCredits, "monetaryApproval": "exact catalog ceiling; ordinary provider meter still applies"}
	out.Contexts = []CollaborationContext{}
	out.ToolReceipts = []CollaborationReceipt{}
	rows, e := r.Pool.Query(ctx, `SELECT context FROM collaboration_contexts WHERE plan_id=$1 ORDER BY task_id,generation`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var raw []byte
		var c CollaborationContext
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return out, e
		}
		if e = json.Unmarshal(raw, &c); e != nil {
			rows.Close()
			return out, e
		}
		out.Contexts = append(out.Contexts, c)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, c := range out.Contexts {
		receipts, err := collaborationReceiptsTx(ctx, r.Pool, c.RunID)
		if err != nil {
			return out, err
		}
		out.ToolReceipts = append(out.ToolReceipts, receipts...)
	}
	out.ModelCalls, e = collaborationModelCalls(ctx, r.Pool, id, "")
	if e != nil {
		return out, e
	}
	return out, nil
}

// RegisterCollaborationRoutes is mounted beneath the existing authenticated
// Runtime router. There is no alternate worker or second job state machine.
func RegisterCollaborationRoutes(router chi.Router, s *Service) {
	scopeFor := func(r *http.Request, project, branch string) (Scope, error) {
		ws, actor, e := s.access(r, project)
		if e != nil {
			return Scope{}, e
		}
		resolved, e := s.Repo.ResolveBranch(r.Context(), ws, project, branch)
		return Scope{WorkspaceID: ws, ProjectID: project, BranchID: resolved, ActorID: actor}, e
	}
	currentConfiguration := func() (string, string, error) {
		if s.Gateway == nil {
			return "", "", collaborationError("COLLABORATION_CONFIGURATION_UNAVAILABLE", "文字服务未配置")
		}
		_, config, e := s.Gateway.MethodConfiguration("text.generate")
		return s.Gateway.Text.Model, config, e
	}
	router.Get("/collaborations/preparations/{prepareID}", func(w http.ResponseWriter, r *http.Request) {
		prepared, e := collaborationPreparedTx(r.Context(), s.Repo.Pool, chi.URLParam(r, "prepareID"))
		if e != nil {
			writeError(w, e)
			return
		}
		scope, e := scopeFor(r, prepared.Scope.ProjectID, prepared.Scope.BranchID)
		if e == nil && !collaborationSameScope(scope, prepared.Scope) {
			e = pgx.ErrNoRows
		}
		if e == nil {
			e = productionAuthority(r.Context(), s.Repo.Pool, scope, scope.ActorID, false)
		}
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, prepared)
	})
	router.Get("/collaborations/admissions/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, e := s.Repo.Production(r.Context(), chi.URLParam(r, "commandID"))
		if e != nil {
			writeError(w, e)
			return
		}
		scope, e := scopeFor(r, p.Scope.ProjectID, p.Scope.BranchID)
		if e == nil && (p.DomainProfile == nil || p.DomainProfile.Kind != CollaborationProfile || !collaborationSameScope(scope, p.Scope)) {
			e = pgx.ErrNoRows
		}
		if e == nil {
			e = productionAuthority(r.Context(), s.Repo.Pool, scope, scope.ActorID, false)
		}
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, p)
	})
	router.Post("/collaborations/prepare", func(w http.ResponseWriter, r *http.Request) {
		var in CollaborationRequest
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		scope, e := scopeFor(r, in.ProjectID, in.BranchID)
		if e != nil {
			writeError(w, e)
			return
		}
		in.BranchID = scope.BranchID
		if e = in.validate(); e != nil {
			writeError(w, e)
			return
		}
		if s.CollaborationTools == nil || s.CollaborationTools.Execute == nil {
			writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "COLLABORATION_TOOL_UNAVAILABLE", "message": "实际网页、Python或持久工作区执行器尚未配置齐全，未准入模型费用"}})
			return
		}
		model, config, e := currentConfiguration()
		if e != nil {
			writeError(w, e)
			return
		}
		var checkpoint json.RawMessage
		if in.CheckpointID != "" {
			if s.CollaborationTools == nil || s.CollaborationTools.SnapshotCheckpoint == nil {
				writeError(w, collaborationError("COLLABORATION_CHECKPOINT_UNAVAILABLE", "实际checkpoint读取器未配置"))
				return
			}
			checkpoint, e = s.CollaborationTools.SnapshotCheckpoint(r.Context(), scope, in.WorkspaceID, in.CheckpointID)
			if e != nil {
				writeError(w, e)
				return
			}
		}
		out, e := s.Repo.PrepareCollaboration(r.Context(), scope, in, model, config, checkpoint)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Post("/collaborations/admit", func(w http.ResponseWriter, r *http.Request) {
		var in CollaborationAdmission
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		if s.CollaborationTools == nil || s.CollaborationTools.Execute == nil {
			writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "COLLABORATION_TOOL_UNAVAILABLE", "message": "实际协作工具尚未配置齐全，未准入模型费用"}})
			return
		}
		prepared, e := collaborationPreparedTx(r.Context(), s.Repo.Pool, in.PrepareCommandID)
		if e != nil {
			writeError(w, e)
			return
		}
		scope, e := scopeFor(r, prepared.Scope.ProjectID, prepared.Scope.BranchID)
		if e != nil {
			writeError(w, e)
			return
		}
		model, config, e := currentConfiguration()
		if e != nil {
			writeError(w, e)
			return
		}
		if len(prepared.Checkpoint) > 0 {
			if s.CollaborationTools == nil || s.CollaborationTools.CheckCheckpoint == nil {
				writeError(w, collaborationError("COLLABORATION_CHECKPOINT_UNAVAILABLE", "实际checkpoint校验未配置"))
				return
			}
			if e = s.CollaborationTools.CheckCheckpoint(r.Context(), scope, prepared.Checkpoint); e != nil {
				writeError(w, e)
				return
			}
		}
		out, e := s.Repo.AdmitCollaboration(r.Context(), scope, in, model, config)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, out)
	})
	authorize := func(r *http.Request) (ProductionPlan, Scope, error) {
		p, e := s.Repo.Production(r.Context(), chi.URLParam(r, "planID"))
		if e != nil {
			return p, Scope{}, e
		}
		scope, e := scopeFor(r, p.Scope.ProjectID, p.Scope.BranchID)
		if e == nil && (p.DomainProfile == nil || p.DomainProfile.Kind != CollaborationProfile || !collaborationSameScope(p.Scope, scope)) {
			e = pgx.ErrNoRows
		}
		return p, scope, e
	}
	router.Get("/collaborations/plans", func(w http.ResponseWriter, r *http.Request) {
		scope, e := scopeFor(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
		if e != nil {
			writeError(w, e)
			return
		}
		rows, e := s.Repo.Pool.Query(r.Context(), `SELECT `+planColumns+` FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id JOIN collaboration_plans c ON c.plan_id=p.id WHERE p.workspace_id=$1 AND p.project_id=$2 AND p.branch_id=$3 AND p.actor_id=$4 ORDER BY p.created_at DESC LIMIT 100`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID)
		if e != nil {
			writeError(w, e)
			return
		}
		defer rows.Close()
		plans := []ProductionPlan{}
		for rows.Next() {
			p, err := scanProductionPlan(rows)
			if err != nil {
				writeError(w, err)
				return
			}
			plans = append(plans, p)
		}
		if e = rows.Err(); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"plans": plans})
	})
	router.Get("/collaborations/plans/{planID}", func(w http.ResponseWriter, r *http.Request) {
		p, scope, e := authorize(r)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.CollaborationDetail(r.Context(), p.ID, scope)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/collaborations/plans/{planID}/inputs/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		p, scope, e := authorize(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var raw []byte
		var input ProductionInput
		e = s.Repo.Pool.QueryRow(r.Context(), `SELECT payload,receipt,result,received_at,applied_at FROM production_inputs WHERE message_id=$1 AND plan_id=$2 AND actor_id=$3`, chi.URLParam(r, "messageID"), p.ID, scope.ActorID).Scan(&raw, &input.Receipt, &input.Result, &input.ReceivedAt, &input.AppliedAt)
		if e != nil {
			writeError(w, e)
			return
		}
		var saved ProductionInput
		if json.Unmarshal(raw, &saved) != nil {
			writeError(w, collaborationError("COLLABORATION_RECEIPT_INVALID", "原控制回执无法读取"))
			return
		}
		saved.Receipt, saved.Result, saved.ReceivedAt, saved.AppliedAt = input.Receipt, input.Result, input.ReceivedAt, input.AppliedAt
		writeJSON(w, 200, map[string]any{"input": saved})
	})
	router.Post("/collaborations/plans/{planID}/inputs", func(w http.ResponseWriter, r *http.Request) {
		p, scope, e := authorize(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in ProductionInput
		if e = decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		in.PlanID, in.ActorID = p.ID, scope.ActorID
		out, e := s.Repo.AcceptCollaborationInput(r.Context(), in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, out)
	})
}
func collaborationAffected(tasks []ProductionTask, seeds []string) (map[string]bool, error) {
	selected := map[string]bool{}
	locals := map[string]bool{}
	for _, id := range seeds {
		found := false
		for _, t := range tasks {
			if t.ID == id {
				selected[id] = true
				locals[t.Spec.LocalID] = true
				found = true
			}
		}
		if !found {
			return nil, collaborationError("COLLABORATION_TASK_SCOPE_MISMATCH", "返工对象不属于原计划")
		}
	}
	for changed := true; changed; {
		changed = false
		for _, t := range tasks {
			if selected[t.ID] {
				continue
			}
			for _, dep := range t.Spec.DependsOn {
				if locals[dep] {
					selected[t.ID] = true
					locals[t.Spec.LocalID] = true
					changed = true
					break
				}
			}
		}
	}
	return selected, nil
}
func (r *Repository) AcceptCollaborationInput(ctx context.Context, in ProductionInput) (ProductionPlan, error) {
	var out ProductionPlan
	if _, e := uuid.Parse(in.MessageID); e != nil {
		return out, collaborationError("INPUT_ID_INVALID", "需要稳定消息UUID")
	}
	switch in.Kind {
	case "pause", "resume", "cancel", "rework", "finish":
	default:
		return out, collaborationError("COLLABORATION_INPUT_INVALID", "仅允许暂停、恢复、取消、按依赖返工或显式结案")
	}
	in.Receipt = ""
	in.Result = nil
	in.ReceivedAt = in.ReceivedAt.UTC()
	in.AppliedAt = nil
	hash := collaborationHash(struct {
		PlanID, ActorID, MessageID, Kind string
		Revision                         int64
		TaskIDs                          []string
		TaskRevisions                    map[string]int64
		Text                             string
	}{in.PlanID, in.ActorID, in.MessageID, in.Kind, in.ExpectedPlanRevision, in.TaskIDs, in.ExpectedTaskRevisions, in.Text})
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = lockProduction(ctx, tx, in.PlanID)
	if e != nil {
		return out, e
	}
	if out.DomainProfile == nil || out.DomainProfile.Kind != CollaborationProfile || out.Scope.ActorID != in.ActorID {
		return out, pgx.ErrNoRows
	}
	if e = productionAuthority(ctx, tx, out.Scope, in.ActorID, true); e != nil {
		return out, e
	}
	var oldhash string
	e = tx.QueryRow(ctx, `SELECT request_hash FROM production_inputs WHERE message_id=$1`, in.MessageID).Scan(&oldhash)
	if e == nil {
		if oldhash != hash {
			return out, collaborationError("INPUT_IDEMPOTENCY_CONFLICT", "同一消息不能改变控制内容")
		}
		if e = tx.Commit(ctx); e != nil {
			return out, e
		}
		return r.Production(ctx, out.ID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if out.State.Terminal() || out.Control == "cancel" {
		return out, collaborationError("PLAN_CLOSED", "计划已取消或结案，原候选继续保留")
	}
	if in.ExpectedPlanRevision != out.Revision {
		return out, collaborationError("PLAN_REVISION_CONFLICT", "请按原计划最新版本提交控制")
	}
	tasks, e := collaborationTasksTx(ctx, tx, out.ID)
	if e != nil {
		return out, e
	}
	targets := map[string]bool{}
	if in.Kind == "rework" {
		if len(in.TaskIDs) < 1 {
			return out, collaborationError("COLLABORATION_TASK_REQUIRED", "请选择返工的种子岗位")
		}
		targets, e = collaborationAffected(tasks, in.TaskIDs)
		if e != nil {
			return out, e
		}
	} else {
		for _, t := range tasks {
			targets[t.ID] = true
		}
	}
	if in.Kind == "rework" || in.Kind == "finish" {
		for _, t := range tasks {
			if !targets[t.ID] {
				continue
			}
			if in.ExpectedTaskRevisions[t.ID] != t.Revision {
				return out, collaborationError("TASK_REVISION_CONFLICT", "返工及后代岗位版本必须全部核对")
			}
			run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID))
			if err != nil {
				return out, err
			}
			if unresolved, err := invocationUnresolved(ctx, tx, t.RunID); err != nil {
				return out, err
			} else if unresolved {
				return out, collaborationError("COLLABORATION_OUTCOME_UNRESOLVED", "未知原请求必须先按原ID恢复，不能换代重派")
			}
			if !run.State.Terminal() && run.State != Queued {
				return out, collaborationError("COLLABORATION_ACTIVE_RUN_CONFLICT", "原岗位仍在运行或待恢复，请先核对原执行")
			}
			if run.State == Queued {
				var attempted bool
				if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&attempted); e != nil {
					return out, e
				}
				if attempted {
					return out, collaborationError("COLLABORATION_ACTIVE_RUN_CONFLICT", "已执行的原Run仍待恢复，不能当未派发代次清除")
				}
			}
			var claimed bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM collaboration_tool_receipts WHERE run_id=$1 AND state='claimed' AND child_run_id<>'')`, run.ID).Scan(&claimed); e != nil {
				return out, e
			}
			if claimed {
				return out, collaborationError("COLLABORATION_OUTCOME_UNRESOLVED", "真实工具子任务尚未回读完成，不能换代")
			}
			var unknownChild bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM collaboration_tool_admission_outbox o JOIN runtime_runs child ON child.id=o.child_run_id LEFT JOIN sandbox_web_reads w ON w.run_id=child.id LEFT JOIN sandbox_inspections i ON i.run_id=child.id WHERE o.parent_run_id=$1 AND NOT o.stop_proven AND NOT EXISTS(SELECT 1 FROM collaboration_tool_receipts x WHERE x.child_run_id=o.child_run_id AND x.state='succeeded') AND NOT COALESCE((o.name='web.read' AND (w.dispatch_count=0 OR w.termination_proven)) OR (o.name='python.execute.approved' AND (i.dispatch_count=0 OR EXISTS(SELECT 1 FROM sandbox_artifacts a WHERE a.run_id=child.id AND a.output_slot='report' AND a.verification->>'sealed'='true' AND a.verification->>'terminationProven'='true' AND a.verification->>'operationId'=i.operation_id AND a.verification->>'requestHash'=i.exec_hash AND a.verification->>'profileDigest'=i.profile_digest))),false))`, run.ID).Scan(&unknownChild); e != nil {
				return out, e
			}
			if unknownChild {
				return out, collaborationError("COLLABORATION_OUTCOME_UNRESOLVED", "原工具子操作的终止尚未证明；本地失败或取消不能当作可换代依据")
			}
			c, err := collaborationContextTx(ctx, tx, t.RunID)
			if err != nil {
				return out, err
			}
			if e = r.checkCollaborationSourceTx(ctx, tx, c.Prepared); e != nil {
				return out, e
			}
			if in.Kind == "finish" && t.State != "delivered" {
				return out, collaborationError("COLLABORATION_REVIEW_REQUIRED", "三岗真实候选未全部交付，不能结案")
			}
		}
	}
	revision := out.Revision + 1
	if in.Kind == "rework" {
		for _, t := range tasks {
			if !targets[t.ID] {
				continue
			}
			c, err := collaborationContextTx(ctx, tx, t.RunID)
			if err != nil {
				return out, err
			}
			// A dependency which never dispatched still has an original queued
			// Run. Close that superseded generation in the same transaction;
			// unknown/paid attempts were refused above and are never relabeled.
			var unstarted bool
			if e = tx.QueryRow(ctx, `SELECT state='queued' AND NOT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1) FROM runtime_runs WHERE id=$1`, t.RunID).Scan(&unstarted); e != nil {
				return out, e
			}
			if unstarted {
				if e = productionRunState(ctx, tx, t.RunID, Cancelled, "原代次尚未派发，显式依赖返工后保留为取消历史"); e != nil {
					return out, e
				}
			}
			t.Generation++
			t.Revision++
			t.RunID = uuid.NewString()
			t.State = "queued"
			t.Control = ""
			c.RunID = t.RunID
			c.Generation = t.Generation
			c.Dependencies = []CollaborationDependency{}
			c.InputDigest = collaborationContextDigest(c)
			plan := out
			plan.Revision = revision
			if e = insertProductionRun(ctx, tx, collaborationTaskRun(plan, t, c)); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET generation=$2,revision=$3,run_id=$4,state='queued',control='',reason='按依赖返工，旧候选仅作历史',updated_at=now() WHERE id=$1`, t.ID, t.Generation, t.Revision, t.RunID); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, t.ID, t.Generation, t.RunID, revision, marshal(t.Spec), marshal(t.Frozen)); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO collaboration_contexts(run_id,plan_id,task_id,generation,input_digest,context) VALUES($1,$2,$3,$4,$5,$6)`, t.RunID, out.ID, t.ID, t.Generation, c.InputDigest, marshal(c)); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `UPDATE production_artifacts SET disposition='superseded' WHERE task_id=$1 AND generation<$2 AND disposition='delivered'`, t.ID, t.Generation); e != nil {
				return out, e
			}
		}
	} else if in.Kind == "finish" {
		if e = productionRunState(ctx, tx, out.RunID, Succeeded, "作者显式结束协作，全部候选保留，未自动采用"); e != nil {
			return out, e
		}
	} else {
		control := in.Kind
		if control == "resume" {
			control = ""
		}
		if _, e = tx.Exec(ctx, `UPDATE production_plans SET control=$2 WHERE id=$1`, out.ID, control); e != nil {
			return out, e
		}
		for _, t := range tasks {
			if t.State == "delivered" || t.State == "cancelled" {
				continue
			}
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET control=$2,revision=revision+1,updated_at=now() WHERE id=$1`, t.ID, control); e != nil {
				return out, e
			}
			if e = signalProductionRun(ctx, tx, t.RunID, control, in.MessageID); e != nil {
				return out, e
			}
			if in.Kind == "resume" {
				// Wake the same Creative workflow and its persisted pendingStep.
				// The original response spool is finalized before any new call.
				if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET state='queued',reason='',revision=revision+1,updated_at=now() WHERE id=$1 AND state IN('paused','waiting_input','waiting_approval','waiting_external','interrupted')`, t.RunID); e != nil {
					return out, e
				}
			}
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE production_plans SET revision=$2 WHERE id=$1`, out.ID, revision); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,$2,$3,$4,$5)`, out.ID, revision, marshal(out.Spec), in.ActorID, "collaboration "+in.Kind); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_inputs(message_id,plan_id,actor_id,request_hash,kind,targets,expected_plan_revision,payload,receipt,result,applied_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'applied',$9,now())`, in.MessageID, out.ID, in.ActorID, hash, in.Kind, marshal(in.TaskIDs), in.ExpectedPlanRevision, marshal(in), marshal(map[string]any{"affectedTaskIds": targets, "planRevision": revision, "adopted": false})); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,message_id,workflow_id,kind) VALUES($1,$2,$3,'signal') ON CONFLICT DO NOTHING`, out.ID, in.MessageID, "orafo-plan-"+out.ID); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return r.Production(ctx, out.ID)
}
