package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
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
	for _, field := range []string{"id", "state", "runId", "runIds", "schedulerReportId", "step", "planHash", "diff", "worktreeRef", "changedFiles", "checks", "error", "updatedAt"} {
		if receipt[field] == nil {
			t.Fatal("execution receipt field missing", field)
		}
	}
	for _, field := range []string{"sources", "sourceViews", "plan"} {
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
		Sources:     []data.CouncilExecutionSource{{Path: "web/source.ts", SHA256: "source-hash", Content: "private-frozen-source"}},
		SourceViews: []data.CouncilExecutionSourceView{{Path: "web/private-source-view.ts", StartLine: 5, EndLine: 9}},
		PlanJSON:    json.RawMessage(`{"replacement":"private-frozen-patch"}`), PlanHash: "plan-hash",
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
	for _, secret := range [][]byte{[]byte("private-frozen-source"), []byte("private-frozen-patch"), []byte("web/private-source-view.ts"), []byte(`"sources"`), []byte(`"sourceViews"`), []byte(`"plan"`)} {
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

func TestCouncilHTTPProductTeamExecutionConfigRoundTrip(t *testing.T) {
	api, store := testAPI(t)
	session, err := store.Setup(t.Context(), "council-execution-config-owner", "council-execution-config-password")
	if err != nil {
		t.Fatal(err)
	}
	api.developerUserIDs = map[string]bool{session.Principal.UserID: true}
	api.CouncilSchedulerSupported = true
	api.CouncilObservationAvailable = func() bool { return true }
	api.CouncilExecutionAvailable = func(p data.Principal) bool { return p.WorkspaceID == session.Principal.WorkspaceID }
	cookie := &http.Cookie{Name: "orafo_session", Value: session.Token}
	body := domain.Row{
		"observationVersion": 3, "productTeamTier": "full", "executionEnabled": true,
		"productTeamTools": false, // The server freezes actual admission, never trusts the input flag.
		"enabled":          false, "aiEnabled": false, "dailyHour": 9, "timezone": "Asia/Singapore",
		"maxModelCalls": 50, "maxOutputTokens": 1500, "expectedRevision": 1,
	}
	asRow(t, request(api, "PATCH", "/api/v1/council/config", body, cookie, ""), http.StatusForbidden)
	saved := asRow(t, request(api, "PATCH", "/api/v1/council/config", body, cookie, session.CSRFToken), http.StatusOK)
	if saved["executionEnabled"] != true || saved["productTeamTools"] != true || saved["productTeamTier"] != "full" || saved["maxModelCalls"] != float64(50) || saved["revision"] != float64(2) || saved["aiEnabled"] != false || saved["enabled"] != false {
		t.Fatal("full-team config did not persist the explicit isolated execution opt-in", saved)
	}
	overview := asRow(t, request(api, "GET", "/api/v1/council", nil, cookie, ""), http.StatusOK)
	config := domain.DecodeRow(overview["config"])
	if config["executionEnabled"] != true || config["productTeamTools"] != true || config["maxModelCalls"] != float64(50) || domain.DecodeRow(overview["capabilities"])["automaticFixes"] != true {
		t.Fatal("owner GET did not recover saved developer settings and operator readiness", overview)
	}
	for _, oldBudget := range []int{24, 30} {
		invalid := domain.Row{}
		for key, value := range body {
			invalid[key] = value
		}
		invalid["maxModelCalls"], invalid["expectedRevision"] = oldBudget, 2
		asRow(t, request(api, "PATCH", "/api/v1/council/config", invalid, cookie, session.CSRFToken), http.StatusBadRequest)
	}
	unchanged := domain.DecodeRow(asRow(t, request(api, "GET", "/api/v1/council", nil, cookie, ""), http.StatusOK)["config"])
	if unchanged["maxModelCalls"] != float64(50) || unchanged["revision"] != float64(2) {
		t.Fatal("rejected old budget changed the saved config", unchanged)
	}
	// This fixture never enables the daily schedule or AI, so no model or
	// developer execution can be dispatched while exercising the real API.
	if _, err = store.Pool.Exec(t.Context(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, session.Principal.WorkspaceID, session.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	body["expectedRevision"] = 2
	asRow(t, request(api, "PATCH", "/api/v1/council/config", body, cookie, session.CSRFToken), http.StatusForbidden)
	asRow(t, request(api, "GET", "/api/v1/council", nil, cookie, ""), http.StatusForbidden)
}
