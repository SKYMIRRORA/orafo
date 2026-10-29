package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDramaCompletionDoesNotUpgradeExecutionOrAcceptance(t *testing.T) {
	success := "succeeded"
	task := DramaCompletionTask{TaskType: "episode.revise", RunState: &success, Artifacts: []DramaCompletionArtifact{{ContractPassed: true, Consumers: []DramaCompletionConsumer{{Kind: "context_accepted"}}, Adoptions: []DramaCompletionAdoption{{State: "pending"}}}}}
	gaps := strings.Join(dramaCompletionGaps(task), ",")
	for _, want := range []string{"independent_review_not_recorded", "adoption_not_recorded", "downstream_read_not_recorded"} {
		if !strings.Contains(gaps, want) {
			t.Fatal("execution/acceptance silently promoted", gaps)
		}
	}
	task.RunState = nil
	if !strings.Contains(strings.Join(dramaCompletionGaps(task), ","), "run_not_recorded") {
		t.Fatal("missing run represented as success")
	}
	task.RunState = &success
	task.Artifacts[0].Reviews = []DramaCompletionReview{{ContractPassed: false}}
	task.Artifacts[0].Adoptions = []DramaCompletionAdoption{{State: "applied"}}
	task.Artifacts[0].Consumers = []DramaCompletionConsumer{{Kind: "read"}}
	gaps = strings.Join(dramaCompletionGaps(task), ",")
	for _, want := range []string{"review_run_not_succeeded", "review_contract_not_passed", "review_eligibility_not_checked"} {
		if !strings.Contains(gaps, want) {
			t.Fatal("incomplete review erased gap", gaps)
		}
	}
	task.TaskType = "script.audit"
	task.Artifacts[0].Reviews = nil
	task.Artifacts[0].Adoptions = nil
	task.Artifacts[0].Consumers = nil
	if got := strings.Join(dramaCompletionGaps(task), ","); strings.Contains(got, "adoption_not_recorded") || strings.Contains(got, "independent_review_not_recorded") {
		t.Fatal("review report asked to adopt/review itself", got)
	}
}

func TestDramaCompletionPGHTTPReadOnlyOriginalEvidenceAndAccess(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("private-completion-marker 原正文不可进入完成摘要。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	writer := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	actor := scope.ActorID
	svc := NewService(a.Repo.Pool, nil, nil)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, actor, nil })
	svc.SetProjectAccess(a.Authorize)
	read := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/drama-agents/v1/plans/"+writer.PlanID+"/completion", nil))
		return w
	}
	stamp := func() string {
		var value string
		err := a.Repo.Pool.QueryRow(ctx, `SELECT json_build_array((SELECT md5(COALESCE(jsonb_agg(to_jsonb(t) ORDER BY id)::text,'')) FROM runtime_runs t),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_events),(SELECT count(*) FROM production_artifacts),(SELECT count(*) FROM drama_agent_commands),(SELECT count(*) FROM production_outbox),(SELECT count(*) FROM commands),(SELECT count(*) FROM drama_script_adoptions),(SELECT count(*) FROM drama_director_adoptions))::text`).Scan(&value)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := stamp()
	w := read()
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var pending DramaCompletion
	if err := json.Unmarshal(w.Body.Bytes(), &pending); err != nil {
		t.Fatal(err)
	}
	if len(pending.Tasks) != 1 || len(pending.Tasks[0].Artifacts) != 0 || !strings.Contains(strings.Join(pending.Tasks[0].Gaps, ","), "artifact_not_recorded") || stamp() != before {
		t.Fatal("read created work or invented artifact", w.Body.String())
	}
	artifact, _ := dramaMaterializeSeedReport(t, a, writer, dramaE2EDraftPayload())
	before = stamp()
	w = read()
	var delivered DramaCompletion
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &delivered) != nil || len(delivered.Tasks[0].Artifacts) != 1 || delivered.Tasks[0].Artifacts[0].ArtifactID != artifact.ID || delivered.Tasks[0].RunState == nil || *delivered.Tasks[0].RunState != "succeeded" {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(delivered.Tasks[0].Artifacts[0].Adoptions) != 0 || len(delivered.Tasks[0].Artifacts[0].Consumers) != 0 || strings.Contains(w.Body.String(), "private-completion-marker") || strings.Contains(w.Body.String(), "payload") || stamp() != before {
		t.Fatal("success became adoption/read or leaked/wrote original content", w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private evidence cacheable")
	}
	checks := 0
	svc.SetProjectAccess(func(c context.Context, workspace, actor, project string) error {
		checks++
		if checks == 2 {
			if _, err := a.Repo.Pool.Exec(c, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, workspace, actor); err != nil {
				return err
			}
		}
		return a.Authorize(c, workspace, actor, project)
	})
	if w = read(); w.Code == 200 || strings.Contains(w.Body.String(), `"tasks"`) {
		t.Fatal("snapshot evidence leaked after fresh revocation", w.Code, w.Body.String(), checks)
	}
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); err != nil {
		t.Fatal(err)
	}
	svc.SetProjectAccess(a.Authorize)
	// Same-workspace member is deliberately not the original author.
	other := uuid.NewString()
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'completion-other','fixture-only')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), scope.WorkspaceID, other); err != nil {
		t.Fatal(err)
	}
	actor = other
	if w = read(); w.Code != 404 {
		t.Fatal("same-workspace author-private metadata leaked", w.Code, w.Body.String())
	}
	actor = scope.ActorID
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, actor); err != nil {
		t.Fatal(err)
	}
	if w = read(); w.Code == 200 {
		t.Fatal("revoked authoring role retained evidence access", w.Body.String())
	}
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, actor); err != nil {
		t.Fatal(err)
	}
	// Historical restricted professional bindings must not become public metadata.
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET task_type='professional.art_director' WHERE task_id=$1`, writer.TaskID); err != nil {
		t.Fatal(err)
	}
	if w = read(); w.Code != 403 || !strings.Contains(w.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") {
		t.Fatal("professional gate bypassed", w.Code, w.Body.String())
	}
}
