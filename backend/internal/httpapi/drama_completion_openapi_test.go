package httpapi

import (
	"encoding/json"
	"testing"

	"orafo/internal/harness"
)

func TestDramaCompletionOpenAPIRecordsAbsenceWithoutInventingSuccess(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	if _, ok := paths["/runtime/drama-agents/v1/plans/{planID}/completion"]; !ok {
		t.Fatal("completion route missing")
	}
	validator := dramaProductionValidator(t, schemas, ref("DramaCompletion"))
	view := harness.DramaCompletion{SchemaVersion: 1, PlanID: "92000000-0000-4000-8000-000000000010", PlanRevision: 2, Coverage: "current_generations", Tasks: []harness.DramaCompletionTask{{TaskID: "92000000-0000-4000-8000-000000000011", Generation: 1, RunID: "92000000-0000-4000-8000-000000000012", TaskType: "episode.revise", TaskState: "queued", Artifacts: []harness.DramaCompletionArtifact{}, Gaps: []string{"run_not_recorded", "artifact_not_recorded"}}}}
	var value map[string]any
	raw, _ := json.Marshal(view)
	_ = json.Unmarshal(raw, &value)
	if err := validator.Validate(value); err != nil {
		t.Fatal(err)
	}
	value["report"] = "private body"
	if err := validator.Validate(value); err == nil {
		t.Fatal("unknown private report accepted")
	}
	delete(value, "report")
	value["coverage"] = "whole_project_approved"
	if err := validator.Validate(value); err == nil {
		t.Fatal("invented whole-project completion accepted")
	}
}
