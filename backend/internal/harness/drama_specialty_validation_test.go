package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func TestDramaSpecialtyCompletionKeepsIndependentReviewGap(t *testing.T) {
	state := "succeeded"
	for _, task := range drama.SpecialtyTasks() {
		v := DramaCompletionTask{TaskType: task.TaskType, RunState: &state, Artifacts: []DramaCompletionArtifact{{ContractPassed: true}}}
		if got := strings.Join(dramaCompletionGaps(v), ","); got != "specialty_independent_review_not_recorded" {
			t.Fatal(task.TaskType, got)
		}
	}
	if got := strings.Join(dramaCompletionGaps(DramaCompletionTask{TaskType: "professional.continuity", RunState: &state, Artifacts: []DramaCompletionArtifact{{ContractPassed: true}}}), ","); got != "" {
		t.Fatal("changed historical generic completion", got)
	}
}

func TestDramaSpecialtyDeliveryCannotUpgradeCoverageOrFormalReview(t *testing.T) {
	id, asset, requirement := domain.ID(), domain.ID(), domain.ID()
	v := data.SpecialtyDeliveryEvidence{DeliveryRevisionID: id, Files: []domain.DeliveryFile{{RequirementID: requirement, Kind: "cover", AssetID: asset, SHA256: strings.Repeat("a", 64), Size: 7}}, SourceCoverage: domain.DeliveryUseCoverage{Complete: false}, Review: data.SpecialtyDeliveryReview{Status: "open", ApprovalState: "not_approved"}}
	b := DramaTaskBinding{TaskType: "delivery.spec.compile", Specialty: &DramaSpecialtyContext{}, Resources: []DramaFrozenResource{{Data: marshal(dramaSpecialtySource{DataJSON: string(marshal(v))})}}}
	payload := map[string]any{"deliveryRevisionId": id, "sourceCoverageComplete": false, "approvalState": "not_approved", "manifestEntries": []any{map[string]any{"requirementId": requirement, "kind": "cover", "assetId": asset, "sha256": strings.Repeat("a", 64), "size": 7}}}
	check := func() error { raw, _ := json.Marshal(payload); return validateDramaSpecialtyPayloadSource(b, raw) }
	if err := check(); err != nil {
		t.Fatal(err)
	}
	payload["sourceCoverageComplete"] = true
	if check() == nil {
		t.Fatal("model upgraded partial scope notes to complete coverage")
	}
	payload["sourceCoverageComplete"] = false
	for _, claim := range []string{"recorded_approved", "not_checked", "invented"} {
		payload["approvalState"] = claim
		if check() == nil {
			t.Fatal("model changed original formal-review state", claim)
		}
	}
}
