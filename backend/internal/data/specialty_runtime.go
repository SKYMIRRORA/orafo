package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func ResolveSpecialtyCreativeTeamRuntimeTx(ctx context.Context, tx pgx.Tx, workspace, roleID, taskType string) (creativeteam.RuntimeBinding, error) {
	var out creativeteam.RuntimeBinding
	task, ok := drama.SpecialtyTask(taskType)
	if !ok || task.RoleID != roleID {
		return out, domain.E("invalid_argument", "专项任务与岗位不匹配")
	}
	if err := creativeTeamRuntimeLock(ctx, tx, workspace); err != nil {
		return out, err
	}
	ref, raw, present, enabled, err := creativeTeamActive(ctx, tx, workspace, creativeteam.DefinitionKind, roleID)
	if err != nil {
		return out, err
	}
	if !present || !enabled || ref == nil {
		return out, domain.E("conflict", "专项需要明确启用并许可专用工具的当前岗位定义")
	}
	var definition creativeteam.Definition
	if json.Unmarshal(raw, &definition) != nil || definition.RoleID == nil || *definition.RoleID != roleID || definition.PersonaID != roleID {
		return out, creativeTeamRuntimeError()
	}
	if err = creativeteam.CheckTask(definition, taskType); err != nil {
		return out, domain.E("conflict", err.Error())
	}
	out = creativeteam.RuntimeBinding{DefinitionRef: ref, Definition: &definition, MemberName: definition.DisplayName}
	if err = CheckCreativeTeamRuntimeEnabledTx(ctx, tx, workspace, roleID, out); err != nil {
		return creativeteam.RuntimeBinding{}, err
	}
	return out, nil
}
