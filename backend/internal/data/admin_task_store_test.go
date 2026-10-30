package data

import (
	"context"
	"testing"
	"time"
)

func TestAdminTaskStoreCreateListContinueTransition(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	now := time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC)
	id := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	created, e := s.CreateAdminTask(ctx, p, AdminTaskCreateInput{ID: id, Goal: "把海报导出修好并验收", ProjectID: project.ID}, now)
	if e != nil {
		t.Fatal(e)
	}
	if created.Status != AdminTaskRunning || len(created.Events) != 1 || created.Events[0].Type != AdminEventDispatch {
		t.Fatalf("%+v", created)
	}
	again, e := s.CreateAdminTask(ctx, p, AdminTaskCreateInput{ID: id, Goal: "把海报导出修好并验收", ProjectID: project.ID}, now.Add(time.Minute))
	if e != nil || again.CreatedAt != created.CreatedAt {
		t.Fatal(again, e)
	}
	if _, e = s.CreateAdminTask(ctx, p, AdminTaskCreateInput{ID: id, Goal: "换一个目标", ProjectID: project.ID}, now); errorCode(e) != "conflict" {
		t.Fatal(e)
	}
	listed, e := s.ListAdminTasks(ctx, p, project.ID)
	if e != nil || len(listed.Tasks) != 1 || listed.Tasks[0].ID != id {
		t.Fatal(listed, e)
	}
	got, e := s.GetAdminTask(ctx, p, id)
	if e != nil || got.Goal != created.Goal {
		t.Fatal(got, e)
	}
	needs, e := s.TransitionAdminTask(ctx, p, id, AdminTaskTransitionInput{
		Status:          AdminTaskNeedsYou,
		Summary:         "发布还是先存草稿？",
		DecisionOptions: []string{"先发布", "只存草稿", "先给我预览"},
	}, now.Add(2*time.Minute))
	if e != nil || needs.Status != AdminTaskNeedsYou || len(needs.DecisionOptions) != 3 {
		t.Fatal(needs, e)
	}
	continued, e := s.ContinueAdminTaskPersisted(ctx, p, id, AdminTaskContinueInput{Option: "只存草稿"}, now.Add(3*time.Minute))
	if e != nil || continued.Status != AdminTaskRunning || continued.SelectedOption != "只存草稿" {
		t.Fatal(continued, e)
	}
	done, e := s.TransitionAdminTask(ctx, p, id, AdminTaskTransitionInput{
		Status:   AdminTaskDone,
		Summary:  "目标已完成，可以去试用",
		HowToTry: "打开工作台，按导出按钮下载结果",
	}, now.Add(4*time.Minute))
	if e != nil || done.Status != AdminTaskDone || done.HowToTry == "" {
		t.Fatal(done, e)
	}
	readonly := p
	readonly.TokenScope = "read"
	if _, e = s.CreateAdminTask(ctx, readonly, AdminTaskCreateInput{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Goal: "只读不能写", ProjectID: project.ID}, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e = s.ListAdminTasks(ctx, readonly, project.ID); e != nil {
		t.Fatal("read-token must still list", e)
	}
}

func TestAdminTaskStoreRejectsBannedGoal(t *testing.T) {
	s, p, project := fixture(t)
	_, e := s.CreateAdminTask(context.Background(), p, AdminTaskCreateInput{
		ID:        "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
		Goal:      "open the worktree and push",
		ProjectID: project.ID,
	}, time.Now().UTC())
	if errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
}
