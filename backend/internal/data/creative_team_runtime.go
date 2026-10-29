package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// Standalone professional tasks require an explicitly enabled definition for
// their exact persona. The original six tasks retain their short-drama recipe
// and legacy behavior; no unrelated recipe can become their controller.
func ResolveCreativeTeamRuntimeTx(ctx context.Context, tx pgx.Tx, workspace, roleID, taskType string) (creativeteam.RuntimeBinding, error) {
	var out creativeteam.RuntimeBinding
	if err := creativeTeamRuntimeLock(ctx, tx, workspace); err != nil {
		return out, err
	}
	if strings.HasPrefix(taskType, "professional.") {
		return resolveProfessionalRuntimeTx(ctx, tx, workspace, roleID, taskType)
	}
	ref, raw, present, enabled, err := creativeTeamActive(ctx, tx, workspace, creativeteam.RecipeKind, "short_drama")
	if err != nil {
		return out, err
	}
	if present && !enabled {
		return out, domain.E("conflict", "团队配方已显式停用或退役")
	}
	if present && enabled {
		var recipe creativeteam.Recipe
		if json.Unmarshal(raw, &recipe) != nil {
			return out, creativeTeamRuntimeError()
		}
		for _, slot := range recipe.Slots {
			hasTask := false
			for _, tt := range slot.TaskTypes {
				if tt == taskType {
					hasTask = true
				}
			}
			if !hasTask {
				continue
			}
			definitionRef, body, state, e := creativeTeamRevision(ctx, tx, workspace, creativeteam.DefinitionKind, slot.PersonaID, slot.DefinitionRef.Revision)
			if e != nil {
				return out, e
			}
			if definitionRef != slot.DefinitionRef || state != "staged" {
				return out, creativeTeamRuntimeError()
			}
			var def creativeteam.Definition
			if json.Unmarshal(body, &def) != nil || def.RoleID == nil || *def.RoleID != roleID {
				return out, creativeTeamRuntimeError()
			}
			if e = creativeteam.CheckTask(def, taskType); e != nil {
				return out, domain.E("conflict", e.Error())
			}
			out = creativeteam.RuntimeBinding{DefinitionRef: &definitionRef, Definition: &def, RecipeRef: ref, Recipe: &recipe, SlotID: slot.SlotID, MemberName: slot.MemberName}
			if e = CheckCreativeTeamRuntimeEnabledTx(ctx, tx, workspace, roleID, out); e != nil {
				return out, e
			}
			return out, nil
		}
		return out, domain.E("conflict", "当前生效配方没有本任务的唯一可执行槽位")
	}
	ref, raw, present, enabled, err = creativeTeamActive(ctx, tx, workspace, creativeteam.DefinitionKind, roleID)
	if err != nil {
		return out, err
	}
	if !present {
		return creativeteam.RuntimeBinding{Legacy: true}, nil
	}
	if !enabled {
		return out, domain.E("conflict", "专业定义已显式停用")
	}
	var def creativeteam.Definition
	if json.Unmarshal(raw, &def) != nil || def.RoleID == nil || *def.RoleID != roleID {
		return out, creativeTeamRuntimeError()
	}
	if err = creativeteam.CheckTask(def, taskType); err != nil {
		return out, domain.E("conflict", err.Error())
	}
	return creativeteam.RuntimeBinding{DefinitionRef: ref, Definition: &def, MemberName: def.DisplayName}, nil
}

func resolveProfessionalRuntimeTx(ctx context.Context, tx pgx.Tx, workspace, roleID, taskType string) (creativeteam.RuntimeBinding, error) {
	var out creativeteam.RuntimeBinding
	task, err := drama.Task(taskType)
	if err != nil || task.RoleID != roleID || taskType != "professional."+roleID {
		return out, domain.E("conflict", "专业任务与注册岗位不匹配")
	}
	ref, raw, present, enabled, err := creativeTeamActive(ctx, tx, workspace, creativeteam.DefinitionKind, roleID)
	if err != nil {
		return out, err
	}
	if !present || !enabled {
		return out, domain.E("conflict", "专业任务需要该岗位明确启用的专业定义")
	}
	var def creativeteam.Definition
	if json.Unmarshal(raw, &def) != nil || def.PersonaID != roleID || def.RoleID == nil || *def.RoleID != roleID {
		return out, creativeTeamRuntimeError()
	}
	if err = creativeteam.CheckTask(def, taskType); err != nil {
		return out, domain.E("conflict", err.Error())
	}
	out = creativeteam.RuntimeBinding{DefinitionRef: ref, Definition: &def, MemberName: def.DisplayName}
	if err = CheckCreativeTeamRuntimeEnabledTx(ctx, tx, workspace, roleID, out); err != nil {
		return creativeteam.RuntimeBinding{}, err
	}
	return out, nil
}

// Admission compares the originally prepared binding with current preparation.
// Runtime execution must use CheckEnabled instead: a later active pointer must
// never replace the professional section frozen in an admitted original Run.
func VerifyCreativeTeamRuntimeTx(ctx context.Context, tx pgx.Tx, workspace, roleID, taskType string, binding creativeteam.RuntimeBinding) error {
	var selection *creativeteam.RuntimeSelection
	if _, professional := drama.ProfessionalTask(taskType); professional && binding.RecipeRef != nil {
		selection = &creativeteam.RuntimeSelection{RecipeRef: *binding.RecipeRef, SlotID: binding.SlotID}
	}
	var current creativeteam.RuntimeBinding
	var err error
	if _, specialty := drama.SpecialtyTask(taskType); specialty {
		current, err = ResolveSpecialtyCreativeTeamRuntimeTx(ctx, tx, workspace, roleID, taskType)
	} else {
		current, err = ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, workspace, roleID, taskType, selection)
	}
	if err != nil {
		return err
	}
	left, _ := json.Marshal(binding)
	right, _ := json.Marshal(current)
	if creativeteam.Digest(left) != creativeteam.Digest(right) {
		return domain.E("revision_conflict", "准备后的团队配置已变化，原准备版本不能静默换版")
	}
	return nil
}
func CheckCreativeTeamRuntimeEnabledTx(ctx context.Context, tx pgx.Tx, workspace, roleID string, binding creativeteam.RuntimeBinding) error {
	if err := creativeTeamRuntimeLock(ctx, tx, workspace); err != nil {
		return err
	}
	if binding.Legacy {
		if binding.DefinitionRef != nil || binding.Definition != nil || binding.RecipeRef != nil || binding.Recipe != nil {
			return creativeTeamRuntimeError()
		}
		// A legacy prepared task can continue across a new publication, but an
		// explicit stop of its role is still respected before any future send.
		var stopped bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_team_documents WHERE workspace_id=$1 AND ((kind='definition' AND key=$2) OR (kind='recipe' AND key='short_drama')) AND active_revision IS NOT NULL AND NOT enabled)`, workspace, roleID).Scan(&stopped); err != nil {
			return err
		}
		if stopped {
			return domain.E("conflict", "原岗位已显式停用")
		}
		return nil
	}
	if binding.DefinitionRef == nil || binding.Definition == nil || binding.Definition.RoleID == nil || *binding.Definition.RoleID != roleID {
		return creativeTeamRuntimeError()
	}
	raw, _ := json.Marshal(binding.Definition)
	if binding.DefinitionRef.Kind != creativeteam.DefinitionKind || binding.DefinitionRef.ID != binding.Definition.PersonaID || creativeteam.Digest(raw) != binding.DefinitionRef.Digest {
		return creativeTeamRuntimeError()
	}
	if err := creativeTeamCheckRefEnabled(ctx, tx, workspace, *binding.DefinitionRef); err != nil {
		return err
	}
	if (binding.RecipeRef == nil) != (binding.Recipe == nil) {
		return creativeTeamRuntimeError()
	}
	if binding.RecipeRef != nil {
		raw, _ = json.Marshal(binding.Recipe)
		if binding.RecipeRef.Kind != creativeteam.RecipeKind || binding.RecipeRef.ID != binding.Recipe.WorkType || creativeteam.Digest(raw) != binding.RecipeRef.Digest {
			return creativeTeamRuntimeError()
		}
		if err := creativeTeamCheckRefEnabled(ctx, tx, workspace, *binding.RecipeRef); err != nil {
			return err
		}
		found := false
		for _, s := range binding.Recipe.Slots {
			if s.SlotID == binding.SlotID && s.MemberName == binding.MemberName && s.DefinitionRef == *binding.DefinitionRef {
				found = true
			}
		}
		if !found {
			return creativeTeamRuntimeError()
		}
	}
	return nil
}
func creativeTeamCheckRefEnabled(ctx context.Context, tx pgx.Tx, workspace string, ref creativeteam.Ref) error {
	if !creativeteam.ValidRef(ref) {
		return creativeTeamRuntimeError()
	}
	var digest, state string
	var enabled bool
	var active *int64
	err := tx.QueryRow(ctx, `SELECT r.digest,r.state,d.enabled,d.active_revision FROM creative_team_revisions r JOIN creative_team_documents d USING(workspace_id,kind,key) WHERE r.workspace_id=$1 AND r.kind=$2 AND r.key=$3 AND r.revision=$4 FOR SHARE OF r,d`, workspace, ref.Kind, ref.ID, ref.Revision).Scan(&digest, &state, &enabled, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return creativeTeamRuntimeError()
	}
	if err != nil {
		return err
	}
	if digest != ref.Digest || state == "retired" || active == nil || !enabled {
		return domain.E("conflict", "原固定团队配置已停用、退役或不可核验")
	}
	return nil
}
func creativeTeamActive(ctx context.Context, q PropOriginQuerier, workspace string, kind creativeteam.DocumentKind, key string) (*creativeteam.Ref, json.RawMessage, bool, bool, error) {
	var revision *int64
	var enabled bool
	err := q.QueryRow(ctx, `SELECT active_revision,enabled FROM creative_team_documents WHERE workspace_id=$1 AND kind=$2 AND key=$3 FOR SHARE`, workspace, kind, key).Scan(&revision, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, false, false, nil
	}
	if err != nil {
		return nil, nil, false, false, err
	}
	if revision == nil {
		return nil, nil, false, false, nil
	}
	ref, raw, state, err := creativeTeamRevision(ctx, q, workspace, kind, key, *revision)
	if err != nil {
		return nil, nil, true, false, err
	}
	if state == "retired" {
		enabled = false
	}
	return &ref, raw, true, enabled, nil
}

// The shared workspace control lock also covers absence of a head row. Merely
// locking an existing row cannot protect a legacy prepare from first publish.
// These are short database transactions; callers must not retain them across
// Meter or provider I/O. Publication and explicit stop use the exclusive lock.
func creativeTeamRuntimeLock(ctx context.Context, tx pgx.Tx, workspace string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended('creative-team-control:'||$1,0))`, workspace)
	return err
}
func creativeTeamControlLock(ctx context.Context, tx pgx.Tx, workspace string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('creative-team-control:'||$1,0))`, workspace)
	return err
}
func creativeTeamRuntimeError() error {
	return domain.E("conflict", "原固定创作团队配置不可核验；不可换版本或沿新ID重派")
}
