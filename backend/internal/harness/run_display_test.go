package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func displayAdmit(t *testing.T) (*promptFixture, Skill, SkillInvocationRequestV1, ProductionPlan) {
	t.Helper()
	f, skill, in := invocationPGFixture(t)
	in.Goal = "保留 English 123e4567-e89b-12d3-a456-426614174000\n不增加任何角色。 😀"
	p := f.http("POST", "/projects/"+f.project.ID+"/skill-invocation-preview", in)
	if p.Code != 200 {
		t.Fatal(p.Code, p.Body.String())
	}
	var preview SkillInvocationPreviewV1
	if e := json.Unmarshal(p.Body.Bytes(), &preview); e != nil {
		t.Fatal(e)
	}
	w := f.http("POST", "/projects/"+f.project.ID+"/skill-invocations", CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	plan, e := f.a.Repo.Production(context.Background(), in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return f, skill, in, plan
}

func displayState(t *testing.T, f *promptFixture) []byte {
	t.Helper()
	var raw []byte
	e := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object(
	'runs',(SELECT jsonb_agg(to_jsonb(x) ORDER BY id) FROM runtime_runs x),
	'plans',(SELECT jsonb_agg(to_jsonb(x) ORDER BY id) FROM production_plans x),
	'tasks',(SELECT jsonb_agg(to_jsonb(x) ORDER BY id) FROM production_tasks x),
	'generations',(SELECT jsonb_agg(to_jsonb(x) ORDER BY run_id) FROM production_task_runs x),
	'admissions',(SELECT jsonb_agg(to_jsonb(x) ORDER BY invocation_id) FROM skill_invocation_admissions x),
	'events',(SELECT jsonb_agg(to_jsonb(x) ORDER BY event_id) FROM runtime_events x))`).Scan(&raw)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func displayGet(t *testing.T, f *promptFixture, id string) Run {
	t.Helper()
	w := f.http("GET", "/runs/"+id, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var got Run
	if e := json.Unmarshal(w.Body.Bytes(), &got); e != nil {
		t.Fatal(e)
	}
	return got
}

func TestRuntimeRunDisplayHTTPFrozenVersionAndOrdinaryGoal(t *testing.T) {
	f, skill, in, plan := displayAdmit(t)
	ctx := context.Background()
	var newer Skill
	json.Unmarshal(marshal(skill), &newer)
	newer.Version = "1.1.0"
	newer.Execution.Stages[0].Title = "新版阶段标题，旧运行不能跟随"
	newer.Execution.Stages[1].Title = "新版画面标题"
	newer.Instructions += "\n新版流程说明。"
	if _, e := f.a.Repo.SaveSkill(ctx, f.scope.WorkspaceID, f.scope.ProjectID, f.scope.ActorID, newer, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", in.MethodSelection.InstallID, methodRef(newer)))
	ordinary := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "普通作者目标\nEnglish UUID 保留", Modality: "text", Mode: "discuss", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 200, MaxDurationSeconds: 60}}
	if e := f.a.Repo.Create(ctx, ordinary); e != nil {
		t.Fatal(e)
	}
	other, e := f.s.CreateProject(ctx, f.p, "另一项目的隔离列表", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	before := displayState(t, f)
	for _, task := range plan.Tasks {
		raw, e := f.a.Repo.Get(ctx, task.RunID)
		if e != nil {
			t.Fatal(e)
		}
		got := displayGet(t, f, task.RunID)
		wantTitle := ""
		for _, stage := range skill.Execution.Stages {
			if stage.ID == task.Spec.LocalID {
				wantTitle = stage.Title
			}
		}
		if got.DisplayTitle != wantTitle || got.DisplayGoal != in.Goal || got.Goal != raw.Goal || got.Goal == got.DisplayGoal {
			t.Fatalf("wrong immutable display: %+v", got)
		}
		got.DisplayTitle, got.DisplayGoal = "", ""
		if !bytes.Equal(marshal(publicRuntimeValue(raw)), marshal(publicRuntimeValue(got))) {
			t.Fatal("read projection changed another Run field")
		}
	}
	raw, e := f.a.Repo.Get(ctx, ordinary.ID)
	if e != nil {
		t.Fatal(e)
	}
	got := displayGet(t, f, ordinary.ID)
	if got.Goal != ordinary.Goal || got.DisplayTitle != "" || got.DisplayGoal != "" || !bytes.Equal(marshal(publicRuntimeValue(raw)), marshal(publicRuntimeValue(got))) {
		t.Fatal("ordinary goal/serialization changed")
	}
	w := f.http("GET", "/runs?projectId="+f.project.ID+"&branchId="+f.project.BranchID, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var listed struct {
		Runs []Run `json:"runs"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &listed); e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, r := range listed.Runs {
		seen[r.ID] = true
		if !reflect.DeepEqual(r, displayGet(t, f, r.ID)) {
			t.Fatal("list/detail differ", r.ID)
		}
	}
	if len(seen) != 4 {
		t.Fatal("missing parent, two stages or ordinary Run", seen)
	}
	isolated := f.http("GET", "/runs?projectId="+other.ID, nil)
	if isolated.Code != 200 || bytes.Contains(isolated.Body.Bytes(), []byte(in.Goal)) || bytes.Contains(isolated.Body.Bytes(), []byte(plan.Tasks[0].RunID)) {
		t.Fatal("cross-project list leak", isolated.Code, isolated.Body.String())
	}
	if !bytes.Equal(before, displayState(t, f)) || f.calls.Load() != 0 {
		t.Fatal("display GET mutated records or called provider")
	}
	if dir := os.Getenv("ORAFO_RUN_DISPLAY_WIRE"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, b := range map[string][]byte{"run-list.json": w.Body.Bytes(), "method-run.json": f.http("GET", "/runs/"+plan.Tasks[0].RunID, nil).Body.Bytes(), "ordinary-run.json": f.http("GET", "/runs/"+ordinary.ID, nil).Body.Bytes()} {
			if e := os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestRuntimeRunDisplayOriginalGenerationAndScopeProof(t *testing.T) {
	f, skill, in, plan := displayAdmit(t)
	ctx := context.Background()
	first := plan.Tasks[0]
	for _, task := range plan.Tasks {
		if task.Spec.LocalID == "outline" {
			first = task
		}
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	invocationExecute(t, f, tick.Dispatch[0]) // A local synthetic HTTP text response only.
	plan, e = f.a.Repo.Production(ctx, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	for _, task := range plan.Tasks {
		if task.Spec.LocalID == "outline" {
			first = task
		}
	}
	redo := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: in.InvocationID, Kind: "redo", StageID: first.Spec.LocalID, TaskID: first.ID, Generation: first.Generation, RunID: first.RunID, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: first.Revision, Text: "仅修改本阶段，仍保留原始作者目标。", ExpectedObjectRevision: 1}
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, redo); e != nil {
		t.Fatal(e)
	}
	// Apply the received correction along the original Production workflow bridge.
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	updated, e := f.a.Repo.Production(ctx, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	var current ProductionTask
	for _, task := range updated.Tasks {
		if task.ID == first.ID {
			current = task
		}
	}
	if current.Generation != 2 || current.RunID == first.RunID {
		t.Fatal("redo did not create original next generation", current)
	}
	before := displayState(t, f)
	old, next := displayGet(t, f, first.RunID), displayGet(t, f, current.RunID)
	if old.ProductionGeneration != 1 || next.ProductionGeneration != 2 || old.Goal == next.Goal || old.DisplayGoal != in.Goal || next.DisplayGoal != in.Goal || old.DisplayTitle != skill.Execution.Stages[0].Title || old.DisplayTitle != next.DisplayTitle {
		t.Fatal("generation display used mutable current task", old, next)
	}
	for name, mutate := range map[string]func(*Run){
		"foreign-project":  func(r *Run) { r.Scope.ProjectID = uuid.NewString() },
		"foreign-branch":   func(r *Run) { r.Scope.BranchID = uuid.NewString() },
		"foreign-actor":    func(r *Run) { r.Scope.ActorID = uuid.NewString() },
		"wrong-generation": func(r *Run) { r.ProductionGeneration = 2 },
		"wrong-target":     func(r *Run) { r.Scope.ObjectIDs = []string{uuid.NewString()} },
		"foreign-task":     func(r *Run) { r.ProductionTaskID = uuid.NewString() },
	} {
		t.Run(name, func(t *testing.T) {
			forged := old
			mutate(&forged)
			_, e := f.a.Repo.ProjectRunDisplay(ctx, f.scope, []Run{forged})
			referenceErrorCode(t, e, "RUN_DISPLAY_SOURCE_CONFLICT")
		})
	}
	if !bytes.Equal(before, displayState(t, f)) {
		t.Fatal("read checks wrote state")
	}
}

func TestRuntimeRunDisplayHTTPCurrentReadAuthority(t *testing.T) {
	f, _, _, plan := displayAdmit(t)
	ctx := context.Background()
	if _, e := f.s.Pool.Exec(ctx, "UPDATE memberships SET role='viewer' WHERE user_id=$1", f.p.UserID); e != nil {
		t.Fatal(e)
	}
	got := displayGet(t, f, plan.Tasks[0].RunID)
	if got.DisplayTitle == "" {
		t.Fatal("authorized viewer lost historical display")
	}
	reads := 0
	f.svc.SetStoryOutlineReauthenticate(func(_ *http.Request, _ bool) (string, string, error) {
		reads++
		if reads == 2 {
			return "", "", &RuntimeError{"UNAUTHORIZED", "original session expired"}
		}
		return f.p.WorkspaceID, f.p.UserID, nil
	})
	w := f.http("GET", "/runs/"+plan.Tasks[0].RunID, nil)
	if w.Code != 401 || bytes.Contains(w.Body.Bytes(), []byte(got.DisplayTitle)) {
		t.Fatal("expired session exposed display", w.Code, w.Body.String())
	}
	if _, e := f.s.Pool.Exec(ctx, "UPDATE memberships SET disabled_at=now() WHERE user_id=$1", f.p.UserID); e != nil {
		t.Fatal(e)
	}
	w = f.http("GET", "/runs?projectId="+f.project.ID, nil)
	if w.Code != 401 {
		t.Fatal("revoked member read runs", w.Code, w.Body.String())
	}
	if _, e := f.a.Repo.ProjectRunDisplay(ctx, f.scope, []Run{got}); e == nil {
		t.Fatal("repository projection bypassed revoked membership")
	}
}
