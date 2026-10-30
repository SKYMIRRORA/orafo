package data

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type SupportFeedbackInput struct {
	RequestID string `json:"requestId"`
	Category  string `json:"category"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Contact   string `json:"contact,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
}

type SupportFeedback struct {
	SupportFeedbackInput
	ID         string           `json:"id"`
	UserID     string           `json:"userId"`
	Status     string           `json:"status"`
	CreatedAt  string           `json:"createdAt"`
	Processing *SupportProgress `json:"processing,omitempty"`
}

type SupportFeedbackList struct {
	Items      []SupportFeedback `json:"items"`
	Truncated  bool              `json:"truncated"`
	NextCursor string            `json:"nextCursor"`
}

// SupportFeedbackCursor is an opaque keyset over (created_at, id) descending.
// R-1029-02 W14: members can keep reading earlier feedback without a skip/offset.
type SupportFeedbackCursor struct {
	CreatedAt time.Time
	ID        string
	Query     string
}

func (s *Store) encodeSupportFeedbackCursor(c SupportFeedbackCursor) string {
	if c.CreatedAt.IsZero() || c.ID == "" {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID))
}

func ParseSupportFeedbackCursor(raw string) (SupportFeedbackCursor, error) {
	var cursor SupportFeedbackCursor
	if raw == "" {
		return cursor, nil
	}
	if len(raw) > 256 {
		return cursor, domain.E("invalid_argument", "反馈分页游标无效")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return cursor, domain.E("invalid_argument", "反馈分页游标无效")
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 || !domain.ValidID(parts[1]) {
		return cursor, domain.E("invalid_argument", "反馈分页游标无效")
	}
	at, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return cursor, domain.E("invalid_argument", "反馈分页游标无效")
	}
	cursor.CreatedAt = at.UTC()
	cursor.ID = parts[1]
	return cursor, nil
}

func normalizeSupportFeedback(in SupportFeedbackInput) (SupportFeedbackInput, error) {
	in.RequestID = strings.ToLower(in.RequestID)
	in.ProjectID = strings.ToLower(in.ProjectID)
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	in.Contact = strings.TrimSpace(in.Contact)
	if !domain.ValidID(in.RequestID) || (in.ProjectID != "" && !domain.ValidID(in.ProjectID)) {
		return in, domain.E("invalid_argument", "反馈请求或工程编号无效")
	}
	switch in.Category {
	case "bug", "idea", "billing", "other", "business":
	default:
		return in, domain.E("invalid_argument", "请选择有效的反馈类型")
	}
	for _, field := range []struct {
		value    string
		max      int
		required bool
	}{{in.Title, 120, true}, {in.Body, 6000, true}, {in.Contact, 200, false}} {
		if !utf8.ValidString(field.value) || strings.ContainsRune(field.value, '\x00') || utf8.RuneCountInString(field.value) > field.max || (field.required && field.value == "") {
			return in, domain.E("invalid_argument", "反馈标题、说明或联系方式为空、超限或含无效字符")
		}
	}
	return in, nil
}

func supportMember(ctx context.Context, tx pgx.Tx, p Principal, owner bool) error {
	if !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) {
		return domain.E("forbidden", "反馈身份无效")
	}
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (role != "owner" && role != "editor" && role != "reviewer" && role != "viewer" || owner && role != "owner")) {
		return domain.E("forbidden", "当前成员无权查看这些反馈")
	}
	return err
}

const supportFeedbackColumns = `id::text,user_id::text,request_id::text,category,title,body,contact,coalesce(project_id::text,''),status,created_at`

func scanSupportFeedback(row pgx.Row) (SupportFeedback, error) {
	var out SupportFeedback
	var stamp time.Time
	err := row.Scan(&out.ID, &out.UserID, &out.RequestID, &out.Category, &out.Title, &out.Body, &out.Contact, &out.ProjectID, &out.Status, &stamp)
	out.CreatedAt = stamp.UTC().Format(time.RFC3339Nano)
	return out, err
}

func (s *Store) CreateSupportFeedback(ctx context.Context, p Principal, input SupportFeedbackInput, now time.Time) (out SupportFeedback, created bool, err error) {
	in, err := normalizeSupportFeedback(input)
	if err != nil {
		return out, false, err
	}
	if p.TokenScope == "read" {
		return out, false, domain.E("forbidden", "只读密钥不能提交反馈")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, false, err
	}
	defer tx.Rollback(ctx)
	if err = supportMember(ctx, tx, p, false); err != nil {
		return out, false, err
	}
	// Serialize concurrent retries of this member's original request, without locking unrelated submissions.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('orafo-support-feedback'),hashtext($1))`, p.WorkspaceID+":"+p.UserID+":"+in.RequestID); err != nil {
		return out, false, err
	}
	out, err = scanSupportFeedback(tx.QueryRow(ctx, `SELECT `+supportFeedbackColumns+` FROM support_feedback WHERE workspace_id=$1 AND user_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, in.RequestID))
	if err == nil {
		if out.SupportFeedbackInput != in {
			return out, false, domain.E("conflict", "这次反馈已保存；原请求编号不能用于不同内容")
		}
		err = tx.Commit(ctx)
		return out, false, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, false, err
	}
	if in.ProjectID != "" {
		var id string
		err = tx.QueryRow(ctx, `SELECT id::text FROM projects WHERE id=$1 AND workspace_id=$2 FOR KEY SHARE`, in.ProjectID, p.WorkspaceID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, false, domain.E("not_found", "工程不存在或无权访问")
		}
		if err != nil {
			return out, false, err
		}
	}
	out, err = scanSupportFeedback(tx.QueryRow(ctx, `INSERT INTO support_feedback(id,workspace_id,user_id,request_id,category,title,body,contact,project_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,'')::uuid,$10) RETURNING `+supportFeedbackColumns, domain.ID(), p.WorkspaceID, p.UserID, in.RequestID, in.Category, in.Title, in.Body, in.Contact, in.ProjectID, now.UTC()))
	if err != nil {
		return out, false, err
	}
	err = tx.Commit(ctx)
	return out, true, err
}

func (s *Store) ListSupportFeedback(ctx context.Context, p Principal, manage bool, cursors ...SupportFeedbackCursor) (out SupportFeedbackList, err error) {
	out.Items = []SupportFeedback{}
	var cursor SupportFeedbackCursor
	if len(cursors) > 0 {
		cursor = cursors[0]
	}
	cursor.Query = strings.TrimSpace(cursor.Query)
	if len(cursors) > 1 || !utf8.ValidString(cursor.Query) || strings.ContainsRune(cursor.Query, '\x00') || utf8.RuneCountInString(cursor.Query) > 120 {
		return out, domain.E("invalid_argument", "反馈搜索条件无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = supportMember(ctx, tx, p, manage); err != nil {
		return out, err
	}
	var beforeAt any
	var beforeID any
	if !cursor.CreatedAt.IsZero() {
		beforeAt = cursor.CreatedAt
		beforeID = cursor.ID
	}
	rows, err := tx.Query(ctx, `SELECT `+supportFeedbackColumns+` FROM support_feedback WHERE workspace_id=$1 AND ($3::boolean OR user_id=$2::uuid) AND ($4::timestamptz IS NULL OR created_at < $4::timestamptz OR (created_at = $4::timestamptz AND id < $5::uuid)) AND ($6::text='' OR strpos(lower(title||' '||body||' '||id::text),lower($6))>0) ORDER BY created_at DESC,id DESC LIMIT 101`, p.WorkspaceID, p.UserID, manage, beforeAt, beforeID, cursor.Query)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		item, e := scanSupportFeedback(rows)
		if e != nil {
			rows.Close()
			return out, e
		}
		out.Items = append(out.Items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Items) > 100 {
		out.Truncated = true
		out.Items = out.Items[:100]
		// The cursor marks the oldest RETURNED row; the discarded 101st row
		// must still be older than it or the next page would skip it.
		last := out.Items[len(out.Items)-1]
		if at, e := time.Parse(time.RFC3339Nano, last.CreatedAt); e == nil {
			out.NextCursor = s.encodeSupportFeedbackCursor(SupportFeedbackCursor{CreatedAt: at, ID: last.ID})
		}
	}
	if err = supportProgressFor(ctx, tx, p.WorkspaceID, out.Items); err != nil {
		return out, err
	}
	err = tx.Commit(ctx)
	return out, err
}

func (s *Store) RecoverSupportFeedback(ctx context.Context, p Principal, requestID string) (out SupportFeedback, err error) {
	if !domain.ValidID(requestID) {
		return out, domain.E("invalid_argument", "反馈请求编号无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = supportMember(ctx, tx, p, false); err != nil {
		return out, err
	}
	out, err = scanSupportFeedback(tx.QueryRow(ctx, `SELECT `+supportFeedbackColumns+` FROM support_feedback WHERE workspace_id=$1 AND user_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, requestID))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.E("not_found", "未查到这次反馈；请保留原内容和请求编号")
	}
	if err != nil {
		return out, err
	}
	err = tx.Commit(ctx)
	return out, err
}
