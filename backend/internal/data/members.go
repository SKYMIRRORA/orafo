package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"math"
	"orafo/internal/domain"
	"strconv"
	"strings"
	"time"
)

func editRole(role string) bool { return role == "owner" || role == "editor" }
func CanEdit(p Principal) bool  { return editRole(p.Role) && p.TokenScope != "read" }
func ownerInTx(ctx context.Context, tx pgx.Tx, p Principal) error {
	if p.TokenScope == "read" {
		return domain.E("forbidden", "只读凭据不能管理工作区")
	}
	var role string
	e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e != nil || role != "owner" {
		return domain.E("forbidden", "只有当前工作区所有者可管理成员和邀请")
	}
	return nil
}
func (s *Store) ownerTransaction(ctx context.Context, p Principal) (pgx.Tx, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	var workspace string
	if e = tx.QueryRow(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, p.WorkspaceID).Scan(&workspace); e != nil {
		tx.Rollback(ctx)
		if !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		return nil, domain.E("not_found", "工作区不存在")
	}
	if e = ownerInTx(ctx, tx, p); e != nil {
		tx.Rollback(ctx)
		return nil, e
	}
	return tx, nil
}
func memberAudit(ctx context.Context, tx pgx.Tx, workspace, actor, kind, subject string, before, after any) error {
	var bb, ab []byte
	if before != nil {
		bb, _ = json.Marshal(before)
	}
	if after != nil {
		ab, _ = json.Marshal(after)
	}
	_, e := tx.Exec(ctx, `INSERT INTO workspace_audit(id,workspace_id,actor_id,type,subject_id,before,after) VALUES($1,$2,$3,$4,$5,$6,$7)`, domain.ID(), workspace, actor, kind, subject, bb, ab)
	return e
}
func (s *Store) Members(ctx context.Context, p Principal) ([]domain.Row, error) {
	var active bool
	if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&active); e != nil {
		return nil, e
	}
	if !active {
		return nil, domain.E("forbidden", "当前成员已被停用")
	}
	rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(m)||jsonb_build_object('name',u.name) FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=$1 ORDER BY m.created_at,m.id`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	out := []domain.Row{}
	for _, r := range rr {
		out = append(out, API(r))
	}
	return out, nil
}
func (s *Store) UpdateMember(ctx context.Context, p Principal, id string, patch domain.Row) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "成员 ID 无效")
	}
	for k := range patch {
		if k != "role" && k != "disabled" && k != "expectedRevision" {
			return nil, domain.E("invalid_argument", "未知成员字段 "+k)
		}
	}
	if len(patch) == 0 || (len(patch) == 1 && patch["expectedRevision"] != nil) {
		return nil, domain.E("invalid_argument", "请选择成员修改")
	}
	revision, revisionOK := patch["expectedRevision"].(float64)
	if !revisionOK || revision < 1 || revision > 9007199254740991 || math.Trunc(revision) != revision {
		// Direct Go callers may use integer revisions; JSON numbers decode as float64.
		switch v := patch["expectedRevision"].(type) {
		case int:
			revision, revisionOK = float64(v), v > 0 && v <= 9007199254740991
		case int64:
			revision, revisionOK = float64(v), v > 0 && v <= 9007199254740991
		default:
			revisionOK = false
		}
		if !revisionOK {
			return nil, domain.E("invalid_argument", "expectedRevision 必须为正整数")
		}
	}
	if role, ok := patch["role"]; ok {
		if role != "owner" && role != "editor" && role != "reviewer" && role != "viewer" {
			return nil, domain.E("invalid_argument", "未知工作区角色")
		}
	}
	if value, ok := patch["disabled"]; ok {
		if _, yes := value.(bool); !yes {
			return nil, domain.E("invalid_argument", "disabled 必须为布尔值")
		}
	}
	tx, e := s.ownerTransaction(ctx, p)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var b []byte
	if e = tx.QueryRow(ctx, `SELECT to_jsonb(m)||jsonb_build_object('name',u.name) FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.id=$1 AND m.workspace_id=$2 FOR UPDATE OF m`, id, p.WorkspaceID).Scan(&b); e != nil {
		return nil, domain.E("not_found", "成员不存在或不属于当前工作区")
	}
	before := domain.Row{}
	json.Unmarshal(b, &before)
	if revision != domain.Number(before, "revision") {
		return nil, &domain.Error{Code: "revision_conflict", Message: "成员设置已变化，请刷新后重试", CurrentRevision: int64(domain.Number(before, "revision"))}
	}
	role := domain.String(before, "role")
	if value, ok := patch["role"].(string); ok {
		role = value
	}
	if role != before["role"] && (role == "owner" || before["role"] == "owner") {
		return nil, domain.E("invalid_argument", "所有者身份不能通过成员角色修改；当前不支持所有权转移")
	}
	disabled := before["disabled_at"] != nil
	if value, ok := patch["disabled"].(bool); ok {
		disabled = value
	}
	if before["role"] == "owner" && before["disabled_at"] == nil && (role != "owner" || disabled) {
		var owners int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE workspace_id=$1 AND role='owner' AND disabled_at IS NULL`, p.WorkspaceID).Scan(&owners); e != nil {
			return nil, e
		}
		if owners <= 1 {
			return nil, domain.E("last_owner", "工作区必须保留至少一位启用的所有者")
		}
	}
	if role == before["role"] && disabled == (before["disabled_at"] != nil) {
		return API(before), nil
	}
	prev, e := loadSeats(ctx, tx, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	next := prev
	wasActive := before["disabled_at"] == nil
	willActive := !disabled
	if wasActive {
		next.members--
		if domain.String(before, "role") == "editor" {
			next.editors--
		}
	}
	if willActive {
		next.members++
		if role == "editor" {
			next.editors++
		}
	}
	if e = assertSeatChange(ctx, tx, p.WorkspaceID, prev, next); e != nil {
		return nil, e
	}
	var disabledAt any
	if disabled {
		disabledAt = time.Now().UTC()
	}
	if e = tx.QueryRow(ctx, `UPDATE memberships SET role=$3,disabled_at=$4,revision=revision+1,updated_at=now() WHERE id=$1 AND workspace_id=$2 RETURNING to_jsonb(memberships)`, id, p.WorkspaceID, role, disabledAt).Scan(&b); e != nil {
		return nil, e
	}
	after := domain.Row{}
	json.Unmarshal(b, &after)
	after["name"] = before["name"]
	// A permission change ends pending handoffs. Re-enabling an account must not
	// resurrect the previous request or its reserved claim window.
	if _, e = tx.Exec(ctx, `UPDATE edit_takeover_requests SET status='superseded',resolved_at=clock_timestamp() WHERE workspace_id=$1 AND requester_user_id=$2 AND status IN ('pending','offered')`, p.WorkspaceID, before["user_id"]); e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `UPDATE edit_leases SET generation=generation+1,reserved_user_id=NULL,reserved_client_id=NULL,reserved_request_id=NULL,reserved_until=NULL WHERE workspace_id=$1 AND reserved_user_id=$2`, p.WorkspaceID, before["user_id"]); e != nil {
		return nil, e
	}
	if disabled {
		if _, e = tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1 AND workspace_id=$2`, before["user_id"], p.WorkspaceID); e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, `UPDATE access_tokens SET revoked_at=coalesce(revoked_at,now()) WHERE user_id=$1 AND workspace_id=$2`, before["user_id"], p.WorkspaceID); e != nil {
			return nil, e
		}
	}
	if e = memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "member.update", id, API(before), API(after)); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return API(after), nil
}

func invitationState(r domain.Row) string {
	if r["revoked_at"] != nil {
		return "revoked"
	}
	if r["accepted_at"] != nil {
		return "used"
	}
	expires, e := time.Parse(time.RFC3339Nano, domain.String(r, "expires_at"))
	if e != nil || !expires.After(time.Now()) {
		return "expired"
	}
	return "active"
}
func invitationAPI(r domain.Row) domain.Row {
	delete(r, "token_hash")
	v := API(r)
	v["status"] = invitationState(r)
	return v
}
func (s *Store) Invitations(ctx context.Context, p Principal) ([]domain.Row, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = ownerInTx(ctx, tx, p); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, tx, `SELECT to_jsonb(i)-'token_hash' FROM workspace_invitations i WHERE workspace_id=$1 ORDER BY created_at DESC LIMIT 500`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	out := []domain.Row{}
	for _, r := range rr {
		out = append(out, invitationAPI(r))
	}
	return out, nil
}
func (s *Store) CreateInvitation(ctx context.Context, p Principal, role string, hours int, clientRequestID ...string) (domain.Row, error) {
	if role != "editor" && role != "reviewer" && role != "viewer" {
		return nil, domain.E("invalid_argument", "邀请角色需要为 editor、reviewer 或 viewer")
	}
	if hours == 0 {
		hours = 72
	}
	if hours < 1 || hours > 168 {
		return nil, domain.E("invalid_argument", "邀请有效期需要为 1–168 小时")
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
	// The workspace lock serializes capacity; the ID lock also serializes reuse
	// of an original request across different workspaces without leaking its data.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,812943))`, id); e != nil {
		return nil, e
	}
	var existing []byte
	var requestedHours string
	e = tx.QueryRow(ctx, `SELECT to_jsonb(i)-'token_hash',coalesce((SELECT a.after->>'requestedHours' FROM workspace_audit a WHERE a.subject_id=i.id AND a.type='invitation.create' AND a.workspace_id=i.workspace_id AND a.actor_id=i.created_by ORDER BY a.created_at LIMIT 1),'') FROM workspace_invitations i WHERE id=$1`, id).Scan(&existing, &requestedHours)
	if e == nil {
		row := domain.Row{}
		if e = json.Unmarshal(existing, &row); e != nil {
			return nil, e
		}
		if row["workspace_id"] != p.WorkspaceID || row["created_by"] != p.UserID || row["role"] != role || requestedHours != strconv.Itoa(hours) {
			return nil, domain.E("conflict", "原请求编号已用于其他邀请参数或范围")
		}
		return domain.Row{"invitation": invitationAPI(row), "replayed": true}, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	if e = assertInviteSeat(ctx, tx, p.WorkspaceID, role); e != nil {
		return nil, e
	}
	token := randomToken()
	created := time.Now().UTC().Truncate(time.Microsecond)
	var b []byte
	if e = tx.QueryRow(ctx, `INSERT INTO workspace_invitations(id,workspace_id,created_by,role,token_hash,expires_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING to_jsonb(workspace_invitations)-'token_hash'`, id, p.WorkspaceID, p.UserID, role, Hash(token), created.Add(time.Duration(hours)*time.Hour), created).Scan(&b); e != nil {
		return nil, e
	}
	row := domain.Row{}
	json.Unmarshal(b, &row)
	invitation := invitationAPI(row)
	audit := domain.Row{}
	for k, v := range invitation {
		audit[k] = v
	}
	audit["requestedHours"] = hours
	if e = memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "invitation.create", id, nil, audit); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return domain.Row{"invitation": invitation, "token": token, "acceptUrl": "/invite#token=" + token, "replayed": false}, nil
}
func (s *Store) RevokeInvitation(ctx context.Context, p Principal, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "邀请 ID 无效")
	}
	tx, e := s.ownerTransaction(ctx, p)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var b []byte
	if e = tx.QueryRow(ctx, `SELECT to_jsonb(i)-'token_hash' FROM workspace_invitations i WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, p.WorkspaceID).Scan(&b); e != nil {
		return nil, domain.E("not_found", "邀请不存在或不属于当前工作区")
	}
	before := domain.Row{}
	json.Unmarshal(b, &before)
	if before["accepted_at"] != nil {
		return nil, domain.E("invitation_used", "邀请已使用，请管理对应成员权限")
	}
	if before["revoked_at"] != nil {
		return invitationAPI(before), nil
	}
	if e = tx.QueryRow(ctx, `UPDATE workspace_invitations SET revoked_at=now() WHERE id=$1 RETURNING to_jsonb(workspace_invitations)-'token_hash'`, id).Scan(&b); e != nil {
		return nil, e
	}
	after := domain.Row{}
	json.Unmarshal(b, &after)
	if e = memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "invitation.revoke", id, invitationAPI(before), invitationAPI(after)); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return invitationAPI(after), nil
}
func (s *Store) InspectInvitation(ctx context.Context, token string) (domain.Row, error) {
	if len(token) < 32 || len(token) > 100 {
		return nil, domain.E("not_found", "邀请链接无效")
	}
	var b []byte
	if e := s.Pool.QueryRow(ctx, `SELECT jsonb_build_object('role',i.role,'expires_at',i.expires_at,'revoked_at',i.revoked_at,'accepted_at',i.accepted_at,'workspace_name',w.name) FROM workspace_invitations i JOIN workspaces w ON w.id=i.workspace_id WHERE token_hash=$1`, Hash(token)).Scan(&b); e != nil {
		return nil, domain.E("not_found", "邀请链接无效")
	}
	r := domain.Row{}
	json.Unmarshal(b, &r)
	return domain.Row{"workspaceName": r["workspace_name"], "role": r["role"], "expiresAt": r["expires_at"], "status": invitationState(r)}, nil
}

func (s *Store) AcceptInvitation(ctx context.Context, token, name, password string) (Session, error) {
	return s.AcceptInvitationWithMode(ctx, token, name, password, "")
}

// An explicit mode keeps an existing-account typo from creating an account.
// The empty mode retains the original auto behavior for older clients.
func (s *Store) AcceptInvitationWithMode(ctx context.Context, token, name, password, accountMode string) (Session, error) {
	out := Session{}
	if accountMode != "" && accountMode != "existing" && accountMode != "new" {
		return out, domain.E("invalid_argument", "accountMode 必须为 existing 或 new")
	}
	name = strings.TrimSpace(name)
	if len(token) < 32 || len(token) > 100 {
		return out, domain.E("not_found", "邀请链接无效")
	}
	minimumPasswordBytes := 10
	passwordRequirement := "账户名最多 100 字节，密码需要 10–72 字节"
	if accountMode == "existing" {
		minimumPasswordBytes = 1
		passwordRequirement = "账户名最多 100 字节，密码需要 1–72 字节"
	}
	if name == "" || len(name) > 100 || len(password) < minimumPasswordBytes || len(password) > 72 {
		return out, domain.E("invalid_argument", passwordRequirement)
	}
	key := strings.ToLower(name)
	allowed, e := s.claimLoginAttempt(ctx, key)
	if e != nil {
		return out, e
	}
	if !allowed {
		return out, domain.E("rate_limited", "尝试次数太多，请十五分钟后再登录")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var workspace string
	if e = tx.QueryRow(ctx, `SELECT workspace_id FROM workspace_invitations WHERE token_hash=$1`, Hash(token)).Scan(&workspace); e != nil {
		return out, domain.E("not_found", "邀请链接无效")
	}
	// All changes to this workspace share this lock; a revoked invitation cannot
	// race an accept, and concurrent owner demotions cannot remove every owner.
	if _, e = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, workspace); e != nil {
		return out, e
	}
	var b []byte
	if e = tx.QueryRow(ctx, `SELECT to_jsonb(i)-'token_hash' FROM workspace_invitations i WHERE token_hash=$1 FOR UPDATE`, Hash(token)).Scan(&b); e != nil {
		return out, e
	}
	invite := domain.Row{}
	json.Unmarshal(b, &invite)
	if state := invitationState(invite); state != "active" {
		return out, domain.E("invitation_"+state, "邀请已使用、撤销或过期，请获取新邀请")
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower($1),812942))`, name); e != nil {
		return out, e
	}
	var uid, storedName, passwordHash string
	e = tx.QueryRow(ctx, `SELECT id,name,password_hash FROM users WHERE lower(name)=lower($1)`, name).Scan(&uid, &storedName, &passwordHash)
	if errors.Is(e, pgx.ErrNoRows) {
		if accountMode == "existing" {
			return out, domain.E("unauthenticated", "名称或密码不正确；已有账户需要原密码")
		}
		uid, storedName = domain.ID(), name
		hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
		if err != nil {
			return out, err
		}
		if _, e = tx.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,$2,$3)`, uid, name, string(hash)); e != nil {
			return out, e
		}
	} else if e != nil {
		return out, e
	} else if accountMode == "new" {
		return out, domain.E("conflict", "账户名已存在，请切换到已有账号并使用原密码加入")
	} else if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return out, domain.E("unauthenticated", "名称或密码不正确；已有账户需要原密码")
	}
	if _, e = tx.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key=$1`, key); e != nil {
		return out, e
	}
	if passwordHash != "" {
		// Existing-account bcrypt ran before this lock. Serialize the final
		// credential decision with password change, then keep that lock through
		// invitation consumption and session insertion. A paused old-password
		// invitation must not mint a new browser session after password change.
		var currentHash string
		if e = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1 FOR UPDATE`, uid).Scan(&currentHash); e != nil {
			return out, e
		}
		if currentHash != passwordHash {
			return out, domain.E("unauthenticated", "密码已变化，请用当前密码重新加入")
		}
	}
	var existing bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2)`, workspace, uid).Scan(&existing); e != nil {
		return out, e
	}
	if existing {
		return out, domain.E("already_member", "该账户已是工作区成员；停用成员需要所有者重新启用")
	}
	if e = assertAcceptSeat(ctx, tx, workspace, domain.String(invite, "role")); e != nil {
		return out, e
	}
	memberID := domain.ID()
	if _, e = tx.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,$4)`, memberID, workspace, uid, invite["role"]); e != nil {
		return out, e
	}
	// Identity locks and password checks can outlive the invitation. Decide expiry
	// at actual consumption with one DB-clock value, then roll back all preceding
	// account/member changes if that original invitation is no longer admissible.
	consumed, e := tx.Exec(ctx, `WITH decision AS (SELECT clock_timestamp() AS admitted_at) UPDATE workspace_invitations i SET accepted_at=decision.admitted_at,accepted_by=$2 FROM decision WHERE i.id=$1 AND i.revoked_at IS NULL AND i.accepted_at IS NULL AND i.expires_at>decision.admitted_at`, invite["id"], uid)
	if e != nil {
		return out, e
	}
	if consumed.RowsAffected() != 1 {
		return out, domain.E("invitation_expired", "邀请已过期，请获取新邀请")
	}
	if e = memberAudit(ctx, tx, workspace, uid, "invitation.accept", domain.String(invite, "id"), nil, domain.Row{"membershipId": memberID, "userId": uid, "role": invite["role"]}); e != nil {
		return out, e
	}
	var wname string
	if e = tx.QueryRow(ctx, `SELECT name FROM workspaces WHERE id=$1`, workspace).Scan(&wname); e != nil {
		return out, e
	}
	sessionToken, csrf := randomToken(), randomToken()
	if _, e = tx.Exec(ctx, `INSERT INTO auth_sessions(id,user_id,workspace_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), uid, workspace, Hash(sessionToken), csrf, time.Now().Add(SessionLifetime)); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	role := domain.String(invite, "role")
	out = Session{Principal: Principal{UserID: uid, WorkspaceID: workspace, Role: role}, Role: role, User: domain.Row{"id": uid, "name": storedName, "role": role}, Workspace: domain.Row{"id": workspace, "name": wname, "role": role}, CSRFToken: csrf, Token: sessionToken}
	return out, nil
}

func (s *Store) WorkspaceAudit(ctx context.Context, p Principal) ([]domain.Row, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = ownerInTx(ctx, tx, p); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, tx, `SELECT to_jsonb(a) FROM workspace_audit a WHERE workspace_id=$1 ORDER BY created_at DESC,id DESC LIMIT 200`, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	out := []domain.Row{}
	for _, r := range rr {
		out = append(out, API(r))
	}
	return out, nil
}
func (s *Store) Workspaces(ctx context.Context, p Principal) ([]domain.Row, error) {
	rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('id',w.id,'name',w.name,'role',m.role) FROM workspaces w JOIN memberships m ON m.workspace_id=w.id WHERE m.user_id=$1 AND m.disabled_at IS NULL ORDER BY m.created_at,w.id`, p.UserID)
	return rr, e
}
func (s *Store) SwitchWorkspace(ctx context.Context, p Principal, id, browserToken string) (Session, error) {
	if p.TokenScope != "" {
		return Session{}, domain.E("forbidden", "API token 的工作区范围固定，切换工作区需要浏览器会话")
	}
	if !domain.ValidID(id) {
		return Session{}, domain.E("invalid_argument", "工作区 ID 无效")
	}
	return s.switchOwnWorkspaceSession(ctx, p, id, browserToken)
}
