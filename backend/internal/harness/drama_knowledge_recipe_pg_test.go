package harness

import (
	"context"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestDramaKnowledgeRecipePGFixedSlotCapsDirectPinsAndStoppedHistory(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("Original source remains unchanged.")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	var recipe creativeteam.Recipe
	for _, candidate := range creativeteam.Catalog().RecipeTemplates {
		if candidate.WorkType == "novel" {
			recipe = candidate
		}
	}
	for i := range recipe.Slots {
		role := recipe.Slots[i].PersonaID
		d := creativeTeamTestDefinition(role, "Use only this frozen slot definition.")
		if role == "head_writer" {
			d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 1, MaxCharacters: 12000}
			d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 1, MaxCharacters: 8000}
		}
		recipe.Slots[i].DefinitionRef = creativeTeamTestPublish(t, s, p, d, 0, 0)
	}
	ref := recipeRuntimePublish(t, s, p, recipe, 0, 0)
	selected := &creativeteam.RuntimeSelection{RecipeRef: ref, SlotID: recipe.Slots[0].SlotID}
	taskType := "professional.head_writer"
	// The active standalone definition closes knowledge, while the explicitly
	// selected recipe still permits its fixed v1 policy.
	creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("head_writer", "Standalone v2 closes knowledge."), 1, 1)
	m := dramaKnowledgeGrant(t, s, p)
	entry, err := data.KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	page, err := a.Repo.DramaKnowledgeSources(ctx, scope, target, taskType, "", "", selected)
	if err != nil || page.Caps.MaxEntries != 1 || len(page.Sources) != 1 {
		t.Fatal("recipe used current standalone retrieval policy", page, err)
	}
	if _, err = a.Repo.DramaKnowledgeSources(ctx, scope, target, taskType, "", ""); err == nil {
		t.Fatal("omitted selection inherited recipe knowledge permission")
	}
	// A selected slot's memory policy also stays v1 when the current standalone
	// definition has closed retrieval. The original memory batch remains role
	// agnostic and keeps its existing retrieval identity contract.
	memory := memoryTestCreate(t, a.Repo, scope, "tone", "Use visible actions for the original source", nil)
	memoryRequest := DramaMemoryPreviewRequest{TeamRecipeSelection: selected, ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: taskType, Goal: "tone"}
	memoryPreview, err := a.Repo.DramaMemoryPreview(ctx, scope, memoryRequest)
	if err != nil || !memoryPreview.Usable || memoryPreview.Selection == nil || len(memoryPreview.Selection.Entries) != 1 || memoryPreview.Selection.Entries[0].MemoryID != memory.ID || memoryPreview.Retrieval.Request.MaxEntries != 1 {
		t.Fatal("recipe used current standalone memory policy", memoryPreview, err)
	}
	if _, err = a.Repo.DramaMemoryPreviewRecord(ctx, scope, target, taskType, memoryRequest.ID, memoryPreview.QueryDigest, selected); err != nil {
		t.Fatal("original selected memory batch did not recover", err)
	}
	memoryRequest.TeamRecipeSelection, memoryRequest.ID = nil, domain.ID()
	if _, err = a.Repo.DramaMemoryPreview(ctx, scope, memoryRequest); err == nil {
		t.Fatal("omitted selection inherited recipe memory policy")
	}
	request := DramaKnowledgePreviewRequest{TeamRecipeSelection: selected, ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: taskType, Goal: "Use this original source", Entries: []data.KnowledgeReference{entry}}
	preview, err := a.Repo.DramaKnowledgePreview(ctx, scope, request)
	if err != nil || !preview.Usable {
		t.Fatal(preview, err)
	}
	// Equal caps do not make a standalone definition the same original recipe.
	d := creativeTeamTestDefinition("head_writer", "Standalone v3 also permits explicit knowledge.")
	d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 1, MaxCharacters: 12000}
	creativeTeamTestPublish(t, s, p, d, 2, 2)
	in := dramaE2EPrepare(target, taskType)
	in.Goal = request.Goal
	in.KnowledgePreview = &preview.Selection.Pin
	if _, err = a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration); err == nil {
		t.Fatal("recipe preview silently rebound to equal-cap standalone definition")
	}
	in.TeamRecipeSelection = selected
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	usage, err := a.Repo.DramaKnowledgeUsage(ctx, scope, admitted.PlanID, admitted.TaskID, admitted.Generation)
	if err != nil || len(usage.Previews) != 1 || usage.Previews[0].TeamRecipeSelection == nil || *usage.Previews[0].TeamRecipeSelection != *selected {
		t.Fatal("original usage lost recipe provenance", usage, err)
	}
	// Exercise the real producer-binding lookup used by inherited previews. The
	// recipient's role/slot cannot become the preview's original provenance.
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	record, err := readDramaKnowledgeRecordTx(ctx, tx, scope, request.ID)
	if err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	origin, err := dramaKnowledgeRecipeOriginTx(ctx, tx, scope, record, DramaTaskBinding{TaskType: "professional.script_reviewer", CreativeTeam: &creativeteam.RuntimeBinding{RecipeRef: &ref, SlotID: "reviewer"}})
	if err != nil || origin == nil || *origin != *selected {
		tx.Rollback(ctx)
		t.Fatal("inherited preview took recipient slot", origin, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ActCreativeTeamDocument(ctx, p, creativeteam.RecipeKind, ref.ID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
		t.Fatal(err)
	}
	history, err := a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, taskType, request.ID, preview.QueryDigest, selected)
	if err != nil || history.Usable || len(history.Sources) != 0 || history.Selection.Pin != preview.Selection.Pin || len(history.BlockingCodes) != 1 || history.BlockingCodes[0] != "TEAM_RECIPE_UNAVAILABLE" {
		t.Fatal("stopped history became new or inaccessible source", history, err)
	}
	if _, err = a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, taskType, request.ID, preview.QueryDigest); err == nil {
		t.Fatal("historical preview lost its original explicit selection")
	}
}
