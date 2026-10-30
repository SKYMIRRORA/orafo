package harness

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/drama"
)

func professionalContextPublish(t *testing.T, s *data.Store, p data.Principal, role string) creativeteam.Ref {
	t.Helper()
	d := creativeTeamTestDefinition(role, "固定专业版本，仅根据本次来源提出待审文字建议。岗位="+role)
	task, err := drama.Task("professional." + role)
	if err != nil {
		t.Fatal(err)
	}
	d.OperationIDs = append([]string(nil), task.OperationIDs...)
	d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	return creativeTeamTestPublish(t, s, p, d, 0, 0)
}

func professionalContextSelect(t *testing.T, a *Activities, scope Scope, target, task, memoryBody string, meme data.KnowledgeMeme) (DramaMemoryCommandReceipt, DramaMemoryPreview, DramaKnowledgePreview) {
	t.Helper()
	ctx := context.Background()
	note, err := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, Action: "create", MemoryID: uuid.NewString(), Entry: &DramaMemoryCreateEntry{Kind: "preference", Predicate: "tone", Value: memoryBody, Source: "author", Status: "confirmed"}})
	if err != nil {
		t.Fatal(err)
	}
	memory, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: task, Goal: "tone"})
	if err != nil || !memory.Usable || memory.Selection == nil || len(memory.Selection.Entries) != 1 || memory.Selection.Entries[0].MemoryID != note.MemoryID {
		t.Fatal("exact professional memory selection", memory, err)
	}
	ref, err := data.KnowledgeReferenceForMeme(meme, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	sources, err := a.Repo.DramaKnowledgeSources(ctx, scope, target, task, "tone", "")
	if err != nil || len(sources.Sources) != 1 || sources.Sources[0].Reference != ref {
		t.Fatal("professional knowledge source picker", sources, err)
	}
	knowledge, err := a.Repo.DramaKnowledgePreview(ctx, scope, DramaKnowledgePreviewRequest{ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: task, Goal: "tone", Entries: []data.KnowledgeReference{ref}})
	if err != nil || !knowledge.Usable || len(knowledge.Sources) != 1 {
		t.Fatal("exact professional knowledge selection", knowledge, err)
	}
	restored, err := a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, task, knowledge.Selection.Pin.ID, knowledge.QueryDigest)
	if err != nil || !restored.Usable || restored.Selection.Pin != knowledge.Selection.Pin {
		t.Fatal("original professional preview recovery", restored, err)
	}
	return note, memory, knowledge
}

func professionalContextAssertUsage(t *testing.T, a *Activities, scope Scope, admitted DramaAdmissionReceipt, memoryID string, memoryPin MemoryRetrievalPinV1, knowledgeID string, knowledgePin DramaKnowledgePreviewPin, steps int) {
	t.Helper()
	ctx := context.Background()
	memories, err := a.Repo.DramaMemoryUsage(ctx, scope, admitted.PlanID, admitted.TaskID, admitted.Generation)
	if err != nil || memories.RunID != admitted.RunID || len(memories.Usages) != steps {
		t.Fatal("original professional memory actual-attempt usage", memories, err)
	}
	knowledge, err := a.Repo.DramaKnowledgeUsage(ctx, scope, admitted.PlanID, admitted.TaskID, admitted.Generation)
	if err != nil || knowledge.RunID != admitted.RunID || len(knowledge.Usages) != steps {
		t.Fatal("original professional knowledge actual-attempt usage", knowledge, err)
	}
	for i, used := range memories.Usages {
		if used.Step != i+1 || used.OperationID != fmt.Sprintf("%s-step-%04d", admitted.RunID, i+1) || used.AttemptStatus != "succeeded" || len(used.Pins) != 1 || used.Pins[0].ID != memoryPin.ID || used.Pins[0].Digest != memoryPin.Digest || used.Pins[0].Inherited || len(used.MemoryIDs) != 1 || used.MemoryIDs[0] != memoryID {
			t.Fatal("memory usage inferred from plan or wrong attempt", used)
		}
	}
	for i, used := range knowledge.Usages {
		if used.Step != i+1 || used.OperationID != fmt.Sprintf("%s-step-%04d", admitted.RunID, i+1) || used.AttemptStatus != "succeeded" || len(used.Selections) != 1 || used.Selections[0].Pin != knowledgePin || used.Selections[0].Inherited || len(used.KnowledgeIDs) != 1 || used.KnowledgeIDs[0] != knowledgeID {
			t.Fatal("knowledge usage inferred from plan or wrong attempt", used)
		}
	}
}
