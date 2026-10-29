package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

// A finite plan must be able to reach the same director preparation that the
// dedicated panel offers. Merely having shot.plan in a select is insufficient.
func TestDramaTaskPlanDirectorPGActualSourceAndOriginalPreparation(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "director-plan-never-sent", APIKey: "local-trap", AllowHTTP: true}, Client: &http.Client{Transport: directorSourceTrapTransport{calls: &calls}}}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	blocks, scenes := directorSourceTestBlocks()
	target, _, revision := directorSourceTestEntity(t, store, principal, project, "script", blocks, scenes)
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	proposal := DramaTaskPlanProposal{SchemaVersion: 1, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, ExpectedObjectRevision: revision, Goal: "从当前原稿规划场面与镜头", Steps: []DramaTaskPlanStep{{LocalID: "director", TaskType: "shot.plan", Goal: "保原对白规划场面和镜头覆盖", DependsOn: []string{}}}}
	before := directorSourceTestCounts(t, a)
	svc := NewService(a.Repo.Pool, nil, a.Gateway)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, scope.ActorID, nil })
	svc.SetProjectAccess(a.Authorize)
	response := httptest.NewRecorder()
	svc.Handler().ServeHTTP(response, httptest.NewRequest("POST", "/drama-agents/v1/plan-proposals/validate", strings.NewReader(string(marshal(proposal)))))
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	report, err := a.Repo.ValidateDramaTaskPlan(ctx, scope, proposal, configuration)
	if err != nil || len(report.Steps) != 1 || report.Steps[0].Status != "ready" || report.Steps[0].Policy == nil {
		t.Fatal("valid director source not selectable", report, err)
	}
	if directorSourceTestCounts(t, a) != before || calls.Load() != 0 {
		t.Fatal("validation wrote or dispatched")
	}
	in := dramaE2EPrepare(target, "shot.plan")
	in.ExpectedObjectRevision, in.Goal = revision, proposal.Steps[0].Goal
	in.ExpectedPolicyDigest = report.Steps[0].Policy.PolicyDigest
	in.PlanSelection = &DramaTaskPlanSelection{Proposal: proposal, SelectedLocalID: "director", ValidationDigest: report.ValidationDigest}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil || prepared.PlanOrigin == nil || prepared.PlanOrigin.LocalID != "director" {
		t.Fatal("director plan not consumed by actual prepare", prepared, err)
	}
	if directorSourceTestCounts(t, a) != [3]int{0, 0, 1} || calls.Load() != 0 {
		t.Fatal("prepare created execution")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: in.Budget.MaxSteps, ApproveOutputTokensPerCall: in.Budget.MaxOutputTokens}, configuration)
	if err == nil {
		t.Fatal("stale director plan admitted")
	}
	if directorSourceTestCounts(t, a) != [3]int{0, 0, 1} || calls.Load() != 0 {
		t.Fatal("stale plan dispatched")
	}
	raw := create("没有结构化场次的旧文字")
	rawScope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, raw)
	proposal.TargetObjectID, proposal.ExpectedObjectRevision = raw, 1
	rawReport, err := a.Repo.ValidateDramaTaskPlan(ctx, rawScope, proposal, configuration)
	if err != nil || rawReport.Steps[0].Status != "unavailable" {
		t.Fatal("raw source advertised ready", rawReport, err)
	}
}
