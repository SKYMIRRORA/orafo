package data

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"orafo/internal/domain"
	"strings"
	"time"
)

type Session struct {
	Principal Principal  `json:"-"`
	Role      string     `json:"role"`
	Developer bool       `json:"developer"`
	User      domain.Row `json:"user"`
	Workspace domain.Row `json:"workspace"`
	CSRFToken string     `json:"csrfToken"`
	Token     string     `json:"-"`
}

// SessionLifetime is how long one browser login stays valid. The row is stored
// in PostgreSQL, so restarting the API or worker does not require a new login.
const SessionLifetime = 30 * 24 * time.Hour

func randomToken() string {
	b := make([]byte, 32)
	_, e := rand.Read(b)
	if e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func (s *Store) NeedsSetup(ctx context.Context) (bool, error) {
	var n int
	e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n == 0, e
}
func (s *Store) Setup(ctx context.Context, name, password string) (Session, error) {
	// Already-configured hosts must not pay bcrypt or open a setup transaction.
	needs, e := s.NeedsSetup(ctx)
	if e != nil {
		return Session{}, e
	}
	if !needs {
		return Session{}, domain.E("already_configured", "已完成账户初始化，请登录")
	}
	if len(password) < 10 || len(password) > 72 {
		return Session{}, domain.E("invalid_argument", "密码需要 10–72 字节")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return Session{}, domain.E("invalid_argument", "请输入显示名称")
	}
	key := strings.ToLower(name)
	// Same window as login/invite: count before bcrypt so a burst cannot hash together.
	allowed, e := s.claimLoginAttempt(ctx, key)
	if e != nil {
		return Session{}, e
	}
	if !allowed {
		return Session{}, domain.E("rate_limited", "尝试次数太多，请十五分钟后再试")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), 12)
	if e != nil {
		return Session{}, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return Session{}, e
	}
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(78294533)`)
	if e != nil {
		return Session{}, e
	}
	var n int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); e != nil {
		return Session{}, e
	}
	if n > 0 {
		return Session{}, domain.E("already_configured", "已完成账户初始化，请登录")
	}
	uid, wid := domain.ID(), domain.ID()
	_, e = tx.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,$2,$3)`, uid, name, string(hash))
	if e != nil {
		return Session{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,$2)`, wid, name+"的工作室")
	if e != nil {
		return Session{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), wid, uid)
	if e != nil {
		return Session{}, e
	}
	if _, e = tx.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key=$1`, key); e != nil {
		return Session{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Session{}, e
	}
	return s.newSession(ctx, uid, wid)
}

// Register creates an account and that person's own workspace. An invitation is
// optional: joining an existing workspace stays on AcceptInvitation.
func (s *Store) Register(ctx context.Context, name, password string) (Session, error) {
	if len(password) < 10 || len(password) > 72 {
		return Session{}, domain.E("invalid_argument", "密码需要 10–72 字节")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return Session{}, domain.E("invalid_argument", "请输入显示名称")
	}
	key := strings.ToLower(name)
	// Share the login/invite attempt window. Count before bcrypt.
	allowed, e := s.claimLoginAttempt(ctx, key)
	if e != nil {
		return Session{}, e
	}
	if !allowed {
		return Session{}, domain.E("rate_limited", "尝试次数太多，请十五分钟后再试")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), 12)
	if e != nil {
		return Session{}, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return Session{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower($1),812942))`, name); e != nil {
		return Session{}, e
	}
	var taken bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE lower(name)=lower($1))`, name).Scan(&taken); e != nil {
		return Session{}, e
	}
	if taken {
		return Session{}, domain.E("conflict", "这个账户名已经有人使用")
	}
	uid, wid := domain.ID(), domain.ID()
	if _, e = tx.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,$2,$3)`, uid, name, string(hash)); e != nil {
		return Session{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,$2)`, wid, name+"的工作室"); e != nil {
		return Session{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), wid, uid); e != nil {
		return Session{}, e
	}
	if _, e = tx.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key=$1`, key); e != nil {
		return Session{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Session{}, e
	}
	return s.newSession(ctx, uid, wid)
}

func (s *Store) Login(ctx context.Context, name, password string) (Session, error) {
	return s.LoginWorkspace(ctx, name, password, "")
}
func (s *Store) LoginWorkspace(ctx context.Context, name, password, workspaceID string) (Session, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || len(password) == 0 || len(password) > 72 {
		return Session{}, domain.E("unauthenticated", "名称或密码不正确")
	}
	key := strings.ToLower(name)
	// Count this attempt before bcrypt. A parallel burst must not all pass an
	// unlocked read and then hash together.
	allowed, e := s.claimLoginAttempt(ctx, key)
	if e != nil {
		return Session{}, e
	}
	if !allowed {
		return Session{}, domain.E("rate_limited", "尝试次数太多，请十五分钟后再登录")
	}
	var id, hash, wid string
	e = s.Pool.QueryRow(ctx, `SELECT u.id,u.password_hash,m.workspace_id FROM users u JOIN memberships m ON m.user_id=u.id WHERE lower(u.name)=lower($1) AND m.disabled_at IS NULL AND ($2='' OR m.workspace_id::text=$2) ORDER BY m.created_at,m.id LIMIT 1`, name, workspaceID).Scan(&id, &hash, &wid)
	if e != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return Session{}, domain.E("unauthenticated", "名称或密码不正确")
	}
	if _, e = s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key=$1`, key); e != nil {
		return Session{}, e
	}
	return s.newPasswordSession(ctx, id, wid, hash)
}

func (s *Store) claimLoginAttempt(ctx context.Context, key string) (bool, error) {
	for range 2 {
		allowed, raced, err := s.claimLoginAttemptOnce(ctx, key)
		if err != nil {
			return false, err
		}
		if !raced {
			return allowed, nil
		}
	}
	return false, domain.E("dependency_unavailable", "登录暂时不可用，请再试一次")
}

func (s *Store) claimLoginAttemptOnce(ctx context.Context, key string) (bool, bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback(ctx)
	var hits int
	var expired bool
	err = tx.QueryRow(ctx, `SELECT hits, window_start < now() - interval '15 minutes' FROM auth_login_failures WHERE name_key=$1 FOR UPDATE`, key).Scan(&hits, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err = tx.Exec(ctx, `INSERT INTO auth_login_failures(name_key,hits,window_start) VALUES($1,1,now())`, key); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return false, true, nil
			}
			return false, false, err
		}
		if err = tx.Commit(ctx); err != nil {
			return false, false, err
		}
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if expired {
		if _, err = tx.Exec(ctx, `UPDATE auth_login_failures SET hits=1, window_start=now() WHERE name_key=$1`, key); err != nil {
			return false, false, err
		}
		if err = tx.Commit(ctx); err != nil {
			return false, false, err
		}
		return true, false, nil
	}
	if hits >= 8 {
		return false, false, nil
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_login_failures SET hits=hits+1 WHERE name_key=$1`, key); err != nil {
		return false, false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, false, err
	}
	return true, false, nil
}
func (s *Store) newSession(ctx context.Context, uid, wid string) (Session, error) {
	token, csrf := randomToken(), randomToken()
	_, e := s.Pool.Exec(ctx, `INSERT INTO auth_sessions(id,user_id,workspace_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), uid, wid, Hash(token), csrf, time.Now().Add(SessionLifetime))
	if e != nil {
		return Session{}, e
	}
	ss, e := s.Authenticate(ctx, token, false)
	ss.Token = token
	return ss, e
}
func (s *Store) Authenticate(ctx context.Context, token string, bearer bool) (Session, error) {
	ss := Session{}
	if token == "" {
		return ss, domain.E("unauthenticated", "请先登录")
	}
	var uid, wid, name, wname, role, csrf, scope string
	var e error
	if bearer {
		e = s.Pool.QueryRow(ctx, `SELECT t.user_id,t.workspace_id,u.name,w.name,m.role,'',t.scope FROM access_tokens t JOIN users u ON u.id=t.user_id JOIN workspaces w ON w.id=t.workspace_id JOIN memberships m ON m.user_id=t.user_id AND m.workspace_id=t.workspace_id WHERE t.token_hash=$1 AND t.expires_at>now() AND t.revoked_at IS NULL AND m.disabled_at IS NULL`, Hash(token)).Scan(&uid, &wid, &name, &wname, &role, &csrf, &scope)
	} else {
		e = s.Pool.QueryRow(ctx, `SELECT s.user_id,s.workspace_id,u.name,w.name,m.role,s.csrf_token,'' FROM auth_sessions s JOIN users u ON u.id=s.user_id JOIN workspaces w ON w.id=s.workspace_id JOIN memberships m ON m.user_id=s.user_id AND m.workspace_id=s.workspace_id WHERE s.token_hash=$1 AND s.expires_at>now() AND m.disabled_at IS NULL`, Hash(token)).Scan(&uid, &wid, &name, &wname, &role, &csrf, &scope)
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return ss, domain.E("unauthenticated", "会话已失效，请重新登录")
	}
	if e != nil {
		return ss, e
	}
	ss.Principal = Principal{UserID: uid, WorkspaceID: wid, Role: role, TokenScope: scope}
	ss.Role = role
	ss.User = domain.Row{"id": uid, "name": name, "role": role}
	ss.Workspace = domain.Row{"id": wid, "name": wname, "role": role}
	ss.CSRFToken = csrf
	return ss, nil
}
func (s *Store) Logout(ctx context.Context, token string) error {
	_, e := s.Pool.Exec(ctx, `DELETE FROM auth_sessions WHERE token_hash=$1`, Hash(token))
	return e
}

// TouchSession keeps an already valid browser login alive for another SessionLifetime.
// A session that still has at least 29 days left is left unchanged.
func (s *Store) TouchSession(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	deadline := time.Now().Add(SessionLifetime)
	_, e := s.Pool.Exec(ctx, `UPDATE auth_sessions SET expires_at=$2::timestamptz WHERE token_hash=$1 AND expires_at>now() AND expires_at < $2::timestamptz - interval '1 day'`, Hash(token), deadline)
	return e
}
func (s *Store) IssueToken(ctx context.Context, p Principal, name, scope string, clientRequestID ...string) (domain.Row, error) {
	if scope != "read" && scope != "write" {
		return nil, domain.E("invalid_argument", "scope 必须为 read 或 write")
	}
	id, e := managementRequestID(clientRequestID)
	if e != nil {
		return nil, e
	}
	tx, e := s.ownerTransaction(ctx, p)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,812944))`, id); e != nil {
		return nil, e
	}
	var b []byte
	e = tx.QueryRow(ctx, `SELECT to_jsonb(t)-'token_hash' FROM access_tokens t WHERE id=$1`, id).Scan(&b)
	if e == nil {
		row := domain.Row{}
		if e = json.Unmarshal(b, &row); e != nil {
			return nil, e
		}
		if row["workspace_id"] != p.WorkspaceID || row["user_id"] != p.UserID || row["name"] != name || row["scope"] != scope {
			return nil, domain.E("conflict", "原请求编号已用于其他密钥参数或范围")
		}
		delete(row, "user_id")
		delete(row, "workspace_id")
		v := API(row)
		v["replayed"] = true
		return v, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	if e = assertTokenSeat(ctx, tx, p.WorkspaceID, scope); e != nil {
		return nil, e
	}
	token := randomToken()
	created := time.Now().UTC().Truncate(time.Microsecond)
	expires := created.Add(30 * 24 * time.Hour)
	if _, e = tx.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.UserID, p.WorkspaceID, name, Hash(token), scope, expires, created); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return domain.Row{"id": id, "token": token, "name": name, "scope": scope, "expiresAt": expires, "createdAt": created, "revokedAt": nil, "replayed": false}, nil
}
