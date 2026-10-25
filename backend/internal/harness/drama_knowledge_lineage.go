package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
)

func inheritDramaKnowledgeSelectionsTx(ctx context.Context, tx pgx.Tx, scope Scope, planID, target, taskType, goal string, resources []DramaFrozenResource, direct []DramaKnowledgeSelection, team *creativeteam.RuntimeBinding) ([]DramaKnowledgeSelection, error) {
	// Acquire the mutation lock before reading producer flags, including a
	// zero-direct downstream task with a disabled knowledge policy.
	if err := data.LockKnowledgeReferencesTx(ctx, tx, knowledgePrincipal(scope)); err != nil {
		return nil, err
	}
	out := append([]DramaKnowledgeSelection(nil), direct...)
	seen := map[string]bool{}
	for _, s := range out {
		seen[s.Pin.ID] = true
	}
	for _, resource := range resources {
		var task string
		var generation int
		var err error
		switch resource.Kind {
		case "production_artifact", "candidate_script":
			err = tx.QueryRow(ctx, `SELECT a.task_id,a.generation FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE a.id=$1 AND t.plan_id=$2`, resource.ID, planID).Scan(&task, &generation)
		case "drama_finding":
			err = tx.QueryRow(ctx, `SELECT f.task_id,f.generation FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id WHERE f.id=$1 AND t.plan_id=$2`, resource.ID, planID).Scan(&task, &generation)
		case "rework_plan":
			err = tx.QueryRow(ctx, `SELECT r.task_id,r.generation FROM drama_agent_reworks r JOIN production_tasks t ON t.id=r.task_id WHERE r.id=$1 AND t.plan_id=$2`, resource.ID, planID).Scan(&task, &generation)
		default:
			continue
		}
		if err != nil {
			return nil, err
		}
		var raw []byte
		var actor, ws, project, branch string
		err = tx.QueryRow(ctx, `SELECT b.binding,p.actor_id,p.workspace_id,p.project_id,p.branch_id FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_plans p ON p.id=t.plan_id WHERE b.task_id=$1 AND b.generation=$2`, task, generation).Scan(&raw, &actor, &ws, &project, &branch)
		if err != nil {
			return nil, err
		}
		if actor != scope.ActorID || ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
			return nil, knowledgeInvalid("派生知识须来自同作者工程分支的原生产者绑定")
		}
		var producer DramaTaskBinding
		if json.Unmarshal(raw, &producer) != nil {
			return nil, knowledgeUnavailable("原生产者绑定无法核对")
		}
		if producer.KnowledgeInvalidated || producer.KnowledgePayloadDeleted {
			return nil, knowledgeUnavailable("原生产者知识已失效或删除")
		}
		for _, s := range producer.KnowledgeSelections {
			if seen[s.Pin.ID] {
				continue
			}
			s.Inherited = true
			out = append(out, s)
			seen[s.Pin.ID] = true
		}
	}
	if err := ValidateDramaKnowledgeSelectionsTx(ctx, tx, scope, target, taskType, goal, out, team); err != nil {
		return nil, err
	}
	return out, nil
}
