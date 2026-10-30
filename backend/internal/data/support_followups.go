package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
	"time"
	"unicode/utf8"
)

type SupportFollowup struct {
	OperationID string `json:"operationId"`
	FeedbackID  string `json:"feedbackId"`
	Body        string `json:"body"`
	ActorID     string `json:"actorId"`
	CreatedAt   string `json:"createdAt"`
}

func supportThreadAccess(ctx context.Context, tx pgx.Tx, p Principal, id string) error {
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "原反馈编号无效")
	}
	if e := supportMember(ctx, tx, p, false); e != nil {
		return e
	}
	var found string
	e := tx.QueryRow(ctx, `SELECT f.id::text FROM support_feedback f JOIN memberships m ON m.workspace_id=f.workspace_id AND m.user_id=$2 AND m.disabled_at IS NULL WHERE f.workspace_id=$1 AND f.id=$3 AND (f.user_id=$2 OR m.role='owner') FOR SHARE OF f`, p.WorkspaceID, p.UserID, id).Scan(&found)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "原反馈不存在或无权读取")
	}
	return e
}
func scanSupportFollowup(row pgx.Row) (out SupportFollowup, e error) {
	var at time.Time
	e = row.Scan(&out.OperationID, &out.FeedbackID, &out.Body, &out.ActorID, &at)
	out.CreatedAt = at.UTC().Format(time.RFC3339Nano)
	return
}

const supportFollowupColumns = `operation_id::text,feedback_id::text,body,actor_id::text,created_at`

func (s *Store) SupportFollowups(ctx context.Context, p Principal, id, operation string) ([]SupportFollowup, error) {
	if operation != "" && !domain.ValidID(operation) {
		return nil, domain.E("invalid_argument", "原补充编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = supportThreadAccess(ctx, tx, p, id); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT `+supportFollowupColumns+` FROM support_feedback_followups WHERE workspace_id=$1 AND feedback_id=$2 AND ($3::text='' OR operation_id=NULLIF($3,'')::uuid) ORDER BY created_at DESC,operation_id DESC LIMIT 100`, p.WorkspaceID, id, operation)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []SupportFollowup{}
	for rows.Next() {
		item, e := scanSupportFollowup(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s *Store) AddSupportFollowup(ctx context.Context, p Principal, in SupportFollowup) (out SupportFollowup, e error) {
	if !domain.ValidID(in.OperationID) || !utf8.ValidString(in.Body) || strings.TrimSpace(in.Body) == "" || strings.ContainsRune(in.Body, '\x00') || utf8.RuneCountInString(in.Body) > 6000 {
		return out, domain.E("invalid_argument", "补充说明须为1至6000字及有效原编号")
	}
	if p.TokenScope == "read" {
		return out, domain.E("forbidden", "只读凭据不能补充反馈")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = supportThreadAccess(ctx, tx, p, in.FeedbackID); e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('orafo-support-followup'),hashtext($1))`, in.OperationID)
	if e != nil {
		return out, e
	}
	out, e = scanSupportFollowup(tx.QueryRow(ctx, `SELECT `+supportFollowupColumns+` FROM support_feedback_followups WHERE operation_id=$1`, in.OperationID))
	if e == nil {
		if out.FeedbackID != in.FeedbackID || out.ActorID != p.UserID || out.Body != in.Body {
			return out, domain.E("conflict", "原补充编号不能用于不同内容")
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out, e = scanSupportFollowup(tx.QueryRow(ctx, `INSERT INTO support_feedback_followups(operation_id,workspace_id,feedback_id,actor_id,body) VALUES($1,$2,$3,$4,$5) RETURNING `+supportFollowupColumns, in.OperationID, p.WorkspaceID, in.FeedbackID, p.UserID, in.Body))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
