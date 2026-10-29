package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// An omitted selection preserves the original resolver byte-for-byte. Explicit
// recipe consumption is limited to already registered professional text tasks.
func ResolveSelectedCreativeTeamRuntimeTx(ctx context.Context, tx pgx.Tx, workspace, roleID, taskType string, selection *creativeteam.RuntimeSelection) (creativeteam.RuntimeBinding, error) {
	if selection == nil {
		return ResolveCreativeTeamRuntimeTx(ctx, tx, workspace, roleID, taskType)
	}
	var out creativeteam.RuntimeBinding
	if err := creativeteam.ValidateRuntimeSelection(selection); err != nil {
		return out, domain.E("invalid_argument", err.Error())
	}
	task, ok := drama.ProfessionalTask(taskType)
	if !ok || task.RoleID != roleID {
		return out, domain.E("conflict", "明确团队槽位仅支持该岗位已经注册的专业文字任务")
	}
	if err := creativeTeamRuntimeLock(ctx, tx, workspace); err != nil {
		return out, err
	}
	ref, raw, present, enabled, err := creativeTeamActive(ctx, tx, workspace, creativeteam.RecipeKind, selection.RecipeRef.ID)
	if err != nil {
		return out, err
	}
	if !present || !enabled || ref == nil || *ref != selection.RecipeRef {
		return out, domain.E("revision_conflict", "所选团队配方已换版、停用或尚未明确启用；没有回退到独立岗位")
	}
	var recipe creativeteam.Recipe
	if json.Unmarshal(raw, &recipe) != nil || recipe.WorkType != ref.ID || creativeteam.Digest(raw) != ref.Digest {
		return out, creativeTeamRuntimeError()
	}
	var slot *creativeteam.Slot
	for i := range recipe.Slots {
		if recipe.Slots[i].SlotID == selection.SlotID {
			if slot != nil {
				return out, creativeTeamRuntimeError()
			}
			slot = &recipe.Slots[i]
		}
	}
	if slot == nil || slot.PersonaID != roleID || slot.HandoffStrategy != "accepted_only" {
		return out, domain.E("conflict", "所选团队槽位不属于本岗位或交接合同不符")
	}
	allowed := false
	for _, tt := range slot.TaskTypes {
		if tt == taskType {
			allowed = true
		}
	}
	if !allowed {
		return out, domain.E("conflict", "所选团队槽位没有明确登记本次专业文字任务")
	}
	definitionRef, body, state, err := creativeTeamRevision(ctx, tx, workspace, creativeteam.DefinitionKind, slot.PersonaID, slot.DefinitionRef.Revision)
	if err != nil {
		return out, err
	}
	if definitionRef != slot.DefinitionRef || state != "staged" {
		return out, creativeTeamRuntimeError()
	}
	var definition creativeteam.Definition
	if json.Unmarshal(body, &definition) != nil || definition.PersonaID != roleID || definition.RoleID == nil || *definition.RoleID != roleID {
		return out, creativeTeamRuntimeError()
	}
	if err = creativeteam.CheckTask(definition, taskType); err != nil {
		return out, domain.E("conflict", err.Error())
	}
	out = creativeteam.RuntimeBinding{DefinitionRef: &definitionRef, Definition: &definition, RecipeRef: ref, Recipe: &recipe, SlotID: slot.SlotID, MemberName: slot.MemberName}
	if err = CheckCreativeTeamRuntimeEnabledTx(ctx, tx, workspace, roleID, out); err != nil {
		return creativeteam.RuntimeBinding{}, err
	}
	return out, nil
}
