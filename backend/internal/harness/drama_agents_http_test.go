package harness

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/drama"
)

func TestDramaHTTPAllNewRoutesRequireSessionBeforeReadingInput(t *testing.T) {
	s := NewService(nil, nil, nil)
	for _, request := range []struct{ method, path string }{
		{"GET", "/drama-agents/v1/catalog"},
		{"POST", "/drama-agents/v1/plan-proposals/validate"},
		{"POST", "/drama-agents/v1/plans/prepare"},
		{"POST", "/drama-agents/v1/plans"},
		{"GET", "/drama-agents/v1/prepares/command-1"},
		{"GET", "/drama-agents/v1/plans/plan-1"},
		{"POST", "/drama-agents/v1/plans/plan-1/handoffs"},
		{"POST", "/drama-agents/v1/plans/plan-1/reworks/prepare"},
		{"POST", "/drama-agents/v1/plans/plan-1/inputs"},
		{"GET", "/drama-agents/v1/prepare-policy?projectId=invalid"},
		{"GET", "/drama-agents/v1/plans/plan-1/findings"},
		{"GET", "/drama-agents/v1/commands/command-1"},
		{"GET", "/drama-agents/v1/plans/plan-1/candidates/artifact-1"},
		{"POST", "/drama-agents/v1/plans/plan-1/candidates/artifact-1/adopt"},
		{"GET", "/drama-agents/v1/plans/plan-1/candidates/artifact-1/adoptions/command-1"},
		{"GET", "/drama-agents/v1/plans/plan-1/shot-candidates/artifact-1"},
		{"POST", "/drama-agents/v1/plans/plan-1/shot-candidates/artifact-1/adopt"},
		{"GET", "/drama-agents/v1/plans/plan-1/shot-candidates/artifact-1/adoptions/command-1"},
	} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest(request.method, request.path, strings.NewReader("{invalid")))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s status=%d body=%s", request.method, request.path, w.Code, w.Body.String())
		}
	}
}

func TestDramaHTTPAuthenticatedCatalogShowsOnlyImplementedAvailability(t *testing.T) {
	s := NewService(nil, nil, nil)
	s.SetAuthorize(func(*http.Request) (string, string, error) { return "fixture-workspace", "fixture-author", nil })
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/drama-agents/v1/catalog", nil))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	var catalog drama.CatalogSnapshot
	if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	available := 0
	allowed := map[string]bool{"episode.draft": true, "episode.revise": true, "script.audit": true, "script.recheck": true, "shot.plan": true, "shot.revise": true}
	for _, task := range drama.ProfessionalTasks() {
		allowed[task.TaskType] = true
	}
	for _, task := range catalog.Tasks {
		if task.Available {
			available++
			if !allowed[task.TaskType] {
				t.Fatal("unimplemented task advertised as available", task.TaskType)
			}
		}
	}
	if catalog.Profile != drama.Profile || len(catalog.Roles) != 36 || available != len(allowed) {
		t.Fatalf("profile/availability changed: profile=%s roles=%d availableTasks=%d", catalog.Profile, len(catalog.Roles), available)
	}
}

func TestDramaHTTPStrictDecodeDeniesAuthorityDuplicateAndTrailing(t *testing.T) {
	for _, body := range []string{
		`{"projectId":"p","branchId":"b","actorId":"other"}`,
		`{"projectId":"p","projectId":"q"}`,
		`{"projectId":"p"} {"branchId":"b"}`,
		`{"projectId":"p","dispatchApproved":true}`,
	} {
		var input dramaPrepareHTTP
		err := decodeDramaHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(body)), &input)
		if err == nil {
			t.Fatalf("unsafe request accepted: %s", body)
		}
	}
	var input dramaPrepareHTTP
	valid := `{"projectId":"p","branchId":"b","commandId":"c","targetObjectId":"t","expectedObjectRevision":1,"taskType":"episode.draft","goal":"写本集","budget":{"maxSteps":2,"maxOutputTokens":1000,"maxDurationSeconds":60},"limits":{}}`
	if err := decodeDramaHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(valid)), &input); err != nil || input.CommandID != "c" || input.ProjectID != "p" {
		t.Fatalf("flattened DTO rejected: %+v %v", input, err)
	}
	large := `{"goal":"` + strings.Repeat("a", 256<<10) + `"}`
	if err := decodeDramaHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(large)), &input); err == nil {
		t.Fatal("oversized body accepted")
	}
}

func TestDramaHTTPErrorCodesAndOwnRunPrivacy(t *testing.T) {
	w := httptest.NewRecorder()
	writeDramaError(w, &drama.Error{Code: "DRAMA_OPERATION_UNAVAILABLE", Message: "not wired"})
	if w.Code != http.StatusFailedDependency || !strings.Contains(w.Body.String(), "DRAMA_OPERATION_UNAVAILABLE") {
		t.Fatal(w.Code, w.Body.String())
	}
	s := NewService(nil, nil, nil)
	s.SetAuthorize(func(*http.Request) (string, string, error) { return "workspace", "other-author", nil })
	run := Run{Scope: Scope{WorkspaceID: "workspace", ActorID: "original-author"}, ProductionDomain: &ProductionDomainRunV1{Kind: drama.Profile}}
	if s.dramaRunAccess(httptest.NewRequest("GET", "/", nil), run) == nil {
		t.Fatal("teammate gained raw author context")
	}
	s.SetAuthorize(func(*http.Request) (string, string, error) { return "workspace", "original-author", nil })
	if err := s.dramaRunAccess(httptest.NewRequest("GET", "/", nil), run); err == nil {
		t.Fatal("missing authoritative run storage granted access")
	}
}
