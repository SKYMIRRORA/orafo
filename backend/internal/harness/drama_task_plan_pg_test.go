package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
)

func TestDramaTaskPlanPGReadOnlyValidationAndOriginalTaskConsumption(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("林青把信放在桌上。她看见封口破损，手停了一下。")
	scope := Scope{WorkspaceID: principal.WorkspaceID, ActorID: principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("unexpected provider request")
			http.Error(w, "bad", 400)
			return
		}
		kind, digest := "", ""
		for _, m := range request.Messages {
			var contract map[string]any
			if m.Role == "user" && json.Unmarshal([]byte(m.Content), &contract) == nil {
				if k, ok := contract["taskType"].(string); ok {
					kind = k
					digest, _ = contract["inputDigest"].(string)
					break
				}
			}
		}
		n := calls.Add(1)
		if kind != "episode.draft" {
			t.Error("plan caused unrequested task", kind)
			http.Error(w, "bad", 400)
			return
		}
		switch n {
		case 1:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("plan-read", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"})}, "")
		case 2:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("plan-propose", "drama_script_draft_propose", map[string]any{"expectedInputDigest": digest, "payload": dramaE2EDraftPayload()})}, "")
		case 3:
			canvasMockReply(w, n, nil, dramaE2ERoleResult(kind, digest, dramaE2EDraftPayload()))
		default:
			t.Error("additional model call", n)
			http.Error(w, "bad", 500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "plan-loopback-fixture", APIKey: "local-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	proposal := dramaPlanTestProposal()
	proposal.ProjectID = project.ID
	proposal.BranchID = project.BranchID
	proposal.TargetObjectID = target
	counts := func() string {
		var c string
		err := a.Repo.Pool.QueryRow(ctx, `SELECT json_build_array((SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM drama_agent_commands),(SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_tasks),(SELECT count(*) FROM production_outbox),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts))::text`).Scan(&c)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	before := counts()
	svc := NewService(a.Repo.Pool, nil, a.Gateway)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, scope.ActorID, nil })
	svc.SetProjectAccess(a.Authorize)
	w := httptest.NewRecorder()
	svc.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/drama-agents/v1/plan-proposals/validate", strings.NewReader(string(marshal(proposal)))))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var report DramaTaskPlanReport
	if err = json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Steps[0].Status != "ready" || report.Steps[1].Status != "waiting_dependency" || report.Steps[0].Policy == nil || report.ConfigurationID != configuration || counts() != before || calls.Load() != 0 {
		t.Fatal("validation created work or wrong availability", report, counts(), before)
	}
	again, err := a.Repo.ValidateDramaTaskPlan(ctx, scope, proposal, configuration)
	if err != nil || again.ValidationDigest != report.ValidationDigest {
		t.Fatal("unstable read-only report", again, err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET properties=properties || '{"unhashable":9007199254740992}'::jsonb WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.ValidateDramaTaskPlan(ctx, scope, proposal, configuration); err == nil || !strings.Contains(err.Error(), "DRAMA_PLAN_SOURCE_UNSUPPORTED") || counts() != before {
		t.Fatal("unhashable source bypassed original source identity", err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET properties=properties - 'unhashable' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	foreign := scope
	foreign.ActorID = uuid.NewString()
	if _, err = a.Repo.ValidateDramaTaskPlan(ctx, foreign, proposal, configuration); err == nil || counts() != before {
		t.Fatal("foreign actor validated author-private proposal", err)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal = proposal.Steps[0].Goal
	in.ExpectedPolicyDigest = report.Steps[0].Policy.PolicyDigest
	in.PlanSelection = &DramaTaskPlanSelection{Proposal: proposal, SelectedLocalID: "draft", ValidationDigest: report.ValidationDigest}
	wrong := in
	wrong.Goal += " changed"
	if _, err = a.Repo.PrepareDrama(ctx, scope, wrong, configuration); err == nil || counts() != before {
		t.Fatal("mismatched selection wrote prepare", err)
	}
	prepareHTTP := httptest.NewRecorder()
	svc.Handler().ServeHTTP(prepareHTTP, httptest.NewRequest("POST", "/drama-agents/v1/plans/prepare", strings.NewReader(string(marshal(dramaPrepareHTTP{ProjectID: scope.ProjectID, BranchID: scope.BranchID, DramaPrepareRequest: in})))))
	if prepareHTTP.Code != 200 {
		t.Fatal("original prepare HTTP rejected validated selection", prepareHTTP.Code, prepareHTTP.Body.String())
	}
	var public DramaPreparedPublic
	if err = json.Unmarshal(prepareHTTP.Body.Bytes(), &public); err != nil || public.Request.PlanSelection == nil || !dramaJSONEqual(marshal(public.Request.PlanSelection), marshal(in.PlanSelection)) {
		t.Fatal("public original receipt lost full selection", err, prepareHTTP.Body.String())
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil || prepared.PlanOrigin == nil {
		t.Fatal("actual selection not consumed", prepared, err)
	}
	if _, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, strings.Repeat("b", 64)); err == nil {
		t.Fatal("changed configuration admitted")
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET revision=2 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	recovered, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil || recovered.InputDigest != prepared.InputDigest {
		t.Fatal("original prepare identity lost", err)
	}
	if _, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, configuration); err == nil {
		t.Fatal("stale source admitted")
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET revision=1 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
	beforeAdmitReplay := counts()
	if _, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, configuration); err == nil || !strings.Contains(err.Error(), "DRAMA_PLAN_ADMISSION_CONFLICT") || !strings.Contains(err.Error(), admitted.PlanID) || counts() != beforeAdmitReplay {
		t.Fatal("original prepare consumed under new identity", err)
	}
	replayed, err := a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: admitted.CommandID, PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, configuration)
	if err != nil || replayed != admitted || counts() != beforeAdmitReplay {
		t.Fatal("original admitted identity lost", replayed, err)
	}
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, err)
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 3; step++ {
		result, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
		want := "continue"
		if step == 3 {
			want = "completed"
		}
		if e != nil || result.Outcome != want {
			t.Fatal(step, result, e)
		}
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, tick.Dispatch[0]); err != nil {
		t.Fatal(err)
	}
	plan, err := a.Repo.Production(ctx, admitted.PlanID)
	if err != nil || len(plan.Artifacts) != 1 {
		t.Fatal(plan, err)
	}
	proposal.PlanID = plan.ID
	proposal.ExpectedPlanRevision = plan.Revision
	missing, err := a.Repo.ValidateDramaTaskPlan(ctx, scope, proposal, configuration)
	if err != nil || missing.Steps[0].Status != "needs_input" {
		t.Fatal("original task was redispatchable", missing, err)
	}
	proposal.Steps[0].OutputRef = &DramaTaskPlanOutputRef{TaskID: admitted.TaskID, Generation: 1, ArtifactID: plan.Artifacts[0].ID}
	producerRef := creativeTeamTestPublish(t, store, principal, creativeTeamTestDefinition("episode_writer", "只禁新写作，保留已完成候选"), 0, 0)
	if _, err = store.ActCreativeTeamDocument(ctx, principal, creativeteam.DefinitionKind, "episode_writer", creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: producerRef.Revision, Digest: producerRef.Digest, ExpectedActivationRevision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.DramaPreparePolicy(ctx, scope, target, "episode.draft"); err == nil {
		t.Fatal("producer stop fixture did not actually stop new writes")
	}
	before = counts()
	report, err = a.Repo.ValidateDramaTaskPlan(ctx, scope, proposal, configuration)
	if err != nil || report.Steps[0].Status != "completed" || report.Steps[1].Status != "ready" || report.Steps[1].CandidateArtifactID != plan.Artifacts[0].ID || report.IntentDigest != prepared.PlanOrigin.IntentDigest || counts() != before || calls.Load() != 3 {
		t.Fatal("real output failed to unlock only review preparation", report, err)
	}
	for _, mutate := range []func(*DramaTaskPlanProposal){func(p *DramaTaskPlanProposal) { p.Steps[0].Goal += "forged" }, func(p *DramaTaskPlanProposal) { p.Steps[0].OutputRef.Generation = 2 }, func(p *DramaTaskPlanProposal) { p.Steps[0].OutputRef.ArtifactID = uuid.NewString() }} {
		var forged DramaTaskPlanProposal
		json.Unmarshal(marshal(proposal), &forged)
		mutate(&forged)
		if _, err = a.Repo.ValidateDramaTaskPlan(ctx, scope, forged, configuration); err == nil || counts() != before {
			t.Fatal("forged completion accepted", err)
		}
	}
	review := dramaE2EPrepare(target, "script.audit")
	review.Goal = proposal.Steps[1].Goal
	review.PlanID = plan.ID
	review.ExpectedPlanRevision = plan.Revision
	review.CandidateArtifactID = plan.Artifacts[0].ID
	review.ExpectedPolicyDigest = report.Steps[1].Policy.PolicyDigest
	review.PlanSelection = &DramaTaskPlanSelection{Proposal: proposal, SelectedLocalID: "review", ValidationDigest: report.ValidationDigest}
	reviewPrepared, err := a.Repo.PrepareDrama(ctx, scope, review, configuration)
	if err != nil || reviewPrepared.PlanOrigin == nil || reviewPrepared.PlanOrigin.LocalID != "review" {
		t.Fatal("review did not consume exact candidate and selection", reviewPrepared, err)
	}
	reviewer := dramaE2EAdmit(t, a, scope, reviewPrepared, configuration)
	tick, err = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 0 || calls.Load() != 3 {
		t.Fatal("plan selection bypassed original handoff", tick, reviewer, err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET content='same revision source mutation' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	proposal.ExpectedPlanRevision++
	if _, err = a.Repo.ValidateDramaTaskPlan(ctx, scope, proposal, configuration); err == nil {
		t.Fatal("stale upstream content accepted")
	}
}
