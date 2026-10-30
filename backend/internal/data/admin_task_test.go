package data

import (
	"testing"
	"time"
)

func TestNewAdminTaskRunningWithDispatch(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	task, err := NewAdminTask("11111111-1111-4111-8111-111111111111", "把海报导出修好并验收", "22222222-2222-4222-8222-222222222222", now)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != AdminTaskRunning {
		t.Fatalf("status=%s", task.Status)
	}
	if len(task.Events) != 1 || task.Events[0].Type != AdminEventDispatch {
		t.Fatalf("events=%v", task.Events)
	}
	if task.Brief == nil || task.Brief.PlanLine == "" {
		t.Fatal("brief plan line required")
	}
}

func TestValidateBlockedAndDone(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	task, _ := NewAdminTask("11111111-1111-4111-8111-111111111111", "目标", "22222222-2222-4222-8222-222222222222", now)
	task.Status = AdminTaskBlocked
	if err := ValidateAdminTask(task); err == nil {
		t.Fatal("expected blocked validation error")
	}
	task.Reason = "缺少权限"
	task.NextStep = "去设置授权"
	task.Events = append(task.Events, AdminTaskEvent{ID: "b", Type: AdminEventBlocked, Summary: "卡住：缺少权限", At: now})
	if err := ValidateAdminTask(task); err != nil {
		t.Fatal(err)
	}
	task.Status = AdminTaskDone
	task.Reason, task.NextStep = "", ""
	task.HowToTry = ""
	if err := ValidateAdminTask(task); err == nil {
		t.Fatal("expected done validation error")
	}
}

func TestContinueNeedsYou(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	task, _ := NewAdminTask("11111111-1111-4111-8111-111111111111", "目标", "22222222-2222-4222-8222-222222222222", now)
	task.Status = AdminTaskNeedsYou
	task.Summary = "发布还是存草稿"
	task.DecisionOptions = []string{"先发布", "只存草稿"}
	task.Events = append(task.Events, AdminTaskEvent{ID: "a", Type: AdminEventAskYou, Summary: "需要你拍板", At: now})
	next, err := ContinueAdminTask(task, "只存草稿", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if next.Status != AdminTaskRunning || next.SelectedOption != "只存草稿" {
		t.Fatalf("%+v", next)
	}
}

func TestBannedCopy(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	_, err := NewAdminTask("11111111-1111-4111-8111-111111111111", "open the worktree", "22222222-2222-4222-8222-222222222222", now)
	if err == nil {
		t.Fatal("expected banned copy rejection")
	}
}

func TestApplyAdminTaskTransitionNeedsYouDoneBlocked(t *testing.T) {
	now := time.Date(2026, 10, 30, 7, 0, 0, 0, time.UTC)
	task, err := NewAdminTask("11111111-1111-4111-8111-111111111111", "修好海报导出", "22222222-2222-4222-8222-222222222222", now)
	if err != nil {
		t.Fatal(err)
	}
	needs, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{
		Status:          AdminTaskNeedsYou,
		Summary:         "发布还是先存草稿？",
		DecisionOptions: []string{"先发布", "只存草稿"},
	}, now.Add(time.Minute))
	if err != nil || needs.Status != AdminTaskNeedsYou || len(needs.DecisionOptions) != 2 {
		t.Fatal(needs, err)
	}
	done, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{
		Status:   AdminTaskDone,
		Summary:  "已完成导出",
		HowToTry: "打开工作台导出",
	}, now.Add(2*time.Minute))
	if err != nil || done.Status != AdminTaskDone || done.HowToTry == "" {
		t.Fatal(done, err)
	}
	blocked, err := ApplyAdminTaskTransition(task, AdminTaskTransitionInput{
		Status:   AdminTaskBlocked,
		Summary:  "暂时走不下去",
		Reason:   "缺少权限",
		NextStep: "去设置里打开权限",
	}, now.Add(3*time.Minute))
	if err != nil || blocked.Status != AdminTaskBlocked {
		t.Fatal(blocked, err)
	}
}
