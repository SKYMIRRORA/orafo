package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Execution is an observed developer/check receipt, never a model's assertion
// that an action has been performed. Its identity survives report boundaries.
type CouncilActionExecution struct {
	ID                string                       `json:"id"`
	State             string                       `json:"state"`
	RunID             string                       `json:"runId,omitempty"`
	SchedulerReportID string                       `json:"schedulerReportId,omitempty"`
	Step              int                          `json:"step,omitempty"`
	RunIDs            []string                     `json:"runIds,omitempty"`
	Sources           []CouncilExecutionSource     `json:"sources,omitempty"`
	SourceViews       []CouncilExecutionSourceView `json:"sourceViews,omitempty"`
	PlanJSON          json.RawMessage              `json:"plan,omitempty"`
	PlanHash          string                       `json:"planHash,omitempty"`
	Diff              string                       `json:"diff,omitempty"`
	WorktreeRef       string                       `json:"worktreeRef,omitempty"`
	ChangedFiles      []string                     `json:"changedFiles"`
	Checks            []CouncilExecutionCheck      `json:"checks"`
	Error             string                       `json:"error,omitempty"`
	UpdatedAt         string                       `json:"updatedAt"`
}

type CouncilExecutionCheck struct {
	Name     string `json:"name"`
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

type CouncilExecutionSource struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Content string `json:"content"`
}

type CouncilExecutionSourceView struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
}

// Carryover points to the original action rather than creating a second action
// in today's report. The embedded action is a dated context snapshot; mutations
// always lock and reread ReportID/Action.ID from the journal.
type CouncilCarryoverAction struct {
	ReportID string        `json:"reportId"`
	Day      string        `json:"day"`
	Action   CouncilAction `json:"action"`
}

type CouncilDevelopmentAction struct {
	ReportID    string `json:"reportId"`
	ActionID    string `json:"actionId"`
	ExecutionID string `json:"executionId"`
}

func councilActionContinuable(a CouncilAction) bool {
	return councilOneOf(a.Status, "proposed", "accepted", "in_progress")
}

// CouncilCarryoverActions reads the current original journal rows, scoped to
// this owner and workspace. SQL limits actions, not reports, so a large single
// report cannot hide other unfinished work without an explicit coverage gap.
func (s *Store) CouncilCarryoverActions(ctx context.Context, p Principal, beforeDay string, limit int) ([]CouncilCarryoverAction, []string, error) {
	out, gaps := []CouncilCarryoverAction{}, []string{}
	if _, err := time.Parse("2006-01-02", beforeDay); err != nil || limit < 1 || limit > 50 {
		return out, gaps, councilInvalid("接续日期或数量无效，最多50项")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, gaps, err
	}
	defer tx.Rollback(ctx)
	if err = councilAccess(ctx, tx, p, false); err != nil {
		return out, gaps, err
	}
	rows, err := tx.Query(ctx, `SELECT r.id::text,r.report_day::text,a.action FROM council_reports r CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(r.document->'actions')='array' THEN r.document->'actions' ELSE '[]'::jsonb END) WITH ORDINALITY a(action,n) WHERE r.workspace_id=$1 AND r.actor_id=$2 AND r.report_day<$3::date AND r.engine='ai' AND r.document->'config'->>'observationVersion'='3' AND r.document->>'state' IN ('running','succeeded') AND a.action->>'status' IN ('proposed','accepted','in_progress') ORDER BY r.report_day,r.created_at,r.id,a.n LIMIT $4`, p.WorkspaceID, p.UserID, beforeDay, limit+1)
	if err != nil {
		return out, gaps, err
	}
	defer rows.Close()
	for rows.Next() {
		var item CouncilCarryoverAction
		var raw []byte
		if err = rows.Scan(&item.ReportID, &item.Day, &raw); err != nil {
			return out, gaps, err
		}
		if err = json.Unmarshal(raw, &item.Action); err != nil {
			return out, gaps, err
		}
		// Carryover is context plus original identity, not a second execution
		// journal. Frozen source/plan and complete logs stay on the original row.
		item.Action = councilCarryoverActionView(item.Action)
		if len(out) == limit {
			gaps = append(gaps, fmt.Sprintf("未完成行动超过%d项；本次只冻结最早%d项，未展示部分仍保留在原日报", limit, limit))
			continue
		}
		out = append(out, item)
	}
	return out, gaps, rows.Err()
}

func councilCarryoverActionView(action CouncilAction) CouncilAction {
	view := func(ex CouncilActionExecution) CouncilActionExecution {
		ex.Sources, ex.SourceViews, ex.PlanJSON = nil, nil, nil
		if len(ex.Diff) > 4000 {
			ex.Diff = ex.Diff[:4000] + " [explicit excerpt; original retained]"
		}
		ex.Checks = append([]CouncilExecutionCheck{}, ex.Checks...)
		if len(ex.Checks) > 2 {
			ex.Checks = ex.Checks[:2]
		}
		for i := range ex.Checks {
			r := []rune(ex.Checks[i].Output)
			if len(r) > 400 {
				ex.Checks[i].Output = string(r[:400]) + " [explicit excerpt; original retained]"
			}
		}
		return ex
	}
	if action.Execution != nil {
		x := view(*action.Execution)
		action.Execution = &x
	}
	if len(action.ExecutionAttempts) > 3 {
		action.ExecutionAttempts = action.ExecutionAttempts[len(action.ExecutionAttempts)-3:]
	}
	action.ExecutionAttempts = append([]CouncilActionExecution{}, action.ExecutionAttempts...)
	for i := range action.ExecutionAttempts {
		action.ExecutionAttempts[i] = view(action.ExecutionAttempts[i])
	}
	return action
}

func councilExecutionReport(ctx context.Context, tx pgx.Tx, p Principal, reportID string) (CouncilReport, error) {
	var out CouncilReport
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT document FROM council_reports WHERE workspace_id=$1 AND actor_id=$2 AND id=$3 FOR UPDATE`, p.WorkspaceID, p.UserID, reportID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.E("not_found", "当前所有者没有这份原日报")
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	if out.Engine != "ai" || out.Config.ObservationVersion != 3 || !councilOneOf(out.State, "running", "succeeded") {
		return out, domain.E("conflict", "只有产品团队原日报的行动可以执行")
	}
	return out, nil
}

func councilExecutionAction(report *CouncilReport, actionID string) (*CouncilAction, error) {
	for i := range report.Actions {
		if report.Actions[i].ID == actionID {
			return &report.Actions[i], nil
		}
	}
	return nil, domain.E("not_found", "原日报中没有这项行动")
}

func saveCouncilExecutionReport(ctx context.Context, tx pgx.Tx, p Principal, report *CouncilReport, now time.Time) error {
	report.Revision++
	report.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE council_reports SET revision=$4,document=$5,updated_at=$6 WHERE workspace_id=$1 AND actor_id=$2 AND id=$3`, p.WorkspaceID, p.UserID, report.ID, report.Revision, raw, now)
	return err
}

// Claim records a queued attempt before any developer Runtime dispatch. A
// failed/blocked attempt may continue under a new attempt on a later local day;
// running, unknown and successful attempts never authorize a second dispatch.
func (s *Store) ClaimCouncilActionExecution(ctx context.Context, p Principal, reportID, actionID, executionID string, expectedRevision int64, now time.Time) (CouncilAction, bool, error) {
	var empty CouncilAction
	if !domain.ValidID(reportID) || !domain.ValidID(actionID) || !domain.ValidID(executionID) || expectedRevision < 1 {
		return empty, false, councilInvalid("原行动、执行身份或修订号无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return empty, false, err
	}
	defer tx.Rollback(ctx)
	if err = councilAccess(ctx, tx, p, true); err != nil {
		return empty, false, err
	}
	report, err := councilExecutionReport(ctx, tx, p, reportID)
	if err != nil {
		return empty, false, err
	}
	action, err := councilExecutionAction(&report, actionID)
	if err != nil {
		return empty, false, err
	}
	if action.Execution != nil && action.Execution.ID == executionID {
		return *action, false, nil
	}
	if action.Execution != nil && !councilOneOf(action.Execution.State, "failed", "blocked") {
		return *action, false, nil
	}
	if action.Revision != expectedRevision {
		return *action, false, domain.E("conflict", "原行动已改变，请回读原记录")
	}
	if !councilActionContinuable(*action) {
		return *action, false, domain.E("conflict", "原行动已暂停、延后或结束，不能自动继续")
	}
	cfg, err := councilConfig(ctx, tx, p)
	if err != nil {
		return *action, false, err
	}
	if cfg.ObservationVersion != 3 || !cfg.AIEnabled || !cfg.ExecutionEnabled {
		return *action, false, domain.E("forbidden", "产品团队执行未启用，原行动保持")
	}
	if previous := action.Execution; previous != nil {
		last, e := time.Parse(time.RFC3339Nano, previous.UpdatedAt)
		lastDay, _ := CouncilDay(cfg, last)
		nowDay, _ := CouncilDay(cfg, now)
		if e != nil || lastDay == "" || nowDay <= lastDay || len(action.ExecutionAttempts) >= 32 {
			return *action, false, domain.E("conflict", "失败或阻碍仅在下一当地日继续，旧执行回执必须保留")
		}
		action.ExecutionAttempts = append(action.ExecutionAttempts, *previous)
	}
	action.Execution = &CouncilActionExecution{ID: executionID, State: "queued", ChangedFiles: []string{}, Checks: []CouncilExecutionCheck{}, UpdatedAt: now.UTC().Format(time.RFC3339Nano)}
	action.Revision++
	if err = saveCouncilExecutionReport(ctx, tx, p, &report, now); err != nil {
		return *action, false, err
	}
	return *action, true, tx.Commit(ctx)
}

func validateCouncilExecution(execution CouncilActionExecution) error {
	if len(execution.SourceViews) > 24 {
		return councilInvalid("源码节选范围超限")
	}
	for _, view := range execution.SourceViews {
		if !councilExecutionRelativePath(view.Path) || view.StartLine < 1 || view.EndLine < view.StartLine || view.EndLine-view.StartLine >= 200 {
			return councilInvalid("源码节选须为最多200行的固定范围")
		}
	}
	if len(execution.Diff) > 65536 || (execution.WorktreeRef != "" && execution.WorktreeRef != execution.ID) {
		return councilInvalid("差异回执超限或隔离副本引用无效")
	}
	if !domain.ValidID(execution.ID) || !councilOneOf(execution.State, "queued", "running", "succeeded", "failed", "blocked", "unknown") || (execution.RunID != "" && !domain.ValidID(execution.RunID)) || (execution.SchedulerReportID != "" && !domain.ValidID(execution.SchedulerReportID)) || execution.Step < 0 || execution.Step > 6 || len(execution.RunIDs) > 6 || len(execution.Sources) > 24 || len(execution.PlanJSON) > 524288 || len(execution.ChangedFiles) > 100 || len(execution.Checks) > 16 || utf8.RuneCountInString(execution.Error) > 4000 {
		return councilInvalid("执行回执身份、状态或范围无效")
	}
	if len(execution.PlanJSON) > 0 && !json.Valid(execution.PlanJSON) {
		return councilInvalid("执行计划必须是有效JSON")
	}
	seenRun := map[string]bool{}
	for _, runID := range execution.RunIDs {
		if !domain.ValidID(runID) || seenRun[runID] {
			return councilInvalid("执行步骤必须保留各自唯一的原Run身份")
		}
		seenRun[runID] = true
	}
	sourceBytes := 0
	seenSources := map[string]bool{}
	for _, source := range execution.Sources {
		digest, err := hex.DecodeString(source.SHA256)
		actual := sha256.Sum256([]byte(source.Content))
		sourceBytes += len(source.Content)
		if !councilExecutionRelativePath(source.Path) || seenSources[source.Path] || err != nil || len(digest) != 32 || !strings.EqualFold(source.SHA256, hex.EncodeToString(actual[:])) || len(source.Content) > 65536 || sourceBytes > 524288 {
			return councilInvalid("执行源文件身份或总范围无效")
		}
		seenSources[source.Path] = true
	}
	if execution.PlanHash != "" {
		digest, err := hex.DecodeString(execution.PlanHash)
		if err != nil || len(digest) != 32 {
			return councilInvalid("执行计划摘要无效")
		}
	}
	seen := map[string]bool{}
	for _, file := range execution.ChangedFiles {
		if !councilExecutionRelativePath(file) || seen[file] {
			return councilInvalid("执行文件只能是唯一的仓库相对路径")
		}
		seen[file] = true
	}
	for _, check := range execution.Checks {
		if strings.TrimSpace(check.Name) == "" || utf8.RuneCountInString(check.Name) > 120 || utf8.RuneCountInString(check.Output) > 16384 {
			return councilInvalid("检查回执名称或输出超限")
		}
		if execution.State == "succeeded" && check.ExitCode != 0 {
			return councilInvalid("失败检查不能登记为执行成功")
		}
	}
	if execution.State == "succeeded" && len(execution.Checks) == 0 {
		return councilInvalid("执行成功必须有实际检查回执")
	}
	return nil
}

func councilExecutionRelativePath(file string) bool {
	return file != "" && len(file) <= 512 && file == path.Clean(file) && !path.IsAbs(file) && file != ".." && !strings.HasPrefix(file, "../") && !strings.ContainsAny(file, "\\:\x00")
}

func councilExecutionTransition(old, next CouncilActionExecution) error {
	if len(next.SourceViews) < len(old.SourceViews) {
		return domain.E("conflict", "已经读取的源码范围不能删除")
	}
	for i, view := range old.SourceViews {
		if next.SourceViews[i] != view {
			return domain.E("conflict", "原源码节选范围不能改写")
		}
	}
	if old.ID != next.ID || (old.RunID != "" && old.RunID != next.RunID) || (old.SchedulerReportID != "" && old.SchedulerReportID != next.SchedulerReportID) || (old.PlanHash != "" && old.PlanHash != next.PlanHash) {
		return domain.E("conflict", "执行身份、原Run或计划摘要不能改变")
	}
	if next.Step < old.Step || len(next.RunIDs) < len(old.RunIDs) || len(next.Sources) < len(old.Sources) || len(old.PlanJSON) > 0 && string(old.PlanJSON) != string(next.PlanJSON) {
		return domain.E("conflict", "执行步骤、源材料和冻结计划不能回退或改写")
	}
	for i, runID := range old.RunIDs {
		if next.RunIDs[i] != runID {
			return domain.E("conflict", "执行步骤的原Run身份不能替换")
		}
	}
	for i, source := range old.Sources {
		if next.Sources[i] != source {
			return domain.E("conflict", "已经读取的执行源码不能改写")
		}
	}
	if councilOneOf(old.State, "succeeded", "failed", "blocked", "unknown") {
		old.UpdatedAt, next.UpdatedAt = "", ""
		if !reflect.DeepEqual(old, next) {
			return domain.E("conflict", "原执行终态只能回读，不可改写或重派")
		}
	}
	if old.State == "running" && next.State == "queued" {
		return domain.E("conflict", "已经开工的执行不能退回排队")
	}
	return nil
}

// Save records actual execution output against the original action revision.
// It never changes the owner's action disposition: pause/reject/verify remain
// authoritative, including when a previously dispatched check finishes late.
func (s *Store) SaveCouncilActionExecution(ctx context.Context, p Principal, reportID, actionID string, expectedRevision int64, execution CouncilActionExecution, now time.Time) (CouncilAction, error) {
	var empty CouncilAction
	if !domain.ValidID(reportID) || !domain.ValidID(actionID) || expectedRevision < 1 {
		return empty, councilInvalid("原行动或修订号无效")
	}
	if err := validateCouncilExecution(execution); err != nil {
		return empty, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	if err = councilAccess(ctx, tx, p, true); err != nil {
		return empty, err
	}
	report, err := councilExecutionReport(ctx, tx, p, reportID)
	if err != nil {
		return empty, err
	}
	action, err := councilExecutionAction(&report, actionID)
	if err != nil {
		return empty, err
	}
	if action.Execution == nil {
		return *action, domain.E("conflict", "执行尚未持久认领，不能直接登记结果")
	}
	if err = councilExecutionTransition(*action.Execution, execution); err != nil {
		return *action, err
	}
	prior, replay := *action.Execution, execution
	prior.UpdatedAt, replay.UpdatedAt = "", ""
	if reflect.DeepEqual(prior, replay) {
		return *action, nil
	}
	if action.Revision != expectedRevision {
		return *action, domain.E("conflict", "原行动已改变，请回读后保存同一执行回执")
	}
	execution.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	action.Execution = &execution
	if execution.State == "running" && councilOneOf(action.Status, "proposed", "accepted") {
		previous := action.Status
		action.Status = "in_progress"
		action.History = append(action.History, CouncilActionEvent{From: previous, To: "in_progress", Verification: "原开发执行已启动；实际差异和检查另存回执，仍待合入审核", ActorID: p.UserID, ChangedAt: now.UTC().Format(time.RFC3339Nano)})
	}
	action.Revision++
	if err = saveCouncilExecutionReport(ctx, tx, p, &report, now); err != nil {
		return *action, err
	}
	return *action, tx.Commit(ctx)
}
