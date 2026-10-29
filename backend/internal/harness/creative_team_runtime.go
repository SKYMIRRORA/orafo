package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
)

// Configuration is a restriction of the registered task contract. It never
// creates tools, routes, scopes or approval, and never edits an approved budget.
func checkCreativeTeamLimits(team creativeteam.RuntimeBinding, taskType string, limits map[string]int) error {
	if team.Legacy {
		if team.Definition != nil || team.DefinitionRef != nil || team.Recipe != nil || team.RecipeRef != nil {
			return invocationError("DRAMA_TEAM_INVALID", "旧合同不能夹带专业配置")
		}
		return nil
	}
	if team.Definition == nil || team.DefinitionRef == nil {
		return invocationError("DRAMA_TEAM_INVALID", "专业配置缺少固定定义")
	}
	raw := marshal(team.Definition)
	if team.DefinitionRef.Kind != creativeteam.DefinitionKind || team.DefinitionRef.ID != team.Definition.PersonaID || team.DefinitionRef.Revision < 1 || creativeteam.Digest(raw) != team.DefinitionRef.Digest {
		return invocationError("DRAMA_TEAM_INVALID", "专业配置与固定摘要不符")
	}
	if err := creativeteam.CheckTask(*team.Definition, taskType); err != nil {
		return invocationError("DRAMA_TEAM_INVALID", err.Error())
	}
	if len(limits) != len(team.Definition.Limits) {
		return invocationError("DRAMA_TEAM_LIMIT", "配置和任务限制项不同")
	}
	for key, value := range limits {
		cap, ok := team.Definition.Limits[key]
		if !ok || value < 0 || int64(value) > cap {
			return invocationError("DRAMA_TEAM_LIMIT", "请求超过专业配置的 "+key+" 限制；未更改原预算")
		}
	}
	return nil
}

func addCreativeTeamRefs(dst map[string]any, team *creativeteam.RuntimeBinding) {
	if team == nil || team.Legacy {
		return
	}
	if team.DefinitionRef != nil {
		dst["agentDefinitionRef"] = team.DefinitionRef
	}
	if team.RecipeRef != nil {
		dst["teamRecipeRef"] = team.RecipeRef
	}
}
func creativeTeamAllows(team *creativeteam.RuntimeBinding, operation string) bool {
	if team == nil || team.Legacy {
		return true
	}
	if team.Definition == nil {
		return false
	}
	for _, op := range team.Definition.OperationIDs {
		if op == operation {
			return true
		}
	}
	return false
}
func checkCreativeTeamBindingTx(ctx context.Context, tx pgx.Tx, workspace string, b DramaTaskBinding) error {
	if err := checkDramaSpecialtyBinding(b); err != nil {
		return err
	}
	team := creativeteam.RuntimeBinding{Legacy: true}
	if b.CreativeTeam != nil {
		team = *b.CreativeTeam
	}
	if err := checkCreativeTeamLimits(team, b.TaskType, b.Limits); err != nil {
		return err
	}
	return data.CheckCreativeTeamRuntimeEnabledTx(ctx, tx, workspace, b.RoleID, team)
}
