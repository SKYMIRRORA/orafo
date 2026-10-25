package data

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

// Media uses an explicitly enabled persona definition, never a recipe slot or
// the legacy text writer. Actual provider routing and prices are separately
// frozen by the media admission service.
func ResolveAgentMediaDefinitionTx(ctx context.Context, tx pgx.Tx, workspace, personaID, operationID string) (creativeteam.RuntimeBinding, error) {
	var out creativeteam.RuntimeBinding
	if err := creativeTeamRuntimeLock(ctx, tx, workspace); err != nil {
		return out, err
	}
	ref, raw, present, enabled, err := creativeTeamActive(ctx, tx, workspace, creativeteam.DefinitionKind, personaID)
	if err != nil {
		return out, err
	}
	if !present || !enabled {
		return out, domain.E("conflict", "媒体制作需要该岗位明确启用的专业定义")
	}
	var definition creativeteam.Definition
	if json.Unmarshal(raw, &definition) != nil || definition.PersonaID != personaID || definition.RoleID == nil || *definition.RoleID != personaID {
		return out, creativeTeamRuntimeError()
	}
	if err := creativeteam.CheckMediaDefinition(definition, operationID); err != nil {
		return out, domain.E("conflict", err.Error())
	}
	out = creativeteam.RuntimeBinding{DefinitionRef: ref, Definition: &definition, MemberName: definition.DisplayName}
	if err := CheckCreativeTeamRuntimeEnabledTx(ctx, tx, workspace, personaID, out); err != nil {
		return creativeteam.RuntimeBinding{}, err
	}
	return out, nil
}

func VerifyAgentMediaDefinitionTx(ctx context.Context, tx pgx.Tx, workspace, personaID, operationID string, frozen creativeteam.RuntimeBinding) error {
	current, err := ResolveAgentMediaDefinitionTx(ctx, tx, workspace, personaID, operationID)
	if err != nil {
		return err
	}
	left, _ := json.Marshal(frozen)
	right, _ := json.Marshal(current)
	if frozen.Legacy || creativeteam.Digest(left) != creativeteam.Digest(right) {
		return domain.E("revision_conflict", "准备后的岗位媒体定义已变化，不能替换原版本或沿新ID重派")
	}
	return nil
}
