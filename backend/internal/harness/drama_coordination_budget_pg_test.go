package harness

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/drama"
)

// Real admission/controls and PostgreSQL, with synthetic delivered artifacts.
// No provider is invoked: this proves allocation accounting, not text quality.
func TestDramaCoordinationPGContinuesFourApprovedRuns(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	definition := creativeTeamTestDefinition("episode_writer", "只处理固定文字，结果仍为待审候选。")
	definition.Limits["outputTokenLimit"] = 4096
	definition.Limits["maxModelSteps"] = 8
	professional, err := drama.Task("professional.episode_writer")
	if err != nil {
		t.Fatal(err)
	}
	definition.OperationIDs = append([]string{"drama.script.revision.read", "drama.script.draft.propose", "drama.script.patch.propose"}, professional.OperationIDs...)
	creativeTeamTestPublish(t, store, principal, definition, 0, 0)
	target := create("甲把信封放在桌上，乙看见破损的封口。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	planID := ""
	originalRuns := []string{}
	prepare := func(taskType string, steps int) DramaPrepared {
		t.Helper()
		request := dramaE2EPrepare(target, taskType)
		request.Budget.MaxSteps, request.Budget.MaxOutputTokens = steps, 4096
		request.Limits["maxModelSteps"], request.Limits["outputTokenLimit"] = steps, 4096
		if planID != "" {
			p, e := a.Repo.Production(ctx, planID)
			if e != nil {
				t.Fatal(e)
			}
			request.PlanID, request.ExpectedPlanRevision = planID, p.Revision
		}
		prepared, e := a.Repo.PrepareDrama(ctx, scope, request, dramaGuardConfiguration)
		if e != nil {
			t.Fatal(e)
		}
		return prepared
	}
	for i := 0; i < 4; i++ {
		admitted := dramaE2EAdmit(t, a, scope, prepare("professional.episode_writer", 4), dramaGuardConfiguration)
		if planID == "" {
			planID = admitted.PlanID
		}
		if admitted.PlanID != planID {
			t.Fatal("original plan identity changed")
		}
		originalRuns = append(originalRuns, admitted.RunID)
		dramaGuardSeedDelivered(t, a, admitted)
	}
	before, err := a.Repo.Production(ctx, planID)
	if err != nil {
		t.Fatal(err)
	}
	if before.Spec.Budget.MaxSteps != 16 || before.Spec.Budget.MaxOutputTokens != 16384 {
		t.Fatal(before.Spec.Budget)
	}
	prepared := prepare("episode.draft", 6)
	command := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 6, ApproveOutputTokensPerCall: 4096}
	admitted, err := a.Repo.AdmitDrama(ctx, scope, command, dramaGuardConfiguration)
	if err != nil {
		t.Fatalf("fifth explicitly approved Run in original plan rejected: %v", err)
	}
	if admitted.PlanID != planID {
		t.Fatal("fifth Run escaped original plan")
	}
	// An exact replay adds neither another allocation nor another Run.
	replayed, err := a.Repo.AdmitDrama(ctx, scope, command, dramaGuardConfiguration)
	if err != nil || replayed != admitted {
		t.Fatalf("original admission replay changed: %+v %v", replayed, err)
	}
	p, err := a.Repo.Production(ctx, planID)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := a.Repo.Get(ctx, p.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Spec.Budget.MaxSteps != 22 || p.Spec.Budget.MaxOutputTokens != 20480 || parent.Budget != p.Spec.Budget || parent.Modality != "coordination" {
		t.Fatalf("aggregate/parent differ: %+v %+v", p.Spec.Budget, parent.Budget)
	}
	for _, id := range originalRuns {
		run, e := a.Repo.Get(ctx, id)
		if e != nil || run.State != Succeeded || run.Budget.MaxSteps != 4 || run.Budget.MaxOutputTokens != 4096 {
			t.Fatalf("original approved Run changed: %+v %v", run, e)
		}
	}
	dramaGuardEnqueueControl(t, a, planID, admitted.TaskID, "pause")
	if _, err = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: planID}); err != nil {
		t.Fatal(err)
	}
	dramaGuardEnqueueControl(t, a, planID, admitted.TaskID, "resume")
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: planID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
		t.Fatalf("parent/control aggregate rejected: %+v %v", tick, err)
	}
	dramaGuardSeedDelivered(t, a, admitted)
	// Further exact task approvals retain the original total-32-step ceiling.
	next := dramaE2EAdmit(t, a, scope, prepare("episode.draft", 8), dramaGuardConfiguration)
	dramaGuardSeedDelivered(t, a, next)
	limited := prepare("episode.draft", 3)
	_, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: limited.CommandID, ExpectedInputDigest: limited.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 4096}, dramaGuardConfiguration)
	if err == nil || !strings.Contains(err.Error(), "DRAMA_PLAN_LIMIT") {
		t.Fatalf("aggregate above32 steps admitted: %v", err)
	}
	var generations, attempts int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&generations, &attempts); err != nil {
		t.Fatal(err)
	}
	if generations != 6 || attempts != 0 {
		t.Fatalf("unexpected allocation/provider effect: %d/%d", generations, attempts)
	}
}
