package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Opt-in real HTTP+PostgreSQL fixture. It owns only testAPI's isolated schema;
// it does not start a worker, load provider credentials or send model requests.
func TestProjectTeamBrowserFixture(t *testing.T) {
	dir := os.Getenv("ORAFO_TEAM_BROWSER_FIXTURE")
	if dir == "" {
		t.Skip("opt-in isolated project-team browser fixture")
	}
	api, store, project, target, people := teamHTTPSetup(t)
	api.AllowedOrigins["http://localhost:5296"] = true
	api.AllowedOrigins["http://127.0.0.1:5296"] = true
	api.DomainMethods = harness.NewService(store.Pool, nil, &gateway.Gateway{})
	api.DomainMethods.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("unauthorized", "需要测试会话")
		}
		if r.Method != http.MethodGet && (p.Role != "owner" && p.Role != "editor" || p.TokenScope == "read") {
			return "", "", domain.E("forbidden", "只读身份不能制作")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	api.DomainMethods.SetProjectAccess(func(ctx context.Context, workspace, actor, project string) error {
		return store.CheckProject(ctx, data.Principal{WorkspaceID: workspace, UserID: actor}, project)
	})
	api.Runtime = api.DomainMethods.Handler()
	ctx := context.Background()
	var workspace string
	if e := store.Pool.QueryRow(ctx, `SELECT workspace_id FROM projects WHERE id=$1`, project.ID).Scan(&workspace); e != nil {
		t.Fatal(e)
	}
	spec := harness.ProductionSpec{Goal: "既有文稿任务的协作关联", MaxConcurrent: 1, Budget: harness.Budget{MaxSteps: 2, MaxOutputTokens: 512, MaxDurationSeconds: 120}, Tasks: []harness.ProductionTaskSpec{
		{LocalID: "read", RoleID: "script_editor", RoleRevision: 1, Recipe: "text.prepare", TargetObjectID: target.ID, Goal: "读取已保存文字", Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 256, MaxDurationSeconds: 60}},
		{LocalID: "organize", RoleID: "script_editor", RoleRevision: 1, Recipe: "text.prepare", TargetObjectID: target.ID, Goal: "核对文字结构", DependsOn: []string{"read"}, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 256, MaxDurationSeconds: 60}},
	}}
	plans := []string{}
	for _, person := range people[:2] {
		plan, e := api.DomainMethods.Repo.CreateProduction(ctx, domain.ID(), harness.Scope{WorkspaceID: workspace, ProjectID: project.ID, BranchID: project.BranchID, ActorID: person.id, ObjectIDs: []string{target.ID}}, spec)
		if e != nil {
			t.Fatal(e)
		}
		plans = append(plans, plan.ID)
	}
	solo, e := store.Register(ctx, "独立创作者", "team-solo-local-test")
	if e != nil {
		t.Fatal(e)
	}
	soloProject, e := store.CreateProject(ctx, solo.Principal, "一个人的创作团队", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	soloTarget := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": soloTarget, "type": "note", "title": "单人正式稿", "content": "一个人的原有内容"})
	if _, e = store.Execute(ctx, solo.Principal, domain.Command{CommandID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: solo.Principal.WorkspaceID, ProjectID: soloProject.ID, BranchID: soloProject.BranchID, Actor: domain.Actor{Kind: "user", ID: solo.Principal.UserID}, Payload: payload, CorrelationID: domain.ID()}); e != nil {
		t.Fatal(e)
	}
	for i := range spec.Tasks {
		spec.Tasks[i].TargetObjectID = soloTarget
	}
	soloPlan, e := api.DomainMethods.Repo.CreateProduction(ctx, domain.ID(), harness.Scope{WorkspaceID: solo.Principal.WorkspaceID, ProjectID: soloProject.ID, BranchID: soloProject.BranchID, ActorID: solo.Principal.UserID, ObjectIDs: []string{soloTarget}}, spec)
	if e != nil {
		t.Fatal(e)
	}
	listener, e := net.Listen("tcp", "127.0.0.1:8894")
	if e != nil {
		t.Fatal(e)
	}
	server := &http.Server{Handler: api, ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() { server.Close() })
	if e = os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(domain.Row{"projectId": project.ID, "branchId": project.BranchID, "targetId": target.ID, "workspaceId": workspace, "plans": plans, "solo": domain.Row{"projectId": soloProject.ID, "branchId": soloProject.BranchID, "targetId": soloTarget, "planId": soloPlan.ID, "user": domain.Row{"id": solo.Principal.UserID, "name": "独立创作者", "password": "team-solo-local-test", "role": "owner"}}, "users": []domain.Row{
		{"id": people[0].id, "name": "协作负责人", "password": "team-owner-local-test", "role": "owner"},
		{"id": people[1].id, "name": "协作成员" + string(rune('甲')), "password": "team-member-local-test", "role": "editor"},
		{"id": people[2].id, "name": "协作成员" + string(rune('甲'+1)), "password": "team-member-local-test", "role": "reviewer"},
		{"id": people[3].id, "name": "协作成员" + string(rune('甲'+2)), "password": "team-member-local-test", "role": "viewer"},
	}})
	if e = os.WriteFile(filepath.Join(dir, "fixture.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	t.Log("isolated project-team fixture ready on 8894")
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(25 * time.Minute)
	defer deadline.Stop()
	for {
		select {
		case <-ticker.C:
			if _, e := os.Stat(filepath.Join(dir, "stop")); e == nil {
				server.Close()
				return
			}
		case e := <-done:
			if e != http.ErrServerClosed {
				t.Fatal(e)
			}
			return
		case <-deadline.C:
			t.Fatal("browser fixture timed out; isolated schema will be cleaned")
		}
	}
}
