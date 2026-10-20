package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func methodHistoryCount(t *testing.T, f *promptFixture, skillID string, want int64) {
	t.Helper()
	w := f.http(http.MethodGet, "/method-installs?projectId="+f.project.ID+"&skillId="+skillID, nil)
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	var page struct {
		Installs []MethodInstallView `json:"installs"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &page); e != nil {
		t.Fatal(e)
	}
	if len(page.Installs) != 1 || page.Installs[0].HistoricalRuns != want {
		t.Fatalf("history want %d; actual HTTP page %s", want, w.Body.String())
	}
}

func methodHistoryAdmit(t *testing.T, f *promptFixture, in SkillInvocationRequestV1) CreateSkillInvocationV1 {
	t.Helper()
	p, e := f.a.Repo.PreviewSkillInvocation(context.Background(), f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	r := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}
	w := f.http(http.MethodPost, "/projects/"+f.project.ID+"/skill-invocations", r)
	if w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}
	w = f.http(http.MethodGet, "/projects/"+f.project.ID+"/branches/"+in.BranchID+"/skill-invocation-admissions/"+in.InvocationID, nil)
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	var receipt SkillInvocationAdmissionV1
	if e = json.Unmarshal(w.Body.Bytes(), &receipt); e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	return r
}

func TestMethodHistoryPGActualAdmissionsReplayAndVersions(t *testing.T) {
	f, skill, in := invocationPGFixture(t)
	ctx := context.Background()
	methodHistoryCount(t, f, skill.ID, 0)
	request := methodHistoryAdmit(t, f, in)
	methodHistoryCount(t, f, skill.ID, 1)
	for i := 0; i < 3; i++ {
		if _, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, request, f.a.Gateway); e != nil {
			t.Fatal(e)
		}
	}
	methodHistoryCount(t, f, skill.ID, 1)
	newer := skill
	newer.Version = "1.1.0"
	newer.Instructions += "\n保留已核对设定。"
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, newer, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	selected := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", in.MethodSelection.InstallID, methodRef(saved)))
	in.InvocationID = uuid.NewString()
	in.SkillRef = methodRef(saved)
	in.MethodSelection.ExpectedRevision = selected.Revision
	in.MethodSelection.DependencyLockID = selected.DependencyLockID
	methodHistoryAdmit(t, f, in)
	methodHistoryCount(t, f, skill.ID, 2)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skill.ID, 2)
	if f.calls.Load() != 0 {
		t.Fatal("history/admission invoked provider")
	}
}

func TestMethodHistoryPGRejectedAdmissionIsNotProduction(t *testing.T) {
	f, skill, in := invocationPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skill.ID, 0)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, in.Targets["picture"].ObjectID); e != nil {
		t.Fatal(e)
	}
	r, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil || r.State != "rejected" {
		t.Fatal(r, e)
	}
	methodHistoryCount(t, f, skill.ID, 0)
	if f.calls.Load() != 0 {
		t.Fatal("history invoked provider")
	}
}

func TestMethodHistoryPGOwnedRunsGenerationsAndProjectScope(t *testing.T) {
	f, skill, in := invocationPGFixture(t)
	ctx := context.Background()
	methodHistoryAdmit(t, f, in)
	// Fixture-only rows model historical Run skillRefs and another generation;
	// admission and its original parent/children above use the production path.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{skillRef}',to_jsonb($1::text))`, in.SkillRef); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skill.ID, 1)
	var taskID string
	if e := f.s.Pool.QueryRow(ctx, `SELECT id FROM production_tasks WHERE plan_id=$1 ORDER BY id LIMIT 1`, in.InvocationID).Scan(&taskID); e != nil {
		t.Fatal(e)
	}
	insert := func(project, workspace, ref, branch string) string {
		id := uuid.NewString()
		run := Run{ID: id, SessionID: uuid.NewString(), SkillRef: ref, Scope: Scope{ProjectID: project, WorkspaceID: workspace, BranchID: branch}}
		if _, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'failed',$6)`, id, workspace, project, f.p.UserID, run.SessionID, marshal(run)); e != nil {
			t.Fatal(e)
		}
		return id
	}
	retryRun := insert(f.project.ID, f.p.WorkspaceID, in.SkillRef, in.BranchID)
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) SELECT task_id,2,$2,plan_revision,spec,frozen FROM production_task_runs WHERE task_id=$1 AND generation=1`, taskID, retryRun); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skill.ID, 1)
	insert(f.project.ID, f.p.WorkspaceID, skill.ID+"@0.8.0", uuid.NewString())
	methodHistoryCount(t, f, skill.ID, 2)
	insert(uuid.NewString(), f.p.WorkspaceID, in.SkillRef, in.BranchID)
	insert(f.project.ID, uuid.NewString(), in.SkillRef, in.BranchID)
	insert(f.project.ID, f.p.WorkspaceID, "project.unrelated@1.0.0", in.BranchID)
	methodHistoryCount(t, f, skill.ID, 2)
	// All invocation-owned Runs stay excluded, even when an old child Run was
	// attributed to a different method than its admitted parent.
	other := skill
	other.ID = "project.history-child"
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, other, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", uuid.NewString(), methodRef(saved)))
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{skillRef}',to_jsonb($2::text)) WHERE id=$1`, retryRun, methodRef(saved)); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, other.ID, 0)
	if f.calls.Load() != 0 {
		t.Fatal("history invoked provider")
	}
}
