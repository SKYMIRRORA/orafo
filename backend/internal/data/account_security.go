package data

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"orafo/internal/domain"
)

type AccountSession struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
	Current     bool      `json:"current"`
}
type AccountSessions struct {
	Sessions  []AccountSession `json:"sessions"`
	Truncated bool             `json:"truncated"`
}
type ChangeOwnPassword struct {
	RequestID       string `json:"requestId"`
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}
type RevokeOwnSessions struct {
	RequestID       string `json:"requestId"`
	TargetSessionID string `json:"targetSessionId,omitempty"`
}
type AccountSecurityReceipt struct {
	RequestID       string `json:"requestId"`
	Kind            string `json:"kind"`
	RevokedSessions int64  `json:"revokedSessions"`
}

func accountSecuritySessionTx(ctx context.Context, tx pgx.Tx, p Principal, token string) (string, error) {
	if p.TokenScope != "" || len(token) < 20 {
		return "", domain.E("forbidden", "账户安全仅限本人的网页登录会话")
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM auth_sessions WHERE token_hash=$1 AND user_id=$2 AND workspace_id=$3 AND expires_at>now() FOR SHARE`, Hash(token), p.UserID, p.WorkspaceID).Scan(&id)
	if err == pgx.ErrNoRows {
		return "", domain.E("unauthenticated", "当前网页登录会话已失效")
	}
	if err != nil {
		return "", err
	}
	if err = authoringMember(ctx, tx, p); err != nil {
		return "", err
	}
	return id, nil
}
func (s *Store) OwnAccountSessions(ctx context.Context, p Principal, token string) (AccountSessions, error) {
	out := AccountSessions{Sessions: []AccountSession{}}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	current, err := accountSecuritySessionTx(ctx, tx, p, token)
	if err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text,workspace_id::text,created_at,expires_at FROM auth_sessions WHERE user_id=$1 AND expires_at>now() ORDER BY created_at DESC,id LIMIT 101`, p.UserID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var row AccountSession
		if err = rows.Scan(&row.ID, &row.WorkspaceID, &row.CreatedAt, &row.ExpiresAt); err != nil {
			return out, err
		}
		if len(out.Sessions) == 100 {
			out.Truncated = true
			break
		}
		row.Current = row.ID == current
		out.Sessions = append(out.Sessions, row)
	}
	return out, rows.Err()
}
func securityRequestHash(token string, input any) string {
	// The browser session secret is never stored in the database. A plain fast
	// password digest would enable offline guesses from a receipt-table dump.
	raw, _ := json.Marshal(input)
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}
func securityReceiptTx(ctx context.Context, tx pgx.Tx, p Principal, id, kind, hash string) (AccountSecurityReceipt, bool, error) {
	var out AccountSecurityReceipt
	var oldKind, oldHash string
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT kind,request_hash,response FROM account_security_commands WHERE actor_id=$1 AND request_id=$2`, p.UserID, id).Scan(&oldKind, &oldHash, &raw)
	if err == pgx.ErrNoRows {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	if kind != "" && (oldKind != kind || !hmac.Equal([]byte(oldHash), []byte(hash))) {
		return out, false, domain.E("conflict", "原安全请求号已用于其他内容或会话，请只读取原操作结果")
	}
	err = json.Unmarshal(raw, &out)
	return out, true, err
}
func (s *Store) OwnAccountSecurityReceipt(ctx context.Context, p Principal, token, id string) (AccountSecurityReceipt, error) {
	var out AccountSecurityReceipt
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "原安全请求号无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if _, err = accountSecuritySessionTx(ctx, tx, p, token); err != nil {
		return out, err
	}
	out, found, err := securityReceiptTx(ctx, tx, p, id, "", "")
	if err != nil {
		return out, err
	}
	if !found {
		return out, domain.E("not_found", "尚未读到本人原安全操作，请保留原编号核对")
	}
	return out, tx.Commit(ctx)
}
func saveSecurityReceipt(ctx context.Context, tx pgx.Tx, p Principal, session, hash string, out AccountSecurityReceipt) error {
	raw, _ := json.Marshal(out)
	_, err := tx.Exec(ctx, `INSERT INTO account_security_commands(actor_id,request_id,session_id,kind,request_hash,response) VALUES($1,$2,$3,$4,$5,$6)`, p.UserID, out.RequestID, session, out.Kind, hash, raw)
	return err
}
func (s *Store) claimAccountPasswordCheck(ctx context.Context, actor string) (bool, error) {
	var hits int
	err := s.Pool.QueryRow(ctx, `INSERT INTO account_password_checks(actor_id,hits,window_start) VALUES($1,1,now()) ON CONFLICT(actor_id) DO UPDATE SET hits=CASE WHEN account_password_checks.window_start<now()-interval '15 minutes' THEN 1 ELSE account_password_checks.hits+1 END,window_start=CASE WHEN account_password_checks.window_start<now()-interval '15 minutes' THEN now() ELSE account_password_checks.window_start END WHERE account_password_checks.hits<8 OR account_password_checks.window_start<now()-interval '15 minutes' RETURNING hits`, actor).Scan(&hits)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}
func (s *Store) ChangeOwnAccountPassword(ctx context.Context, p Principal, token string, in ChangeOwnPassword) (AccountSecurityReceipt, error) {
	out := AccountSecurityReceipt{RequestID: in.RequestID, Kind: "password"}
	if !domain.ValidID(in.RequestID) || len(in.CurrentPassword) < 1 || len(in.CurrentPassword) > 72 || len(in.NewPassword) < 10 || len(in.NewPassword) > 72 || in.NewPassword == in.CurrentPassword {
		return out, domain.E("invalid_argument", "请提供当前密码和不同的新密码；新密码须10至72字节")
	}
	// Check immutable original receipts before counting a new password attempt.
	check, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	if _, err = accountSecuritySessionTx(ctx, check, p, token); err != nil {
		check.Rollback(ctx)
		return out, err
	}
	hash := securityRequestHash(token, in)
	previous, found, err := securityReceiptTx(ctx, check, p, in.RequestID, "password", hash)
	check.Rollback(ctx)
	if err != nil {
		return out, err
	}
	if found {
		return previous, nil
	}
	allowed, err := s.claimAccountPasswordCheck(ctx, p.UserID)
	if err != nil {
		return out, err
	}
	if !allowed {
		return out, domain.E("rate_limited", "密码核对次数过多，请十五分钟后再试；原操作仍可只读查询")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var passwordHash string
	if err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1 FOR UPDATE`, p.UserID).Scan(&passwordHash); err != nil {
		return out, err
	}
	session, err := accountSecuritySessionTx(ctx, tx, p, token)
	if err != nil {
		return out, err
	}
	previous, found, err = securityReceiptTx(ctx, tx, p, in.RequestID, "password", hash)
	if err != nil {
		return out, err
	}
	if found {
		return previous, tx.Commit(ctx)
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(in.CurrentPassword)) != nil {
		return out, domain.E("invalid_argument", "当前密码核对失败，密码和其他网页登录未改变")
	}
	// Setup/Register use cost 12. Changing a password must never silently lower
	// the work factor of an existing stronger credential.
	cost, err := bcrypt.Cost([]byte(passwordHash))
	if err != nil {
		return out, err
	}
	if cost < 12 {
		cost = 12
	}
	nextHash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), cost)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, p.UserID, string(nextHash)); err != nil {
		return out, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1 AND id<>$2`, p.UserID, session)
	if err != nil {
		return out, err
	}
	out.RevokedSessions = tag.RowsAffected()
	if err = saveSecurityReceipt(ctx, tx, p, session, hash, out); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM account_password_checks WHERE actor_id=$1`, p.UserID); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) RevokeOtherOwnSessions(ctx context.Context, p Principal, token string, in RevokeOwnSessions) (AccountSecurityReceipt, error) {
	out := AccountSecurityReceipt{RequestID: in.RequestID, Kind: "revoke_sessions"}
	if !domain.ValidID(in.RequestID) || in.TargetSessionID != "" && !domain.ValidID(in.TargetSessionID) {
		return out, domain.E("invalid_argument", "原安全请求或目标会话编号无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var user string
	if err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id=$1 FOR UPDATE`, p.UserID).Scan(&user); err != nil {
		return out, err
	}
	session, err := accountSecuritySessionTx(ctx, tx, p, token)
	if err != nil {
		return out, err
	}
	hash := securityRequestHash(token, in)
	previous, found, err := securityReceiptTx(ctx, tx, p, in.RequestID, "revoke_sessions", hash)
	if err != nil {
		return out, err
	}
	if found {
		return previous, tx.Commit(ctx)
	}
	if in.TargetSessionID == session {
		return out, domain.E("invalid_argument", "当前会话请使用正常退出登录入口")
	}
	tag, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1 AND id<>$2 AND ($3='' OR id::text=$3)`, p.UserID, session, in.TargetSessionID)
	if err != nil {
		return out, err
	}
	out.RevokedSessions = tag.RowsAffected()
	if err = saveSecurityReceipt(ctx, tx, p, session, hash, out); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// The final gate is serialized with password change. A login whose bcrypt
// check used an older hash cannot create a session after that change commits.
func (s *Store) newPasswordSession(ctx context.Context, uid, wid, expectedHash string) (Session, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx)
	var current string
	if err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1 FOR UPDATE`, uid).Scan(&current); err != nil {
		return Session{}, err
	}
	if current != expectedHash {
		return Session{}, domain.E("unauthenticated", "密码已变化，请用当前密码重新登录")
	}
	if err = authoringMember(ctx, tx, Principal{UserID: uid, WorkspaceID: wid}); err != nil {
		return Session{}, err
	}
	token, csrf := randomToken(), randomToken()
	if _, err = tx.Exec(ctx, `INSERT INTO auth_sessions(id,user_id,workspace_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), uid, wid, Hash(token), csrf, time.Now().Add(SessionLifetime)); err != nil {
		return Session{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Session{}, err
	}
	out, err := s.Authenticate(ctx, token, false)
	out.Token = token
	return out, err
}

// Authentication may have finished before a concurrent password change or
// session revocation. Serialize the original browser proof and replacement
// session with those commands; a stale Principal alone cannot mint a login.
func (s *Store) switchOwnWorkspaceSession(ctx context.Context, p Principal, workspace, browserToken string) (Session, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx)
	var user string
	if err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE id=$1 FOR UPDATE`, p.UserID).Scan(&user); err != nil {
		return Session{}, err
	}
	if _, err = accountSecuritySessionTx(ctx, tx, p, browserToken); err != nil {
		return Session{}, err
	}
	var role string
	if err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, workspace, p.UserID).Scan(&role); err == pgx.ErrNoRows {
		return Session{}, domain.E("not_found", "工作区不存在或无权加入")
	} else if err != nil {
		return Session{}, err
	}
	token, csrf := randomToken(), randomToken()
	if _, err = tx.Exec(ctx, `INSERT INTO auth_sessions(id,user_id,workspace_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), p.UserID, workspace, Hash(token), csrf, time.Now().Add(SessionLifetime)); err != nil {
		return Session{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Session{}, err
	}
	out, err := s.Authenticate(ctx, token, false)
	out.Token = token
	return out, err
}
