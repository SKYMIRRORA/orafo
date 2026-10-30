package data

import (
	"fmt"
	"strings"
	"time"
)

// AdminTaskStatus is the P0 four-state progress surface for 创作管理员.
type AdminTaskStatus string

const (
	AdminTaskRunning  AdminTaskStatus = "running"
	AdminTaskNeedsYou AdminTaskStatus = "needs_you"
	AdminTaskDone     AdminTaskStatus = "done"
	AdminTaskBlocked  AdminTaskStatus = "blocked"
)

// AdminTaskEventType aligns with the design action-history catalog.
type AdminTaskEventType string

const (
	AdminEventDispatch   AdminTaskEventType = "dispatch"
	AdminEventExpandLock AdminTaskEventType = "expand_lock"
	AdminEventAccept     AdminTaskEventType = "accept"
	AdminEventReassign   AdminTaskEventType = "reassign"
	AdminEventAskYou     AdminTaskEventType = "ask_you"
	AdminEventBlocked    AdminTaskEventType = "blocked"
	AdminEventDone       AdminTaskEventType = "done"
)

type AdminTaskEvent struct {
	ID      string             `json:"id"`
	Type    AdminTaskEventType `json:"type"`
	Summary string             `json:"summary"`
	At      time.Time          `json:"at"`
}

// AdminBrief is internal dispatch contract; user UI only shows PlanLine.
type AdminBrief struct {
	ID              string   `json:"id"`
	Goal            string   `json:"goal"`
	ScopePaths      []string `json:"scopePaths"`
	OutOfScope      []string `json:"outOfScope"`
	SuccessChecks   []string `json:"successChecks"`
	AvoidAgents     []string `json:"avoidAgents"`
	GitRules        string   `json:"gitRules"`
	ReportTemplate  string   `json:"reportTemplate"`
	DecisionChannel string   `json:"decisionChannel"`
	PlanLine        string   `json:"planLine"`
}

type AdminTask struct {
	ID               string          `json:"id"`
	Goal             string          `json:"goal"`
	Status           AdminTaskStatus `json:"status"`
	Summary          string          `json:"summary"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
	Reason           string          `json:"reason,omitempty"`
	NextStep         string          `json:"nextStep,omitempty"`
	HowToTry         string          `json:"howToTry,omitempty"`
	DecisionOptions  []string        `json:"decisionOptions,omitempty"`
	SelectedOption   string          `json:"selectedOption,omitempty"`
	BriefID          string          `json:"briefId,omitempty"`
	ProjectID        string          `json:"projectId"`
	Events           []AdminTaskEvent `json:"events"`
	Brief            *AdminBrief     `json:"brief,omitempty"`
}

var adminTaskBanned = []string{
	"tip sha", "tip:", "worktree", "gpu", "musetalk", "g-04", "harness", "payment", "支付",
}

func containsBannedAdminCopy(text string) bool {
	lower := strings.ToLower(text)
	for _, token := range adminTaskBanned {
		if strings.Contains(lower, strings.ToLower(token)) {
			return true
		}
	}
	return false
}

func validAdminStatus(s AdminTaskStatus) bool {
	switch s {
	case AdminTaskRunning, AdminTaskNeedsYou, AdminTaskDone, AdminTaskBlocked:
		return true
	default:
		return false
	}
}

func validAdminEventType(t AdminTaskEventType) bool {
	switch t {
	case AdminEventDispatch, AdminEventExpandLock, AdminEventAccept, AdminEventReassign, AdminEventAskYou, AdminEventBlocked, AdminEventDone:
		return true
	default:
		return false
	}
}

// ValidateAdminTask enforces P0 field rules. Empty error = ok.
func ValidateAdminTask(task AdminTask) error {
	if strings.TrimSpace(task.ID) == "" {
		return fmt.Errorf("任务缺少编号")
	}
	if strings.TrimSpace(task.Goal) == "" {
		return fmt.Errorf("请用一句话说出你的目标")
	}
	if strings.TrimSpace(task.ProjectID) == "" {
		return fmt.Errorf("任务缺少所属项目")
	}
	if !validAdminStatus(task.Status) {
		return fmt.Errorf("任务状态无效")
	}
	if strings.TrimSpace(task.Summary) == "" {
		return fmt.Errorf("任务缺少摘要")
	}
	if task.CreatedAt.IsZero() || task.UpdatedAt.IsZero() {
		return fmt.Errorf("时间戳无效")
	}
	userFields := []string{task.Goal, task.Summary, task.Reason, task.NextStep, task.HowToTry}
	userFields = append(userFields, task.DecisionOptions...)
	for _, field := range userFields {
		if field != "" && containsBannedAdminCopy(field) {
			return fmt.Errorf("用户可见文案不能包含内部工程词")
		}
	}
	switch task.Status {
	case AdminTaskBlocked:
		if strings.TrimSpace(task.Reason) == "" || strings.TrimSpace(task.NextStep) == "" {
			return fmt.Errorf("卡住时必须同时有原因和下一步")
		}
	case AdminTaskDone:
		if strings.TrimSpace(task.HowToTry) == "" {
			return fmt.Errorf("已完成时必须说明怎么试用")
		}
	case AdminTaskNeedsYou:
		n := len(task.DecisionOptions)
		if n < 2 || n > 4 {
			return fmt.Errorf("要你拍板时需要 2–4 个白话选项")
		}
		for _, o := range task.DecisionOptions {
			if strings.TrimSpace(o) == "" || containsBannedAdminCopy(o) {
				return fmt.Errorf("决策选项无效")
			}
		}
	}
	for _, event := range task.Events {
		if strings.TrimSpace(event.ID) == "" || !validAdminEventType(event.Type) || strings.TrimSpace(event.Summary) == "" || event.At.IsZero() {
			return fmt.Errorf("行动历史无效")
		}
		if containsBannedAdminCopy(event.Summary) {
			return fmt.Errorf("行动历史不能包含内部工程词")
		}
	}
	return nil
}

// NewAdminTask builds a running task with dispatch history and folded brief.
func NewAdminTask(id, goal, projectID string, now time.Time) (AdminTask, error) {
	goal = strings.TrimSpace(goal)
	briefID := "brief-" + id
	brief := &AdminBrief{
		ID:              briefID,
		Goal:            goal,
		ScopePaths:      []string{},
		OutOfScope:      []string{"支付", "G-04", "GPU", "MuseTalk", "harness"},
		SuccessChecks:   []string{"用户能按 howToTry 试用结果"},
		AvoidAgents:     []string{},
		GitRules:        "干净树；只 stage 本轨；默认不 push",
		ReportTemplate:  "tip · 做了什么 · 证据 · 耗尽/阻断 · 下一步",
		DecisionChannel: "创作管理员",
		PlanLine:        "按你的目标推进：" + goal,
	}
	task := AdminTask{
		ID:        id,
		Goal:      goal,
		Status:    AdminTaskRunning,
		Summary:   "已接到目标，正在安排执行",
		CreatedAt: now,
		UpdatedAt: now,
		BriefID:   briefID,
		ProjectID: projectID,
		Brief:     brief,
		Events: []AdminTaskEvent{{
			ID:      id + "-dispatch",
			Type:    AdminEventDispatch,
			Summary: "已安排处理：" + goal,
			At:      now,
		}},
	}
	return task, ValidateAdminTask(task)
}

// ContinueAdminTask records a user decision and returns the task to running.
func ContinueAdminTask(task AdminTask, option string, now time.Time) (AdminTask, error) {
	option = strings.TrimSpace(option)
	if task.Status != AdminTaskNeedsYou && task.Status != AdminTaskBlocked {
		return AdminTask{}, fmt.Errorf("只有要你拍板或卡住的任务才能续跑")
	}
	if option == "" || containsBannedAdminCopy(option) {
		return AdminTask{}, fmt.Errorf("选项无效")
	}
	if task.Status == AdminTaskNeedsYou {
		ok := false
		for _, o := range task.DecisionOptions {
			if o == option {
				ok = true
				break
			}
		}
		if !ok {
			return AdminTask{}, fmt.Errorf("请从给出的选项里选择")
		}
	}
	task.Status = AdminTaskRunning
	task.Summary = "已按你的选择继续：" + option
	task.UpdatedAt = now
	task.Reason = ""
	task.NextStep = ""
	task.DecisionOptions = nil
	task.SelectedOption = option
	task.Events = append(task.Events, AdminTaskEvent{
		ID:      fmt.Sprintf("%s-continue-%d", task.ID, now.UnixNano()),
		Type:    AdminEventReassign,
		Summary: "你已选择：" + option + "，继续推进",
		At:      now,
	})
	return task, ValidateAdminTask(task)
}
