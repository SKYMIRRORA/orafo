package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

// AdminTaskCreateInput is the owner-facing create body (goal language only).
type AdminTaskCreateInput struct {
	ID        string `json:"id"`
	Goal      string `json:"goal"`
	ProjectID string `json:"projectId"`
}

// AdminTaskContinueInput records a needs_you / blocked continue choice.
type AdminTaskContinueInput struct {
	Option string `json:"option"`
}

// AdminTaskTransitionInput applies an owner/demo status transition only.
// P0: not a real agent dispatch/expand loop — owner advances four states for acceptance.
type AdminTaskTransitionInput struct {
	Status          AdminTaskStatus `json:"status"`
	Summary         string          `json:"summary"`
	Reason          string          `json:"reason,omitempty"`
	NextStep        string          `json:"nextStep,omitempty"`
	HowToTry        string          `json:"howToTry,omitempty"`
	DecisionOptions []string        `json:"decisionOptions,omitempty"`
	EventSummary    string          `json:"eventSummary,omitempty"`
}

// AdminTaskList is the list envelope for HTTP.
type AdminTaskList struct {
	Tasks []AdminTask `json:"tasks"`
}

func adminTaskInvalid(message string) error { return domain.E("invalid_argument", message) }

// mapAdminTaskStoreError turns missing admin_tasks schema into an honest dependency error
// instead of a generic internal crash. Does not apply migration; caller must not migrate shared PG.
func mapAdminTaskStoreError(e error) error {
	if e == nil {
		return nil
	}
	var pe *pgconn.PgError
	if errors.As(e, &pe) && pe.Code == "42P01" {
		return domain.E("dependency_unavailable", "创作管理员任务存储尚未开通（数据库迁移未应用），本次未改动任何数据")
	}
	msg := strings.ToLower(e.Error())
	if strings.Contains(msg, "admin_tasks") && (strings.Contains(msg, "does not exist") || strings.Contains(msg, "undefined_table")) {
		return domain.E("dependency_unavailable", "创作管理员任务存储尚未开通（数据库迁移未应用），本次未改动任何数据")
	}
	return e
}

// ApplyAdminTaskTransition mirrors the FE helper.
// Owner/demo path only: advances running -> needs_you|blocked|done; does not claim agent workers ran.
func ApplyAdminTaskTransition(task AdminTask, in AdminTaskTransitionInput, now time.Time) (AdminTask, error) {
	if !validAdminStatus(in.Status) {
		return AdminTask{}, adminTaskInvalid("任务状态无效")
	}
	if task.Status != AdminTaskRunning && in.Status != AdminTaskRunning {
		// Owner/demo thin slice: only running may enter needs_you|blocked|done (no agent loop).
		if in.Status == AdminTaskNeedsYou || in.Status == AdminTaskBlocked || in.Status == AdminTaskDone {
			if task.Status != AdminTaskRunning {
				return AdminTask{}, adminTaskInvalid("只有进行中的任务能切到该状态")
			}
		}
	}
	summary := strings.TrimSpace(in.Summary)
	if summary == "" {
		return AdminTask{}, adminTaskInvalid("任务缺少摘要")
	}
	eventType := AdminEventReassign
	defaultSummary := summary
	switch in.Status {
	case AdminTaskNeedsYou:
		eventType = AdminEventAskYou
		opts := in.DecisionOptions
		if len(opts) >= 2 {
			defaultSummary = "需要你拍板：" + opts[0] + " / " + opts[1]
		} else {
			defaultSummary = "需要你拍板"
		}
	case AdminTaskBlocked:
		eventType = AdminEventBlocked
		defaultSummary = "卡住：" + strings.TrimSpace(in.Reason)
	case AdminTaskDone:
		eventType = AdminEventDone
		defaultSummary = "已完成：" + summary
	}
	eventSummary := strings.TrimSpace(in.EventSummary)
	if eventSummary == "" {
		eventSummary = defaultSummary
	}
	updated := task
	updated.Status = in.Status
	updated.Summary = summary
	updated.UpdatedAt = now
	updated.Reason = ""
	updated.NextStep = ""
	updated.HowToTry = ""
	updated.DecisionOptions = nil
	if in.Status == AdminTaskBlocked {
		updated.Reason = strings.TrimSpace(in.Reason)
		updated.NextStep = strings.TrimSpace(in.NextStep)
	}
	if in.Status == AdminTaskDone {
		updated.HowToTry = strings.TrimSpace(in.HowToTry)
	}
	if in.Status == AdminTaskNeedsYou {
		opts := make([]string, 0, len(in.DecisionOptions))
		for _, o := range in.DecisionOptions {
			opts = append(opts, strings.TrimSpace(o))
		}
		updated.DecisionOptions = opts
		updated.SelectedOption = ""
	}
	updated.Events = append(append([]AdminTaskEvent{}, task.Events...), AdminTaskEvent{
		ID:      task.ID + "-" + string(eventType) + "-" + now.UTC().Format("20060102150405.000000000"),
		Type:    eventType,
		Summary: eventSummary,
		At:      now,
	})
	return updated, ValidateAdminTask(updated)
}

func (s *Store) CreateAdminTask(ctx context.Context, p Principal, in AdminTaskCreateInput, now time.Time) (AdminTask, error) {
	out := AdminTask{}
	if !domain.ValidID(in.ID) || !domain.ValidID(in.ProjectID) {
		return out, adminTaskInvalid("任务或项目编号无效")
	}
	task, err := NewAdminTask(in.ID, in.Goal, in.ProjectID, now)
	if err != nil {
		return out, domain.E("invalid_argument", err.Error())
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	if e = CheckProjectTx(ctx, tx, p, in.ProjectID); e != nil {
		return out, e
	}
	raw, _ := json.Marshal(task)
	tag, e := tx.Exec(ctx, `INSERT INTO admin_tasks(id,workspace_id,project_id,actor_id,status,document,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(id) DO NOTHING`, task.ID, p.WorkspaceID, task.ProjectID, p.UserID, string(task.Status), raw, task.CreatedAt, task.UpdatedAt)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	if tag.RowsAffected() == 0 {
		var existing []byte
		var ws string
		e = tx.QueryRow(ctx, `SELECT workspace_id::text,document FROM admin_tasks WHERE id=$1`, task.ID).Scan(&ws, &existing)
		if e != nil {
			return out, mapAdminTaskStoreError(e)
		}
		if ws != p.WorkspaceID {
			return out, domain.E("conflict", "任务编号已使用，原记录未改变")
		}
		if e = json.Unmarshal(existing, &out); e != nil {
			return out, e
		}
		// Idempotent replay of identical create is OK; divergent body conflicts.
		sameGoal := out.Goal == task.Goal && out.ProjectID == task.ProjectID
		if !sameGoal {
			return out, domain.E("conflict", "任务编号已使用，原记录未改变")
		}
		return out, tx.Commit(ctx)
	}
	return task, tx.Commit(ctx)
}

func (s *Store) GetAdminTask(ctx context.Context, p Principal, id string) (AdminTask, error) {
	out := AdminTask{}
	if !domain.ValidID(id) {
		return out, adminTaskInvalid("任务编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, false); e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT document FROM admin_tasks WHERE id=$1 AND workspace_id=$2`, id, p.WorkspaceID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "任务不存在或无权访问")
	}
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (s *Store) ListAdminTasks(ctx context.Context, p Principal, projectID string) (AdminTaskList, error) {
	out := AdminTaskList{Tasks: []AdminTask{}}
	if !domain.ValidID(projectID) {
		return out, adminTaskInvalid("项目编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, false); e != nil {
		return out, e
	}
	if e = CheckProjectTx(ctx, tx, p, projectID); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT document FROM admin_tasks WHERE workspace_id=$1 AND project_id=$2 ORDER BY updated_at DESC,id DESC LIMIT 100`, p.WorkspaceID, projectID)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var task AdminTask
		if e = rows.Scan(&raw); e != nil {
			return out, mapAdminTaskStoreError(e)
		}
		if e = json.Unmarshal(raw, &task); e != nil {
			return out, e
		}
		out.Tasks = append(out.Tasks, task)
	}
	if e = rows.Err(); e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	return out, tx.Commit(ctx)
}

func (s *Store) ContinueAdminTaskPersisted(ctx context.Context, p Principal, id string, in AdminTaskContinueInput, now time.Time) (AdminTask, error) {
	out := AdminTask{}
	if !domain.ValidID(id) {
		return out, adminTaskInvalid("任务编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT document FROM admin_tasks WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, p.WorkspaceID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "任务不存在或无权访问")
	}
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	var task AdminTask
	if e = json.Unmarshal(raw, &task); e != nil {
		return out, e
	}
	next, err := ContinueAdminTask(task, in.Option, now)
	if err != nil {
		return out, domain.E("invalid_argument", err.Error())
	}
	raw, _ = json.Marshal(next)
	_, e = tx.Exec(ctx, `UPDATE admin_tasks SET status=$2,document=$3,updated_at=$4,actor_id=$5 WHERE id=$1 AND workspace_id=$6`, id, string(next.Status), raw, next.UpdatedAt, p.UserID, p.WorkspaceID)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	return next, tx.Commit(ctx)
}

// TransitionAdminTask persists an owner/demo status change (developer+owner council).
// Honest P0: does not enqueue agents or expand Brief — surface state only.
func (s *Store) TransitionAdminTask(ctx context.Context, p Principal, id string, in AdminTaskTransitionInput, now time.Time) (AdminTask, error) {
	out := AdminTask{}
	if !domain.ValidID(id) {
		return out, adminTaskInvalid("任务编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT document FROM admin_tasks WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, p.WorkspaceID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "任务不存在或无权访问")
	}
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	var task AdminTask
	if e = json.Unmarshal(raw, &task); e != nil {
		return out, e
	}
	next, err := ApplyAdminTaskTransition(task, in, now)
	if err != nil {
		return out, domain.E("invalid_argument", err.Error())
	}
	raw, _ = json.Marshal(next)
	_, e = tx.Exec(ctx, `UPDATE admin_tasks SET status=$2,document=$3,updated_at=$4,actor_id=$5 WHERE id=$1 AND workspace_id=$6`, id, string(next.Status), raw, next.UpdatedAt, p.UserID, p.WorkspaceID)
	if e != nil {
		return out, mapAdminTaskStoreError(e)
	}
	return next, tx.Commit(ctx)
}
