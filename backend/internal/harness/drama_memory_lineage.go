package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
)

// Only real producer bindings can introduce inherited pins. A caller's resource
// JSON and the active developer definition cannot manufacture provenance.
func inheritDramaMemorySelectionsTx(ctx context.Context, tx pgx.Tx, scope Scope, planID, target, goal string, resources []DramaFrozenResource, direct []DramaMemorySelection, team *creativeteam.RuntimeBinding) ([]DramaMemorySelection, error) {
	// Producer invalidation is project-wide, while a retrieval digest can cover
	// only one target. Read producer flags after acquiring the same original
	// memory lock as mutations; a pre-wait binding snapshot cannot authorize a
	// new downstream preparation after another target invalidates the project.
	if err := lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); err != nil {
		return nil, err
	}
	out := append([]DramaMemorySelection(nil), direct...)
	seen := map[string]bool{}
	for _, selection := range out {
		seen[selection.Pin.ID] = true
	}
	for _, resource := range resources {
		var taskID string
		var generation int
		var err error
		switch resource.Kind {
		case "production_artifact", "candidate_script":
			err = tx.QueryRow(ctx, `SELECT a.task_id,a.generation FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE a.id=$1 AND t.plan_id=$2`, resource.ID, planID).Scan(&taskID, &generation)
		case "drama_finding":
			err = tx.QueryRow(ctx, `SELECT f.task_id,f.generation FROM drama_agent_findings f JOIN production_tasks t ON t.id=f.task_id WHERE f.id=$1 AND t.plan_id=$2`, resource.ID, planID).Scan(&taskID, &generation)
		case "rework_plan":
			err = tx.QueryRow(ctx, `SELECT r.task_id,r.generation FROM drama_agent_reworks r JOIN production_tasks t ON t.id=r.task_id WHERE r.id=$1 AND t.plan_id=$2`, resource.ID, planID).Scan(&taskID, &generation)
		default:
			continue
		}
		if err != nil {
			return nil, err
		}
		var raw []byte
		var actor, ws, project, branch string
		err = tx.QueryRow(ctx, `SELECT b.binding,p.actor_id,p.workspace_id,p.project_id,p.branch_id FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_plans p ON p.id=t.plan_id WHERE b.task_id=$1 AND b.generation=$2`, taskID, generation).Scan(&raw, &actor, &ws, &project, &branch)
		if err != nil {
			return nil, err
		}
		if actor != scope.ActorID || ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
			return nil, invocationError("DRAMA_MEMORY_SCOPE_DENIED", "派生记忆须来自同一作者工程分支的原绑定")
		}
		var source DramaTaskBinding
		if err = json.Unmarshal(raw, &source); err != nil {
			return nil, err
		}
		if source.MemoryInvalidated || source.MemoryPayloadDeleted {
			return nil, invocationError("DRAMA_MEMORY_STALE", "来源产物的制作记忆已变化或被遗忘")
		}
		for _, selection := range source.MemorySelections {
			if seen[selection.Pin.ID] {
				continue
			}
			selection.Inherited = true
			out = append(out, selection)
			seen[selection.Pin.ID] = true
		}
	}
	if err := ValidateDramaMemorySelectionsTx(ctx, tx, scope, target, goal, out, team); err != nil {
		return nil, err
	}
	return out, nil
}
