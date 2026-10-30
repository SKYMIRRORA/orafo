package drama

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Documented remaining classic first-batch stubs (DR-01). Keep in sync with
// docs/ops/drama-first-batch-remaining-stubs.md. Do not invent Available=true.
var documentedFirstBatchStubs = []string{
	"producer.plan", "producer.detail.resolve", "producer.rework.plan", "producer.stop.review",
	"topic.propose", "topic.revise",
	"source.extract", "source.resolve_conflict",
	"story.outline", "story.revise",
	"scene.blocking", "scene.coverage",
	"art.asset_design", "art.asset_compare", "art.repair_plan",
	"continuity.plan_audit", "continuity.take_observation", "continuity.join_audit", "continuity.change_impact",
	"shot_execution.request_compile", "shot_execution.candidate_return", "shot_execution.original_reconcile",
	"sound.dialogue_plan", "sound.audio_review", "sound.mix_plan",
	"edit_delivery.previz", "edit_delivery.cut_patch", "edit_delivery.conform_delivery",
	"final_qc.evidence_review", "final_qc.regression_review",
	"release.channel_package",
}

func TestFirstBatchRemainingStubsDocumented(t *testing.T) {
	full := Catalog()
	ext := ExternalCatalog()
	extTypes := map[string]bool{}
	for _, task := range ext.Tasks {
		extTypes[task.TaskType] = true
	}
	unavailable := map[string]string{}
	for _, task := range full.Tasks {
		if !task.Available {
			unavailable[task.TaskType] = task.AvailabilityReason
		}
	}
	for _, stub := range documentedFirstBatchStubs {
		reason, ok := unavailable[stub]
		if !ok {
			t.Fatalf("documented stub %s is no longer unavailable; update docs/ops/drama-first-batch-remaining-stubs.md before marking Available", stub)
		}
		if reason != "first_batch_not_implemented" && !strings.Contains(reason, "first_batch") {
			t.Logf("stub %s reason=%s", stub, reason)
		}
		if extTypes[stub] {
			t.Fatalf("stub %s must not appear in ExternalCatalog", stub)
		}
	}
	doc := filepath.Join("..", "..", "..", "docs", "ops", "drama-first-batch-remaining-stubs.md")
	raw, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, stub := range documentedFirstBatchStubs {
		if !strings.Contains(body, stub) {
			t.Fatalf("ops stub doc missing %s", stub)
		}
	}
}
func TestDocumentedFirstBatchStubCountStable(t *testing.T) {
	// Lock the documented stub set size so silent stub drops (claiming Available) fail CI.
	if len(documentedFirstBatchStubs) < 30 {
		t.Fatalf("documented first-batch stubs unexpectedly shrunk to %d; update docs intentionally", len(documentedFirstBatchStubs))
	}
	ext := ExternalCatalog()
	for _, task := range ext.Tasks {
		for _, stub := range documentedFirstBatchStubs {
			if task.TaskType == stub {
				t.Fatalf("ExternalCatalog leaked documented stub %s", stub)
			}
		}
	}
}
