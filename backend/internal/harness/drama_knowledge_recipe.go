package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/drama"
)

func dramaKnowledgeRecipeRequestHash(scopeDigest, taskType, goalDigest string, entries []data.KnowledgeReference, selected *creativeteam.RuntimeSelection) string {
	hash := dramaHash(struct {
		ScopeDigest, TaskType, GoalDigest string
		Entries                           []data.KnowledgeReference
	}{scopeDigest, taskType, goalDigest, entries})
	if selected != nil {
		hash = dramaHash(map[string]any{"requestHash": hash, "teamRecipeSelection": selected})
	}
	return hash
}

func checkDramaKnowledgeRecipe(v dramaKnowledgeRecord, taskType string, team *creativeteam.RuntimeBinding) error {
	var selected *creativeteam.RuntimeSelection
	if _, registered := drama.ProfessionalTask(taskType); registered && team != nil && team.RecipeRef != nil {
		selected = &creativeteam.RuntimeSelection{RecipeRef: *team.RecipeRef, SlotID: team.SlotID}
	}
	if dramaKnowledgeRecipeRequestHash(v.ScopeDigest, v.TaskType, v.GoalDigest, v.Entries, selected) != v.RequestHash {
		return knowledgeInvalid("原知识预览的固定团队与槽位不同；不会换用当前岗位配置")
	}
	return nil
}

// A downstream reviewer can inherit a preview created by another slot. Recover
// its selection from the original direct binding and exact original request
// hash, never by substituting the recipient's current recipe or active pointer.
func dramaKnowledgeRecipeOriginTx(ctx context.Context, tx pgx.Tx, scope Scope, v dramaKnowledgeRecord, current DramaTaskBinding) (*creativeteam.RuntimeSelection, error) {
	check := func(b DramaTaskBinding) *creativeteam.RuntimeSelection {
		if b.TaskType != v.TaskType || b.CreativeTeam == nil || b.CreativeTeam.RecipeRef == nil {
			return nil
		}
		candidate := &creativeteam.RuntimeSelection{RecipeRef: *b.CreativeTeam.RecipeRef, SlotID: b.CreativeTeam.SlotID}
		if dramaKnowledgeRecipeRequestHash(v.ScopeDigest, v.TaskType, v.GoalDigest, v.Entries, candidate) != v.RequestHash {
			return nil
		}
		return candidate
	}
	if dramaKnowledgeRecipeRequestHash(v.ScopeDigest, v.TaskType, v.GoalDigest, v.Entries, nil) == v.RequestHash {
		return nil, nil
	}
	if candidate := check(current); candidate != nil {
		return candidate, nil
	}
	rows, err := tx.Query(ctx, `SELECT b.binding FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_plans p ON p.id=t.plan_id WHERE p.workspace_id=$1 AND p.actor_id=$2 AND p.project_id=$3 AND p.branch_id=$4 AND b.task_type=$5 AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(b.binding->'knowledgeSelections','[]')) selected WHERE selected#>>'{pin,id}'=$6 AND COALESCE(selected->>'inherited','false')='false') ORDER BY b.task_id,b.generation`, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, v.TaskType, v.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var b DramaTaskBinding
		if json.Unmarshal(raw, &b) != nil {
			return nil, knowledgeInvalid("原知识来源绑定无法核对")
		}
		if candidate := check(b); candidate != nil {
			return candidate, nil
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return nil, knowledgeUnavailable("原知识预览的固定团队来源尚无法核对；保留原预览编号，不替换为当前团队")
}
