package httpapi

import (
	"bytes"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
)

func TestCouncilExecutionPublicContract(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	config := schemas["CouncilConfigInput"].(domain.Row)
	properties := config["properties"].(domain.Row)
	if properties["maxModelCalls"].(domain.Row)["maximum"] != 64 {
		t.Fatal("new product-team budget ceiling missing")
	}
	for _, field := range []string{"observationVersion", "productTeamTier", "executionEnabled", "productTeamTools"} {
		if properties[field] == nil {
			t.Fatal("config field missing", field)
		}
	}
	if len(config["allOf"].([]domain.Row)) != 3 {
		t.Fatal("profile, development opt-in and legacy budget constraints missing")
	}
	for _, name := range []string{"CouncilActionExecution", "CouncilExecutionCheck", "CouncilCarryoverAction", "CouncilDevelopmentAction"} {
		if schemas[name].(domain.Row)["additionalProperties"] != false {
			t.Fatal("receipt schema must describe a bounded public projection", name)
		}
	}
	receipt := schemas["CouncilActionExecution"].(domain.Row)["properties"].(domain.Row)
	for _, field := range []string{"id", "state", "runId", "runIds", "schedulerReportId", "step", "planHash", "changedFiles", "checks", "error", "updatedAt"} {
		if receipt[field] == nil {
			t.Fatal("execution receipt field missing", field)
		}
	}
	for _, field := range []string{"sources", "plan"} {
		if receipt[field] != nil {
			t.Fatal("frozen source/patch bytes are not a public receipt", field)
		}
	}
	report := schemas["CouncilReport"].(domain.Row)["properties"].(domain.Row)
	for _, field := range []string{"carryoverActions", "carryoverCaptured", "developmentAction"} {
		if report[field] == nil {
			t.Fatal("cross-day execution contract missing", field)
		}
	}
	action := schemas["CouncilAction"].(domain.Row)["properties"].(domain.Row)
	if action["execution"] == nil || action["executionAttempts"] == nil {
		t.Fatal("original and previous execution attempts must remain separately visible")
	}
}

func TestCouncilPublicExecutionProjectionKeepsFrozenSourcesPrivateAndUnchanged(t *testing.T) {
	receipt := data.CouncilActionExecution{
		ID: "execution-id", State: "failed", RunID: "original-run", RunIDs: []string{"step-run"},
		Sources:  []data.CouncilExecutionSource{{Path: "web/source.ts", SHA256: "source-hash", Content: "private-frozen-source"}},
		PlanJSON: json.RawMessage(`{"replacement":"private-frozen-patch"}`), PlanHash: "plan-hash",
		ChangedFiles: []string{"web/source.ts"}, Checks: []data.CouncilExecutionCheck{{Name: "typecheck", ExitCode: 2, Output: "actual-check-output"}},
		UpdatedAt: "2026-10-21T00:00:00Z",
	}
	action := data.CouncilAction{ID: "original-action", Execution: &receipt, ExecutionAttempts: []data.CouncilActionExecution{receipt}}
	original := data.CouncilReport{
		Actions:          []data.CouncilAction{action},
		CarryoverActions: []data.CouncilCarryoverAction{{ReportID: "original-report", Day: "2026-10-20", Action: action}},
		RepairReviews:    []data.CouncilRepairReview{{PreviousActions: []data.CouncilAction{action}}},
	}
	before, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	public := original
	(&Server{}).decorateCouncilReport(&public, data.CouncilConfig{})
	raw, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range [][]byte{[]byte("private-frozen-source"), []byte("private-frozen-patch"), []byte(`"sources"`), []byte(`"plan"`)} {
		if bytes.Contains(raw, secret) {
			t.Fatalf("private execution material leaked in public response: %s", secret)
		}
	}
	if !bytes.Contains(raw, []byte("actual-check-output")) || !bytes.Contains(raw, []byte("original-run")) || !bytes.Contains(raw, []byte("plan-hash")) {
		t.Fatal("public projection lost actual receipt or original identity")
	}
	// Simulate later presentation transformations: none may alter the stored
	// journal's pointers or array backing stores.
	public.Actions[0].Execution.Checks[0].Output = "presentation-only"
	public.Actions[0].Execution.ChangedFiles[0] = "presentation-only"
	public.Actions[0].Execution.RunIDs[0] = "presentation-only"
	public.Actions[0].ExecutionAttempts[0].Checks[0].Output = "presentation-only"
	public.CarryoverActions[0].Action.Execution.Checks[0].Output = "presentation-only"
	public.RepairReviews[0].PreviousActions[0].ExecutionAttempts[0].Checks[0].Output = "presentation-only"
	after, err := json.Marshal(original)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("public projection mutated the original persisted execution journal", err)
	}
}
