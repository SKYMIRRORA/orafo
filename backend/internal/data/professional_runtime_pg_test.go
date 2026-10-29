package data

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func professionalRuntimeResolve(t *testing.T, s *Store, p Principal, roleID, taskType string) (creativeteam.RuntimeBinding, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	binding, err := ResolveCreativeTeamRuntimeTx(ctx, tx, p.WorkspaceID, roleID, taskType)
	if err == nil {
		err = tx.Commit(ctx)
	}
	return binding, err
}

func professionalRuntimeCheck(t *testing.T, s *Store, p Principal, roleID, taskType string, binding creativeteam.RuntimeBinding, admission bool) error {
	t.Helper()
	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if admission {
		return VerifyCreativeTeamRuntimeTx(ctx, tx, p.WorkspaceID, roleID, taskType, binding)
	}
	return CheckCreativeTeamRuntimeEnabledTx(ctx, tx, p.WorkspaceID, roleID, binding)
}

func TestProfessionalRuntimePGAllPersonasRequireExplicitDefinitions(t *testing.T) {
	s, p, _ := fixture(t)
	personas := creativeteam.Catalog().Personas
	if len(personas) != 36 {
		t.Fatalf("reviewed persona coverage changed: %d", len(personas))
	}
	for _, persona := range personas {
		t.Run(persona.PersonaID, func(t *testing.T) {
			roleID, taskType := persona.PersonaID, "professional."+persona.PersonaID
			registered, err := drama.Task(taskType)
			if err != nil || registered.RoleID != roleID || len(registered.OperationIDs) != 2 {
				t.Fatalf("missing exact professional task: %+v %v", registered, err)
			}
			if binding, err := professionalRuntimeResolve(t, s, p, roleID, taskType); errorCode(err) != "conflict" || binding.Legacy {
				t.Fatalf("unconfigured role acquired legacy execution: %+v %v", binding, err)
			}
			definition := persona.Definition
			definition.ProfessionalPrompt += "\n本修订仅按本次固定输入提出专业文字建议。"
			definition.OperationIDs = append([]string(nil), registered.OperationIDs...)
			definition.Limits["maxModelSteps"] = 3
			definition.Limits["maxToolCalls"] = 2
			definition.Limits["outputTokenLimit"] = 777
			saved := creativeTeamTestSave(t, s, p, definition, 0)
			if _, err := professionalRuntimeResolve(t, s, p, roleID, taskType); errorCode(err) != "conflict" {
				t.Fatal("draft became execution authority", err)
			}
			creativeTeamTestAction(t, s, p, saved.Ref, "validate", 0)
			stage := creativeTeamTestAction(t, s, p, saved.Ref, "stage", 0)
			if stage.State != "staged" {
				t.Fatalf("professional definition did not assemble: %+v", stage)
			}
			if _, err := professionalRuntimeResolve(t, s, p, roleID, taskType); errorCode(err) != "conflict" {
				t.Fatal("staging silently enabled role", err)
			}
			creativeTeamTestAction(t, s, p, saved.Ref, "activate", 0)
			binding, err := professionalRuntimeResolve(t, s, p, roleID, taskType)
			if err != nil || binding.Legacy || binding.DefinitionRef == nil || *binding.DefinitionRef != saved.Ref || binding.Definition == nil || !reflect.DeepEqual(*binding.Definition, definition) || binding.RecipeRef != nil || binding.Recipe != nil || binding.SlotID != "" || binding.MemberName != definition.DisplayName {
				t.Fatalf("task did not freeze its explicit definition, operations and limits: %+v %v", binding, err)
			}
			if err := professionalRuntimeCheck(t, s, p, roleID, taskType, binding, true); err != nil {
				t.Fatal("unchanged explicit preparation failed admission", err)
			}
			if err := professionalRuntimeCheck(t, s, p, roleID, taskType, binding, false); err != nil {
				t.Fatal("enabled original binding failed final dispatch gate", err)
			}
		})
	}
	var runs, attempts int
	if err := s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &attempts); err != nil || runs != 0 || attempts != 0 {
		t.Fatalf("configuration control created model work: %d/%d %v", runs, attempts, err)
	}
}

func TestProfessionalRuntimePGFrozenVersionAndIndependentRecipeStop(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	writer := creativeTeamTestDefinition(t, "episode_writer")
	first := creativeTeamTestPublish(t, s, p, writer, 0, 0)
	reviewer := creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition(t, "script_reviewer"), 0, 0)
	creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition(t, "prose_editor"), 0, 0)
	get := func(role string) creativeteam.RuntimeBinding {
		t.Helper()
		b, err := professionalRuntimeResolve(t, s, p, role, "professional."+role)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	frozen, independent := get("episode_writer"), get("prose_editor")
	recipe := creativeteam.Catalog().RecipeTemplates[0]
	recipe.Slots[0].DefinitionRef, recipe.Slots[1].DefinitionRef = first.Ref, reviewer.Ref
	raw, _ := json.Marshal(recipe)
	saved, err := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.RecipeKind, Key: recipe.WorkType, Document: raw})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"validate", "stage", "activate"} {
		creativeTeamTestAction(t, s, p, saved.Ref, action, 0)
	}
	writer.ProfessionalPrompt += "\n新版本明确与旧配方冻结版本分离。"
	writer.Limits["outputTokenLimit"] = 555
	second := creativeTeamTestPublish(t, s, p, writer, 1, 1)
	latest := get("episode_writer")
	if *latest.DefinitionRef != second.Ref || latest.RecipeRef != nil || *creativeTeamTestResolve(t, s, p).DefinitionRef != first.Ref {
		t.Fatal("standalone professional selected recipe-pinned version or original task lost its pin")
	}
	if err := professionalRuntimeCheck(t, s, p, "episode_writer", "professional.episode_writer", frozen, true); errorCode(err) != "revision_conflict" {
		t.Fatal("old preparation silently admitted new definition", err)
	}
	if err := professionalRuntimeCheck(t, s, p, "episode_writer", "professional.episode_writer", frozen, false); err != nil {
		t.Fatal("publishing replaced original admitted snapshot", err)
	}
	creativeTeamTestAction(t, s, p, saved.Ref, "disable", 1)
	if _, err := professionalRuntimeResolve(t, s, p, "episode_writer", "episode.draft"); errorCode(err) != "conflict" {
		t.Fatal("original short-drama stop was bypassed", err)
	}
	for _, role := range []string{"episode_writer", "prose_editor"} {
		binding := get(role)
		if err := professionalRuntimeCheck(t, s, p, role, "professional."+role, binding, false); err != nil {
			t.Fatal("unrelated short-drama stop disabled standalone professional", role, err)
		}
	}
	creativeTeamTestAction(t, s, p, second.Ref, "disable", 2)
	for _, binding := range []creativeteam.RuntimeBinding{frozen, latest} {
		if err := professionalRuntimeCheck(t, s, p, "episode_writer", "professional.episode_writer", binding, false); errorCode(err) != "conflict" {
			t.Fatal("explicit role stop failed original dispatch gate", err)
		}
	}
	if _, err := professionalRuntimeResolve(t, s, p, "episode_writer", "professional.episode_writer"); errorCode(err) != "conflict" {
		t.Fatal("disabled role prepared new work", err)
	}
	if err := professionalRuntimeCheck(t, s, p, "prose_editor", "professional.prose_editor", independent, false); err != nil {
		t.Fatal("another role stop disabled independent persona", err)
	}
	creativeTeamTestAction(t, s, p, second.Ref, "activate", 3)
	creativeTeamTestAction(t, s, p, first.Ref, "retire", 4)
	if err := professionalRuntimeCheck(t, s, p, "episode_writer", "professional.episode_writer", frozen, false); errorCode(err) != "conflict" {
		t.Fatal("retired original revision executed", err)
	}
	if err := professionalRuntimeCheck(t, s, p, "episode_writer", "professional.episode_writer", latest, false); err != nil {
		t.Fatal("retiring old revision stopped distinct enabled revision", err)
	}
}

func TestProfessionalRuntimePGRejectsUnknownRoleAndMissingRequiredTools(t *testing.T) {
	s, p, _ := fixture(t)
	for _, input := range [][2]string{{"episode_writer", "professional.unknown"}, {"script_reviewer", "professional.episode_writer"}, {"episode_writer", "professional.episode_writer.extra"}} {
		if b, err := professionalRuntimeResolve(t, s, p, input[0], input[1]); errorCode(err) != "conflict" || b.Legacy {
			t.Fatal("unregistered or mismatched task acquired authority", input, b, err)
		}
	}
	d := creativeTeamTestDefinition(t, "episode_writer")
	// Old text drafting remains executable, but does not grant professional
	// submission. Activation of that older capability must not bypass CheckTask.
	d.OperationIDs = []string{"drama.script.revision.read", "drama.script.draft.propose"}
	creativeTeamTestPublish(t, s, p, d, 0, 0)
	if _, err := professionalRuntimeResolve(t, s, p, "episode_writer", "professional.episode_writer"); errorCode(err) != "conflict" {
		t.Fatal("definition lacking exact professional operations executed", err)
	}
	if b := creativeTeamTestResolve(t, s, p); b.Legacy {
		t.Fatal("old drafting definition lost its original execution")
	}
}

func TestProfessionalRuntimePGOriginalSixTasksKeepLegacyDefaults(t *testing.T) {
	s, p, _ := fixture(t)
	for _, input := range [][2]string{{"episode_writer", "episode.draft"}, {"episode_writer", "episode.revise"}, {"script_reviewer", "script.audit"}, {"script_reviewer", "script.recheck"}, {"director", "shot.plan"}, {"director", "shot.revise"}} {
		binding, err := professionalRuntimeResolve(t, s, p, input[0], input[1])
		if err != nil || !binding.Legacy || binding.Definition != nil || binding.Recipe != nil {
			t.Fatal("original task legacy default changed", input, binding, err)
		}
	}
}
