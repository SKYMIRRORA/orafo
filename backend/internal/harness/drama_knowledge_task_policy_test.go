package harness

import (
	"context"
	"errors"
	"testing"

	"orafo/internal/creativeteam"
)

func TestDramaKnowledgeOriginalSixTaskPolicyAndProfessionalNoPinCompatibility(t *testing.T) {
	enabled := creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 2, MaxCharacters: 4000}
	for _, task := range []string{"episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan", "shot.revise"} {
		if err := checkDramaKnowledgeTask(task); err != nil {
			t.Fatal(task, err)
		}
		if policy := DramaKnowledgePolicyForTask(task, enabled); policy != enabled {
			t.Fatal("original task policy replaced", task, policy)
		}
	}
	for _, task := range []string{"professional.source_analyst", "professional.episode_writer", "professional.director", "professional.source", "unknown"} {
		t.Run(task, func(t *testing.T) {
			if policy := DramaKnowledgePolicyForTask(task, enabled); policy.Mode != "disabled" || policy.MaxEntries != 0 || policy.MaxCharacters != 0 {
				t.Fatal("professional direct knowledge exposed", policy)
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
