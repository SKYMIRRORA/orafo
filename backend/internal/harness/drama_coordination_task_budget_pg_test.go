package harness

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The larger aggregate must not turn into another task, per-call or approval
// allowance. All rows are isolated PostgreSQL control fixtures; no model runs.
func TestDramaCoordinationPGSixteenTasksRemainBounded(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("甲将信放回桌上，乙没有拆开。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	planID := ""
	requestFor := func() DramaPrepareRequest {
		t.Helper()
		request := dramaE2EPrepare(target, "episode.draft")
		request.Budget.MaxSteps, request.Budget.MaxOutputTokens = 1, 4096
		request.Limits["maxModelSteps"], request.Limits["outputTokenLimit"] = 1, 4096
		if planID != "" {
			p, err := a.Repo.Production(ctx, planID)
			if err != nil {
				t.Fatal(err)
			}
			request.PlanID, request.ExpectedPlanRevision = planID, p.Revision
		}
		return request
	}
	for i := 0; i < 16; i++ {
		admitted := dramaGuardAdmit(t, a, scope, requestFor())
		if planID == "" {
			planID = admitted.PlanID
		}
		if admitted.PlanID != planID {
			t.Fatal("allocation escaped original plan")
		}
		dramaGuardSeedDelivered(t, a, admitted)
	}
	before, err := a.Repo.Production(ctx, planID)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Tasks) != 16 || before.Spec.Budget.MaxSteps != 16 || before.Spec.Budget.MaxOutputTokens != 65536 {
		t.Fatalf("unexpected actual allocations: tasks=%d budget=%+v", len(before.Tasks), before.Spec.Budget)
	}
	for _, field := range []string{"output", "steps"} {
		request := requestFor()
		if field == "output" {
			request.Budget.MaxOutputTokens, request.Limits["outputTokenLimit"] = 16385, 16385
		} else {
			request.Budget.MaxSteps, request.Limits["maxModelSteps"] = 9, 9
		}
		if _, err := a.Repo.PrepareDrama(ctx, scope, request, dramaGuardConfiguration); err == nil {
			t.Fatalf("invalid single Run %s budget admitted under large parent", field)
		}
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, requestFor(), dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	approval := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 1, ApproveOutputTokensPerCall: 4097}
	if _, err = a.Repo.AdmitDrama(ctx, scope, approval, dramaGuardConfiguration); err == nil || !strings.Contains(err.Error(), "APPROVAL") {
		t.Fatalf("changed per-call approval was accepted: %v", err)
	}
	approval.CommandID, approval.ApproveOutputTokensPerCall = uuid.NewString(), 4096
	if _, err = a.Repo.AdmitDrama(ctx, scope, approval, dramaGuardConfiguration); err == nil || !strings.Contains(err.Error(), "DRAMA_PLAN_LIMIT") || !strings.Contains(err.Error(), "十六") {
		t.Fatalf("seventeenth task bypassed original bound: %v", err)
	}
	after, err := a.Repo.Production(ctx, planID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ID != before.ID || after.Revision != before.Revision || after.Spec.Budget != before.Spec.Budget || len(after.Tasks) != 16 {
		t.Fatal("rejected approvals changed original plan allocation")
	}
	var generations, runs, attempts int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&generations, &runs, &attempts); err != nil {
		t.Fatal(err)
	}
	if generations != 16 || runs != 17 || attempts != 0 {
		t.Fatalf("invalid requests created execution: generations/runs/attempts=%d/%d/%d", generations, runs, attempts)
	}
}
