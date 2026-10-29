package harness

import (
	"context"
	"errors"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/drama"
)

func TestDramaKnowledgeRegisteredTextTaskPolicyAndNoPinCompatibility(t *testing.T) {
	enabled := creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 2, MaxCharacters: 4000}
	tasks := []string{"episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan", "shot.revise"}
	for _, definition := range drama.ProfessionalTasks() {
		tasks = append(tasks, definition.TaskType)
	}
	if len(tasks) != 42 {
		t.Fatal("review the exact registered text capability set", len(tasks))
	}
	for _, task := range tasks {
		if err := checkDramaKnowledgeTask(task); err != nil {
			t.Fatal(task, err)
		}
		if policy := DramaKnowledgePolicyForTask(task, enabled); policy != enabled {
			t.Fatal("registered task policy replaced", task, policy)
		}
		if disabled := DramaKnowledgePolicyForTask(task, creativeteam.RetrievalPolicy{Mode: "disabled"}); disabled != (creativeteam.RetrievalPolicy{Mode: "disabled"}) {
			t.Fatal("default disabled policy was implicitly enabled", task, disabled)
		}
		if selections, err := PrepareDramaKnowledgeSelectionTx(context.Background(), nil, Scope{}, "", task, "", nil, nil); err != nil || len(selections) != 0 {
			t.Fatal("no-pin original or professional execution was blocked", task, selections, err)
		}
	}
	for _, task := range []string{"professional.source", "professional.unknown", "professional.director.extra", "professional.director ", "agent_media/v1", "drama.media.image.generate", "unknown"} {
		t.Run(task, func(t *testing.T) {
			if policy := DramaKnowledgePolicyForTask(task, enabled); policy.Mode != "disabled" || policy.MaxEntries != 0 || policy.MaxCharacters != 0 {
				t.Fatal("unregistered or media direct knowledge exposed", policy)
			}
			assertUnsupported := func(err error) {
				t.Helper()
				var re *RuntimeError
				if !errors.As(err, &re) || re.Code != "DRAMA_KNOWLEDGE_TASK_UNSUPPORTED" {
					t.Fatal("direct knowledge did not fail before storage", err)
				}
			}
			r := &Repository{}
			_, err := r.DramaKnowledgeSources(context.Background(), Scope{}, "", task, "")
			assertUnsupported(err)
			_, err = r.DramaKnowledgePreview(context.Background(), Scope{}, DramaKnowledgePreviewRequest{TaskType: task})
			assertUnsupported(err)
			_, err = r.DramaKnowledgePreviewRecord(context.Background(), Scope{}, "", task, "", "")
			assertUnsupported(err)
			_, err = PrepareDramaKnowledgeSelectionTx(context.Background(), nil, Scope{}, "", task, "", &DramaKnowledgePreviewPin{}, nil)
			assertUnsupported(err)
			_, err = loadDramaKnowledgeTextsTx(context.Background(), nil, Scope{}, "", task, "", []DramaKnowledgeSelection{{Inherited: false}}, nil)
			assertUnsupported(err)
			if selections, err := PrepareDramaKnowledgeSelectionTx(context.Background(), nil, Scope{}, "", task, "", nil, nil); err != nil || len(selections) != 0 {
				t.Fatal("no-pin professional execution was blocked", selections, err)
			}
		})
	}
}

func TestDramaKnowledgeInheritedOriginalPinDoesNotRequireDownstreamTaskPolicy(t *testing.T) {
	scope, target, _, record, _ := dramaKnowledgePureFixture(t)
	selection := knowledgeRecordSelection(record, true)
	if err := validateDramaKnowledgeRecord(scope, target, "professional.source_analyst", "different downstream goal", &selection, record, 3, 12000, false); err != nil {
		t.Fatal("inherited original provenance was rejected by direct task policy", err)
	}
}
