package data

import (
	"context"
	"testing"

	"orafo/internal/creativeteam"
)

func mediaRuntimeResolve(t *testing.T, s *Store, p Principal, persona, modality string, frozen *creativeteam.RuntimeBinding, admission bool) (creativeteam.RuntimeBinding, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	op, _ := creativeteam.MediaOperationFor(persona, modality)
	if frozen == nil {
		return ResolveAgentMediaDefinitionTx(ctx, tx, p.WorkspaceID, persona, op)
	}
	if admission {
		return *frozen, VerifyAgentMediaDefinitionTx(ctx, tx, p.WorkspaceID, persona, op, *frozen)
	}
	return *frozen, CheckCreativeTeamRuntimeEnabledTx(ctx, tx, p.WorkspaceID, persona, *frozen)
}

func TestAgentMediaPGExplicitDefinitionAndFrozenControl(t *testing.T) {
	s, p, _ := fixture(t)
	for _, c := range []struct{ persona, modality string }{{"art", "image"}, {"sound", "speech"}, {"shot_execution", "video"}} {
		t.Run(c.modality, func(t *testing.T) {
			if b, err := mediaRuntimeResolve(t, s, p, c.persona, c.modality, nil, false); errorCode(err) != "conflict" || b.Legacy {
				t.Fatal("missing media definition gained legacy authority", b, err)
			}
			d := creativeTeamTestDefinition(t, c.persona)
			first := creativeTeamTestPublish(t, s, p, d, 0, 0)
			if _, err := mediaRuntimeResolve(t, s, p, c.persona, c.modality, nil, false); errorCode(err) != "conflict" {
				t.Fatal("old text revision gained media authority", err)
			}
			op, _ := creativeteam.MediaOperationFor(c.persona, c.modality)
			d.OperationIDs = append(d.OperationIDs, op)
			d.MediaLimits = &creativeteam.MediaLimits{MaxDurationSeconds: 60}
			switch c.modality {
			case "image":
				d.MediaLimits.MaxImages = 1
			case "speech":
				d.MediaLimits.MaxSpeechCharacters = 120
			case "video":
				d.MediaLimits.MaxVideoSeconds = 6
			}
			second := creativeTeamTestPublish(t, s, p, d, first.Ref.Revision, 1)
			binding, err := mediaRuntimeResolve(t, s, p, c.persona, c.modality, nil, false)
			if err != nil || binding.Legacy || binding.RecipeRef != nil || binding.DefinitionRef == nil || *binding.DefinitionRef != second.Ref || binding.Definition.MediaLimits == nil {
				t.Fatal("media did not bind exact explicit definition", binding, err)
			}
			if _, err = mediaRuntimeResolve(t, s, p, c.persona, c.modality, &binding, true); err != nil {
				t.Fatal(err)
			}
			d.ProfessionalPrompt += "\n下个修订不得替换原任务的固定版本。"
			third := creativeTeamTestPublish(t, s, p, d, second.Ref.Revision, 2)
			if _, err = mediaRuntimeResolve(t, s, p, c.persona, c.modality, &binding, true); errorCode(err) != "revision_conflict" {
				t.Fatal("changed definition admitted old prepare", err)
			}
			if _, err = mediaRuntimeResolve(t, s, p, c.persona, c.modality, &binding, false); err != nil {
				t.Fatal("new publication invalidated an already admitted frozen definition", err)
			}
			creativeTeamTestAction(t, s, p, third.Ref, "disable", 3)
			if _, err = mediaRuntimeResolve(t, s, p, c.persona, c.modality, &binding, false); errorCode(err) != "conflict" {
				t.Fatal("explicit stop did not fence original binding", err)
			}
		})
	}
	var runs, attempts int
	if err := s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &attempts); err != nil || runs != 0 || attempts != 0 {
		t.Fatal("control created provider work", runs, attempts, err)
	}
}
