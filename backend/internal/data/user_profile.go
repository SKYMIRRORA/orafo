package data

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type UserProfile struct {
	UserID      string     `json:"userId"`
	LoginName   string     `json:"loginName"`
	DisplayName string     `json:"displayName"`
	Revision    int64      `json:"revision"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}
type UserProfileInput struct {
	DisplayName      string `json:"displayName"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

func validateUserProfile(in UserProfileInput) (UserProfileInput, error) {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !utf8.ValidString(in.DisplayName) || utf8.RuneCountInString(in.DisplayName) < 1 || utf8.RuneCountInString(in.DisplayName) > 40 || in.ExpectedRevision < 0 {
		return in, domain.E("invalid_argument", "显示名称需要1至40个字符，资料版本必须有效")
	}
	for _, r := range in.DisplayName {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return in, domain.E("invalid_argument", "显示名称不能包含换行或不可见控制字符")
		}
	}
	return in, nil
}

// UserProfile reads only the authenticated user's personal display name. The
// legacy login name remains immutable through this independent profile API.
func (s *Store) UserProfile(ctx context.Context, p Principal) (UserProfile, error) {
	var out UserProfile
	e := s.Pool.QueryRow(ctx, `SELECT u.id::text,u.name,COALESCE(p.display_name,u.name),COALESCE(p.revision,0),p.updated_at FROM users u JOIN memberships m ON m.user_id=u.id AND m.workspace_id=$2 AND m.disabled_at IS NULL LEFT JOIN user_profiles p ON p.user_id=u.id WHERE u.id=$1`, p.UserID, p.WorkspaceID).Scan(&out.UserID, &out.LoginName, &out.DisplayName, &out.Revision, &out.UpdatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("forbidden", "当前账户无权读取这份个人资料")
	}
	return out, e
}

func (s *Store) UpdateUserProfile(ctx context.Context, p Principal, input UserProfileInput) (UserProfile, error) {
	if p.TokenScope != "" {
		return UserProfile{}, domain.E("forbidden", "请使用本人登录会话修改个人资料")
	}
	in, e := validateUserProfile(input)
	if e != nil {
		return UserProfile{}, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return UserProfile{}, e
	}
	defer tx.Rollback(ctx)
	out := UserProfile{UserID: p.UserID}
	// Lock the user's stable identity and active membership before checking CAS;
	// different workspaces cannot bypass the shared personal-profile revision.
	e = tx.QueryRow(ctx, `SELECT u.name FROM users u JOIN memberships m ON m.user_id=u.id AND m.workspace_id=$2 AND m.disabled_at IS NULL WHERE u.id=$1 FOR UPDATE OF u,m`, p.UserID, p.WorkspaceID).Scan(&out.LoginName)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("forbidden", "当前账户无权修改这份个人资料")
	}
	if e != nil {
		return out, e
	}
	var revision int64
	e = tx.QueryRow(ctx, `SELECT revision FROM user_profiles WHERE user_id=$1`, p.UserID).Scan(&revision)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if revision != in.ExpectedRevision {
		return out, &domain.Error{Code: "revision_conflict", Message: "显示名称已在其他页面修改，请核对最新资料后再保存", CurrentRevision: revision}
	}
	out.DisplayName = in.DisplayName
	out.Revision = revision + 1
	var updated time.Time
	e = tx.QueryRow(ctx, `INSERT INTO user_profiles(user_id,display_name,revision) VALUES($1,$2,$3) ON CONFLICT(user_id) DO UPDATE SET display_name=EXCLUDED.display_name,revision=EXCLUDED.revision,updated_at=now() RETURNING updated_at`, p.UserID, out.DisplayName, out.Revision).Scan(&updated)
	if e != nil {
		return out, e
	}
	out.UpdatedAt = &updated
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, nil
}
