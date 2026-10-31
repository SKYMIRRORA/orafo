package data

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const (
	botAcceptanceTitleMax   = 200
	botAcceptanceSummaryMax = 2000
	botAcceptanceReasonMax  = 2000
	botAcceptanceListLimit  = 200
)

// BotAcceptance is a creator-private pending-acceptance / decide row for #bot-admin/supervise.
// JSON uses camelCase matching bots registry. Not Decision/G-04; no bot↔bot messaging.
type BotAcceptance struct {
	ID        string    `json:"id"`
	BotID     string    `json:"botId"`
	TaskID    string    `json:"taskId,omitempty"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
}

// BotAcceptanceList is GET /bot-acceptances response. Empty lists use items:[] (never null).
type BotAcceptanceList struct {
	Items []BotAcceptance `json:"items"`
}

// RejectBotAcceptanceInput is optional POST …/reject body.
type RejectBotAcceptanceInput struct {
	Reason string `json:"reason"`
}

// InsertBotAcceptanceInput seeds a pending row (tests / internal producers). Not a public HTTP create.
type InsertBotAcceptanceInput struct {
	BotID   string
	TaskID  string
	Title   string
	Summary string
}

func botAcceptanceNotFound() error {
	return domain.E("not_found", "验收对象不存在或无权访问")
}

func normalizeRejectReason(reason string) (string, error) {
	out := strings.TrimSpace(reason)
	if utf8.RuneCountInString(out) > botAcceptanceReasonMax {
		return "", domain.E("invalid_argument", "拒绝原因过长")
	}
	return out, nil
}

func scanBotAcceptance(scanner interface {
	Scan(dest ...any) error
}) (BotAcceptance, error) {
	var (
		out     BotAcceptance
		taskID  *string
		summary *string
		reason  *string
	)
	err := scanner.Scan(&out.ID, &out.BotID, &taskID, &out.Title, &summary, &out.CreatedAt, &out.Status, &reason)
	if err != nil {
		return BotAcceptance{}, err
	}
	if taskID != nil {
		out.TaskID = *taskID
	}
	if summary != nil {
		out.Summary = *summary
	}
	if reason != nil {
		out.Reason = *reason
	}
	return out, nil
}

const botAcceptanceSelect = `
SELECT id::text, bot_id::text,
  CASE WHEN task_id IS NULL THEN NULL ELSE task_id::text END,
  title, summary, created_at, status, reason
FROM bot_acceptances`

// ListBotAcceptances returns creator-private acceptances for the current user filtered by status.
// Empty queue returns items:[] (200 at HTTP). status must be pending|accepted|rejected.
func (s *Store) ListBotAcceptances(ctx context.Context, p Principal, status string) (BotAcceptanceList, error) {
	out := BotAcceptanceList{Items: []BotAcceptance{}}
	status = strings.TrimSpace(status)
	if status != "pending" && status != "accepted" && status != "rejected" {
		return out, domain.E("invalid_argument", "status 无效")
	}
	if err := assertBotMembership(ctx, s.Pool, p); err != nil {
		return out, err
	}
	rows, err := s.Pool.Query(ctx, botAcceptanceSelect+`
WHERE workspace_id=$1 AND owner_user_id=$2 AND status=$3
ORDER BY created_at DESC, id DESC
LIMIT $4`, p.WorkspaceID, p.UserID, status, botAcceptanceListLimit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		item, e := scanBotAcceptance(rows)
		if e != nil {
			return BotAcceptanceList{Items: []BotAcceptance{}}, e
		}
		out.Items = append(out.Items, item)
	}
	return out, rows.Err()
}

// GetBotAcceptance returns one creator-private acceptance by id.
// Unowned / missing / invalid id → not_found (404). Membership denial → forbidden (403).
func (s *Store) GetBotAcceptance(ctx context.Context, p Principal, id string) (BotAcceptance, error) {
	out := BotAcceptance{}
	if !domain.ValidID(id) {
		return out, botAcceptanceNotFound()
	}
	if err := assertBotMembership(ctx, s.Pool, p); err != nil {
		return out, err
	}
	row := s.Pool.QueryRow(ctx, botAcceptanceSelect+`
WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3`, p.WorkspaceID, p.UserID, id)
	item, err := scanBotAcceptance(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BotAcceptance{}, botAcceptanceNotFound()
	}
	if err != nil {
		return BotAcceptance{}, err
	}
	return item, nil
}

func (s *Store) decideBotAcceptance(ctx context.Context, p Principal, id, want string, reason string) (BotAcceptance, error) {
	out := BotAcceptance{}
	if p.TokenScope == "read" {
		return out, domain.E("forbidden", "只读身份不能提交验收决定")
	}
	if !domain.ValidID(id) {
		return out, botAcceptanceNotFound()
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = assertBotMembership(ctx, tx, p); err != nil {
		return out, err
	}
	row := tx.QueryRow(ctx, botAcceptanceSelect+`
WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3
FOR UPDATE`, p.WorkspaceID, p.UserID, id)
	cur, err := scanBotAcceptance(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BotAcceptance{}, botAcceptanceNotFound()
	}
	if err != nil {
		return BotAcceptance{}, err
	}
	if cur.Status == want {
		// Idempotent replay of the same terminal decision (lost-response friendly).
		return cur, tx.Commit(ctx)
	}
	if cur.Status != "pending" {
		return out, domain.E("conflict", "该验收对象已有决定，不能再改")
	}
	var reasonVal any
	if want == "rejected" && reason != "" {
		reasonVal = reason
	}
	row = tx.QueryRow(ctx, `
UPDATE bot_acceptances
SET status=$4, reason=$5, decided_at=now()
WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3 AND status='pending'
RETURNING id::text, bot_id::text,
  CASE WHEN task_id IS NULL THEN NULL ELSE task_id::text END,
  title, summary, created_at, status, reason`,
		p.WorkspaceID, p.UserID, id, want, reasonVal,
	)
	item, err := scanBotAcceptance(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.E("conflict", "该验收对象状态已变更")
	}
	if err != nil {
		return BotAcceptance{}, err
	}
	return item, tx.Commit(ctx)
}

// AcceptBotAcceptance transitions pending → accepted (idempotent if already accepted).
func (s *Store) AcceptBotAcceptance(ctx context.Context, p Principal, id string) (BotAcceptance, error) {
	return s.decideBotAcceptance(ctx, p, id, "accepted", "")
}

// RejectBotAcceptance transitions pending → rejected (idempotent if already rejected).
func (s *Store) RejectBotAcceptance(ctx context.Context, p Principal, id string, in RejectBotAcceptanceInput) (BotAcceptance, error) {
	reason, err := normalizeRejectReason(in.Reason)
	if err != nil {
		return BotAcceptance{}, err
	}
	return s.decideBotAcceptance(ctx, p, id, "rejected", reason)
}

// InsertBotAcceptance inserts a pending acceptance for an owned bot (tests / internal). No HTTP create.
func (s *Store) InsertBotAcceptance(ctx context.Context, p Principal, in InsertBotAcceptanceInput) (BotAcceptance, error) {
	out := BotAcceptance{}
	title := strings.TrimSpace(in.Title)
	summary := strings.TrimSpace(in.Summary)
	taskID := strings.TrimSpace(in.TaskID)
	botID := strings.TrimSpace(in.BotID)
	if title == "" || utf8.RuneCountInString(title) > botAcceptanceTitleMax {
		return out, domain.E("invalid_argument", "验收标题无效")
	}
	if utf8.RuneCountInString(summary) > botAcceptanceSummaryMax {
		return out, domain.E("invalid_argument", "验收摘要过长")
	}
	if !domain.ValidID(botID) {
		return out, domain.E("invalid_argument", "botId 无效")
	}
	if taskID != "" && !domain.ValidID(taskID) {
		return out, domain.E("invalid_argument", "taskId 无效")
	}
	if err := assertBotMembership(ctx, s.Pool, p); err != nil {
		return out, err
	}
	// Creator-private: bot must be owned by current user.
	var owned bool
	err := s.Pool.QueryRow(ctx, `
SELECT true FROM bots WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3`,
		p.WorkspaceID, p.UserID, botID,
	).Scan(&owned)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, botNotFound()
	}
	if err != nil {
		return out, err
	}
	id := domain.ID()
	var summaryVal any
	if summary != "" {
		summaryVal = summary
	}
	var taskVal any
	if taskID != "" {
		taskVal = taskID
	}
	row := s.Pool.QueryRow(ctx, `
INSERT INTO bot_acceptances(id, workspace_id, owner_user_id, bot_id, task_id, title, summary, status)
VALUES($1,$2,$3,$4,$5,$6,$7,'pending')
RETURNING id::text, bot_id::text,
  CASE WHEN task_id IS NULL THEN NULL ELSE task_id::text END,
  title, summary, created_at, status, reason`,
		id, p.WorkspaceID, p.UserID, botID, taskVal, title, summaryVal,
	)
	item, err := scanBotAcceptance(row)
	if err != nil {
		return BotAcceptance{}, err
	}
	return item, nil
}
