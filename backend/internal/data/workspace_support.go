package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/mail"
	"orafo/internal/domain"
	"strings"
	"time"
	"unicode/utf8"
)

type SupportChannels struct {
	Email         string `json:"email"`
	BusinessEmail string `json:"businessEmail"`
	Revision      int64  `json:"revision"`
}

func validSupportEmail(v string) bool {
	if v == "" {
		return true
	}
	a, e := mail.ParseAddress(v)
	return e == nil && a.Address == v && len(v) <= 254 && !strings.ContainsAny(v, "\r\n")
}
func (s *Store) SupportChannels(ctx context.Context, p Principal) (out SupportChannels, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = supportMember(ctx, tx, p, false); err != nil {
		return out, err
	}
	err = tx.QueryRow(ctx, `SELECT email,business_email,revision FROM workspace_support_channels WHERE workspace_id=$1`, p.WorkspaceID).Scan(&out.Email, &out.BusinessEmail, &out.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return out, err
}
func (s *Store) SaveSupportChannels(ctx context.Context, p Principal, in SupportChannels) (SupportChannels, error) {
	in.Email = strings.TrimSpace(in.Email)
	in.BusinessEmail = strings.TrimSpace(in.BusinessEmail)
	if !validSupportEmail(in.Email) || !validSupportEmail(in.BusinessEmail) || in.Revision < 0 {
		return in, domain.E("invalid_argument", "请填写有效邮箱地址，也可以留空")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return in, e
	}
	defer tx.Rollback(ctx)
	if p.TokenScope == "read" {
		return in, domain.E("forbidden", "只读凭据不能配置联系渠道")
	}
	if e = supportMember(ctx, tx, p, true); e != nil {
		return in, e
	}
	if _, e = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); e != nil {
		return in, e
	}
	var revision int64
	e = tx.QueryRow(ctx, `SELECT revision FROM workspace_support_channels WHERE workspace_id=$1`, p.WorkspaceID).Scan(&revision)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return in, e
	}
	if revision != in.Revision {
		return in, domain.E("revision_conflict", "联系渠道已有更新，输入保留，请重新读取后核对")
	}
	e = tx.QueryRow(ctx, `INSERT INTO workspace_support_channels(workspace_id,email,business_email,updated_by) VALUES($1,$2,$3,$4) ON CONFLICT(workspace_id) DO UPDATE SET email=excluded.email,business_email=excluded.business_email,revision=workspace_support_channels.revision+1,updated_by=excluded.updated_by,updated_at=now() RETURNING revision`, p.WorkspaceID, in.Email, in.BusinessEmail, p.UserID).Scan(&in.Revision)
	if e != nil {
		return in, e
	}
	return in, tx.Commit(ctx)
}

type SupportProgress struct {
	OperationID string `json:"operationId"`
	FeedbackID  string `json:"feedbackId"`
	Revision    int64  `json:"revision"`
	State       string `json:"state"`
	Reply       string `json:"reply"`
	UpdatedAt   string `json:"updatedAt"`
}
type SupportProgressInput struct {
	OperationID      string `json:"operationId"`
	FeedbackID       string `json:"feedbackId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	State            string `json:"state"`
	Reply            string `json:"reply"`
}

func scanSupportProgress(row pgx.Row) (out SupportProgress, e error) {
	var at time.Time
	e = row.Scan(&out.OperationID, &out.FeedbackID, &out.Revision, &out.State, &out.Reply, &at)
	out.UpdatedAt = at.UTC().Format(time.RFC3339Nano)
	return
}

const supportProgressColumns = `operation_id::text,feedback_id::text,revision,state,reply,created_at`

func supportProgressFor(ctx context.Context, tx pgx.Tx, workspace string, items []SupportFeedback) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	rows, e := tx.Query(ctx, `SELECT DISTINCT ON(feedback_id) `+supportProgressColumns+` FROM support_feedback_progress_events WHERE workspace_id=$1 AND feedback_id::text=ANY($2::text[]) ORDER BY feedback_id,revision DESC`, workspace, ids)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		progress, e := scanSupportProgress(rows)
		if e != nil {
			return e
		}
		for i := range items {
			if items[i].ID == progress.FeedbackID {
				items[i].Processing = &progress
				break
			}
		}
	}
	return rows.Err()
}
func (s *Store) SaveSupportProgress(ctx context.Context, p Principal, in SupportProgressInput) (out SupportProgress, e error) {
	if !domain.ValidID(in.OperationID) || !domain.ValidID(in.FeedbackID) || in.ExpectedRevision < 0 || !utf8.ValidString(in.Reply) || strings.ContainsRune(in.Reply, '\x00') || utf8.RuneCountInString(in.Reply) > 6000 {
		return out, domain.E("invalid_argument", "反馈处理参数无效")
	}
	switch in.State {
	case "received", "processing", "needs_information", "resolved":
	default:
		return out, domain.E("invalid_argument", "反馈处理状态无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if p.TokenScope == "read" {
		return out, domain.E("forbidden", "只读凭据不能处理反馈")
	}
	if e = supportMember(ctx, tx, p, true); e != nil {
		return out, e
	}
	var feedback string
	e = tx.QueryRow(ctx, `SELECT id::text FROM support_feedback WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, p.WorkspaceID, in.FeedbackID).Scan(&feedback)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "反馈不存在或无权处理")
	}
	if e != nil {
		return out, e
	}
	out, e = scanSupportProgress(tx.QueryRow(ctx, `SELECT `+supportProgressColumns+` FROM support_feedback_progress_events WHERE workspace_id=$1 AND operation_id=$2 AND actor_id=$3`, p.WorkspaceID, in.OperationID, p.UserID))
	if e == nil {
		if out.FeedbackID != in.FeedbackID || out.Revision != in.ExpectedRevision+1 || out.State != in.State || out.Reply != in.Reply {
			return out, domain.E("conflict", "原处理编号不能用于不同内容")
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT coalesce(max(revision),0) FROM support_feedback_progress_events WHERE workspace_id=$1 AND feedback_id=$2`, p.WorkspaceID, in.FeedbackID).Scan(&revision); e != nil {
		return out, e
	}
	if revision != in.ExpectedRevision {
		return out, domain.E("revision_conflict", "反馈已有新的处理记录，请重新核对，输入已保留")
	}
	out, e = scanSupportProgress(tx.QueryRow(ctx, `INSERT INTO support_feedback_progress_events(operation_id,workspace_id,feedback_id,actor_id,revision,state,reply) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING `+supportProgressColumns, in.OperationID, p.WorkspaceID, in.FeedbackID, p.UserID, revision+1, in.State, in.Reply))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ReadSupportProgress(ctx context.Context, p Principal, id string) (out SupportProgress, e error) {
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "原处理编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = supportMember(ctx, tx, p, true); e != nil {
		return out, e
	}
	out, e = scanSupportProgress(tx.QueryRow(ctx, `SELECT `+supportProgressColumns+` FROM support_feedback_progress_events WHERE workspace_id=$1 AND operation_id=$2 AND actor_id=$3`, p.WorkspaceID, id, p.UserID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "原处理回执尚未找到")
	}
	return out, e
}
