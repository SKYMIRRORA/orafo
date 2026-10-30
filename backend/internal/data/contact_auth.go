package data

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"orafo/internal/domain"
)

type LoginMethodSettings struct {
	Revision     int64     `json:"revision"`
	EmailEnabled bool      `json:"emailEnabled"`
	PhoneEnabled bool      `json:"phoneEnabled"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Contact struct {
	Method     string    `json:"method"`
	Address    string    `json:"address"`
	VerifiedAt time.Time `json:"verifiedAt"`
}

// The code and canonical address are only for the server-side sender. Neither
// can be serialized in the public challenge receipt.
type ContactCodeDelivery struct {
	ChallengeID string    `json:"challengeId"`
	ExpiresAt   time.Time `json:"expiresAt"`
	RetryAfter  int       `json:"retryAfter"`
	Code        string    `json:"-"`
	Address     string    `json:"-"`
}

var contactPhone = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
var contactMainlandPhone = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
var contactDigits = regexp.MustCompile(`^[0-9]{6}$`)
var contactDomainLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func NormalizeContact(method, address string) (string, error) {
	address = strings.TrimSpace(address)
	switch method {
	case "email":
		if len(address) > 254 || len(address) < 3 || strings.ContainsAny(address, "\r\n\t <>(),:;\\\"") {
			return "", domain.E("invalid_argument", "请输入有效邮箱地址")
		}
		for _, r := range address {
			if r < 33 || r > 126 {
				return "", domain.E("invalid_argument", "请输入英文字符组成的邮箱地址")
			}
		}
		parsed, err := mail.ParseAddress(address)
		parts := strings.Split(address, "@")
		if err != nil || parsed.Address != address || len(parts) != 2 || len(parts[0]) > 64 || !strings.Contains(parts[1], ".") || strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") {
			return "", domain.E("invalid_argument", "请输入有效邮箱地址")
		}
		for _, label := range strings.Split(parts[1], ".") {
			if !contactDomainLabel.MatchString(label) {
				return "", domain.E("invalid_argument", "请输入有效邮箱地址")
			}
		}
		return strings.ToLower(address), nil
	case "phone":
		if contactMainlandPhone.MatchString(address) {
			address = "+86" + address
		}
		if !contactPhone.MatchString(address) {
			return "", domain.E("invalid_argument", "请输入大陆手机号，或带国际区号的手机号，例如 +8613800138000")
		}
		return address, nil
	default:
		return "", domain.E("invalid_argument", "请选择邮箱或手机号")
	}
}

func contactDenied() error {
	return domain.E("unauthenticated", "验证码无效或已过期，请重新获取")
}
func contactUnavailable() error {
	return domain.E("forbidden", "此登录方式尚未启用，请使用账号密码登录")
}

func contactSecret(secret []byte) error {
	if len(secret) < 32 {
		return domain.E("dependency_unavailable", "验证码服务尚未配置完成")
	}
	return nil
}

func contactMAC(secret []byte, parts ...string) string {
	m := hmac.New(sha256.New, secret)
	for _, part := range parts {
		fmt.Fprintf(m, "%d:%s", len(part), part)
	}
	return hex.EncodeToString(m.Sum(nil))
}

func contactSettingsTx(ctx context.Context, tx pgx.Tx, update bool) (LoginMethodSettings, error) {
	var out LoginMethodSettings
	lock := " FOR SHARE"
	if update {
		lock = " FOR UPDATE"
	}
	err := tx.QueryRow(ctx, `SELECT revision,email_enabled,phone_enabled,updated_at FROM auth_login_settings WHERE singleton=true`+lock).Scan(&out.Revision, &out.EmailEnabled, &out.PhoneEnabled, &out.UpdatedAt)
	return out, err
}

func (s *Store) LoginMethods(ctx context.Context) (LoginMethodSettings, error) {
	var out LoginMethodSettings
	err := s.Pool.QueryRow(ctx, `SELECT revision,email_enabled,phone_enabled,updated_at FROM auth_login_settings WHERE singleton=true`).Scan(&out.Revision, &out.EmailEnabled, &out.PhoneEnabled, &out.UpdatedAt)
	return out, err
}

// ContactCodeMethod is private server plumbing for checking sender readiness
// again at verification. Its result is not a public challenge-inspection API.
func (s *Store) ContactCodeMethod(ctx context.Context, challengeID string) (string, error) {
	if !domain.ValidID(challengeID) {
		return "", contactDenied()
	}
	var method string
	err := s.Pool.QueryRow(ctx, `SELECT method FROM auth_contact_codes WHERE id=$1`, challengeID).Scan(&method)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", contactDenied()
	}
	return method, err
}

// The HTTP boundary must supply an allowlisted platform administrator. A
// workspace role is deliberately insufficient to authorize this global write.
func (s *Store) SaveLoginMethods(ctx context.Context, p Principal, expectedRevision int64, emailEnabled, phoneEnabled bool) (LoginMethodSettings, error) {
	if err := contactPrincipal(p); err != nil {
		return LoginMethodSettings{}, err
	}
	if expectedRevision < 1 {
		return LoginMethodSettings{}, domain.E("invalid_argument", "请重新读取登录设置")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return LoginMethodSettings{}, err
	}
	defer tx.Rollback(ctx)
	out, err := contactSettingsTx(ctx, tx, true)
	if err != nil {
		return out, err
	}
	if out.Revision != expectedRevision {
		return out, domain.E("conflict", "登录设置已在其他地方更新，请重新读取")
	}
	if err = contactActiveTx(ctx, tx, p); err != nil {
		return out, err
	}
	if out.EmailEnabled == emailEnabled && out.PhoneEnabled == phoneEnabled {
		return out, tx.Commit(ctx)
	}
	err = tx.QueryRow(ctx, `UPDATE auth_login_settings SET revision=revision+1,email_enabled=$1,phone_enabled=$2,updated_at=now() WHERE singleton=true RETURNING revision,email_enabled,phone_enabled,updated_at`, emailEnabled, phoneEnabled).Scan(&out.Revision, &out.EmailEnabled, &out.PhoneEnabled, &out.UpdatedAt)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO auth_contact_audit(id,actor_user_id,action,settings_revision) VALUES($1,$2,'settings',$3)`, domain.ID(), p.UserID, out.Revision); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func contactPrincipal(p Principal) error {
	if p.TokenScope != "" || !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) {
		return domain.E("forbidden", "请使用本人浏览器登录后管理登录方式")
	}
	return nil
}

func contactActiveTx(ctx context.Context, tx pgx.Tx, p Principal) error {
	if err := contactPrincipal(p); err != nil {
		return err
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL FOR SHARE`, p.UserID, p.WorkspaceID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前工作室权限已变化，请重新登录")
	}
	return err
}

// All contact ownership changes and code verification share this short DB-only
// lock. The network sender never holds it. This fences a login against a
// simultaneous unbind/replacement, including calls handled by other processes.
func contactLock(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(820761392)`)
	return err
}

func (s *Store) Contacts(ctx context.Context, p Principal) ([]Contact, error) {
	if err := contactPrincipal(p); err != nil {
		return nil, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = contactActiveTx(ctx, tx, p); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT method,address,verified_at FROM auth_verified_contacts WHERE user_id=$1 ORDER BY method`, p.UserID)
	if err != nil {
		return nil, err
	}
	out := []Contact{}
	for rows.Next() {
		var c Contact
		if err = rows.Scan(&c.Method, &c.Address, &c.VerifiedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) contactPassword(ctx context.Context, p Principal, password string) error {
	if err := contactPrincipal(p); err != nil {
		return err
	}
	if len(password) < 1 || len(password) > 72 {
		return domain.E("unauthenticated", "账号密码不正确")
	}
	var name, hash string
	err := s.Pool.QueryRow(ctx, `SELECT u.name,u.password_hash FROM users u JOIN memberships m ON m.user_id=u.id WHERE u.id=$1 AND m.workspace_id=$2 AND m.disabled_at IS NULL`, p.UserID, p.WorkspaceID).Scan(&name, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err != nil {
		return domain.E("unauthenticated", "账号密码不正确")
	}
	// Login, invitation acceptance and contact reauthentication prove the same
	// password. Claim their common account bucket before performing bcrypt.
	key := strings.ToLower(name)
	allowed, err := s.claimLoginAttempt(ctx, key)
	if err != nil {
		return err
	}
	if !allowed {
		return domain.E("rate_limited", "密码尝试次数太多，请十五分钟后再试")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return domain.E("unauthenticated", "账号密码不正确")
	}
	_, err = s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key=$1`, key)
	return err
}

type contactMembershipRevision struct {
	MembershipID string `json:"membershipId"`
	Revision     int64  `json:"revision"`
}
type contactMembershipRevisions map[string]contactMembershipRevision

// Capture stable IDs and monotonic revisions, never timestamps: a transaction
// may start before a code is issued and commit a permission change afterward.
func contactMembershipSnapshotTx(ctx context.Context, tx pgx.Tx, userID, workspaceID string) (contactMembershipRevisions, error) {
	out := contactMembershipRevisions{}
	rows, err := tx.Query(ctx, `SELECT id::text,workspace_id::text,revision FROM memberships WHERE user_id=$1 AND disabled_at IS NULL AND ($2='' OR workspace_id::text=$2) ORDER BY workspace_id,id FOR SHARE`, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, wid string
		var revision int64
		if err = rows.Scan(&id, &wid, &revision); err != nil {
			return nil, err
		}
		out[wid] = contactMembershipRevision{MembershipID: id, Revision: revision}
	}
	return out, rows.Err()
}

type contactLimit struct {
	key      string
	maximum  int
	window   time.Duration
	cooldown time.Duration
}

// Lock every bucket in a stable order, inspect all buckets before charging any.
// Rejected cooldown traffic cannot burn the global provider budget.
func contactClaimLimits(ctx context.Context, tx pgx.Tx, now time.Time, limits ...contactLimit) (bool, error) {
	sort.Slice(limits, func(i, j int) bool { return limits[i].key < limits[j].key })
	type bucket struct {
		limit contactLimit
		reset bool
	}
	updates := make([]bucket, 0, len(limits))
	allowed := true
	for _, limit := range limits {
		if _, err := tx.Exec(ctx, `INSERT INTO auth_contact_limits(key,window_start) VALUES($1,$2) ON CONFLICT DO NOTHING`, limit.key, now); err != nil {
			return false, err
		}
		var start time.Time
		var last *time.Time
		var hits int
		if err := tx.QueryRow(ctx, `SELECT window_start,hits,last_hit FROM auth_contact_limits WHERE key=$1 FOR UPDATE`, limit.key).Scan(&start, &hits, &last); err != nil {
			return false, err
		}
		reset := !now.Before(start.Add(limit.window))
		if !reset && hits >= limit.maximum || limit.cooldown > 0 && last != nil && now.Before(last.Add(limit.cooldown)) {
			allowed = false
		}
		updates = append(updates, bucket{limit, reset})
	}
	if !allowed {
		return false, nil
	}
	for _, b := range updates {
		if _, err := tx.Exec(ctx, `UPDATE auth_contact_limits SET hits=CASE WHEN $2 THEN 1 ELSE hits+1 END,window_start=CASE WHEN $2 THEN $3 ELSE window_start END,last_hit=$3 WHERE key=$1`, b.limit.key, b.reset, now); err != nil {
			return false, err
		}
	}
	return true, nil
}

func contactEnabled(settings LoginMethodSettings, method string) bool {
	return method == "email" && settings.EmailEnabled || method == "phone" && settings.PhoneEnabled
}

func (s *Store) PrepareContactCode(ctx context.Context, p Principal, purpose, method, address, password, peer string, secret []byte) (ContactCodeDelivery, error) {
	out := ContactCodeDelivery{}
	if err := contactSecret(secret); err != nil {
		return out, err
	}
	address, err := NormalizeContact(method, address)
	if err != nil {
		return out, err
	}
	if purpose != "login" && purpose != "bind" || strings.TrimSpace(peer) == "" || len(peer) > 256 {
		return out, domain.E("invalid_argument", "验证码请求不完整")
	}
	if purpose == "bind" {
		if err = s.contactPassword(ctx, p, password); err != nil {
			return out, err
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return out, err
	}
	out.Code, out.ChallengeID, out.Address, out.RetryAfter = fmt.Sprintf("%06d", n.Int64()), domain.ID(), address, 60
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return ContactCodeDelivery{}, err
	}
	defer tx.Rollback(ctx)
	settings, err := contactSettingsTx(ctx, tx, false)
	if err != nil {
		return ContactCodeDelivery{}, err
	}
	if !contactEnabled(settings, method) {
		return ContactCodeDelivery{}, contactUnavailable()
	}
	if err = contactLock(ctx, tx); err != nil {
		return ContactCodeDelivery{}, err
	}
	if purpose == "bind" {
		if err = contactActiveTx(ctx, tx, p); err != nil {
			return ContactCodeDelivery{}, err
		}
	}
	var subject *string
	if purpose == "bind" {
		subject = &p.UserID
	} else {
		err = tx.QueryRow(ctx, `SELECT user_id::text FROM auth_verified_contacts WHERE method=$1 AND address=$2`, method, address).Scan(&subject)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return ContactCodeDelivery{}, err
		}
	}
	memberships := contactMembershipRevisions{}
	if subject != nil {
		workspaceID := ""
		if purpose == "bind" {
			workspaceID = p.WorkspaceID
		}
		memberships, err = contactMembershipSnapshotTx(ctx, tx, *subject, workspaceID)
		if err != nil {
			return ContactCodeDelivery{}, err
		}
	}
	frozen, err := json.Marshal(memberships)
	if err != nil {
		return ContactCodeDelivery{}, err
	}
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return ContactCodeDelivery{}, err
	}
	allowed, err := contactClaimLimits(ctx, tx, now,
		contactLimit{"send:target:" + contactMAC(secret, method, address), 5, 15 * time.Minute, time.Minute},
		contactLimit{"send:peer:" + contactMAC(secret, peer), 20, 15 * time.Minute, 0},
		contactLimit{"send:global", 1000, 24 * time.Hour, 0})
	if err != nil {
		return ContactCodeDelivery{}, err
	}
	if !allowed {
		return ContactCodeDelivery{}, domain.E("rate_limited", "获取验证码过于频繁，请稍后再试")
	}
	// A resend invalidates earlier codes, without resetting the target's verify bucket.
	if _, err = tx.Exec(ctx, `UPDATE auth_contact_codes SET state='failed' WHERE state IN ('pending','delivered') AND purpose=$1 AND method=$2 AND (address=$3 OR ($1='bind' AND subject_user_id=$4::uuid))`, purpose, method, address, subject); err != nil {
		return ContactCodeDelivery{}, err
	}
	out.ExpiresAt = now.Add(5 * time.Minute)
	if _, err = tx.Exec(ctx, `INSERT INTO auth_contact_codes(id,purpose,method,address,subject_user_id,settings_revision,code_digest,expires_at,membership_revisions,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10)`, out.ChallengeID, purpose, method, address, subject, settings.Revision, contactMAC(secret, out.ChallengeID, purpose, method, address, out.Code), out.ExpiresAt, frozen, now); err != nil {
		return ContactCodeDelivery{}, err
	}
	// Opportunistic bounded cleanup prevents anonymous request data growing forever.
	if _, err = tx.Exec(ctx, `DELETE FROM auth_contact_codes WHERE id IN (SELECT id FROM auth_contact_codes WHERE expires_at < $1::timestamptz - interval '1 day' LIMIT 500)`, now); err != nil {
		return ContactCodeDelivery{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM auth_contact_limits WHERE key IN (SELECT key FROM auth_contact_limits WHERE window_start < $1::timestamptz - interval '2 days' LIMIT 500)`, now); err != nil {
		return ContactCodeDelivery{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ContactCodeDelivery{}, err
	}
	return out, nil
}

func (s *Store) MarkContactCodeDelivery(ctx context.Context, challengeID string, delivered bool) error {
	if !domain.ValidID(challengeID) {
		return contactDenied()
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	settings, err := contactSettingsTx(ctx, tx, false)
	if err != nil {
		return err
	}
	var method, state string
	var revision int64
	var current bool
	err = tx.QueryRow(ctx, `SELECT method,state,settings_revision,expires_at>clock_timestamp() FROM auth_contact_codes WHERE id=$1 FOR UPDATE`, challengeID).Scan(&method, &state, &revision, &current)
	if errors.Is(err, pgx.ErrNoRows) {
		return contactDenied()
	}
	if err != nil {
		return err
	}
	next := "failed"
	if delivered && current && state == "pending" && revision == settings.Revision && contactEnabled(settings, method) {
		next = "delivered"
	}
	if state == "pending" {
		if _, err = tx.Exec(ctx, `UPDATE auth_contact_codes SET state=$2 WHERE id=$1`, challengeID, next); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if delivered && next != "delivered" {
		return contactDenied()
	}
	return nil
}

type contactChallenge struct {
	id, purpose, method, address, digest, state string
	subject                                     *string
	revision                                    int64
	expires                                     time.Time
	memberships                                 contactMembershipRevisions
}

// Caller commits when reject is non-nil: validation failures must retain the
// persistent attempt claim rather than roll it back alongside the error.
func contactVerifyTx(ctx context.Context, tx pgx.Tx, p Principal, purpose, id, code, peer string, secret []byte) (contactChallenge, error, error) {
	c := contactChallenge{}
	settings, err := contactSettingsTx(ctx, tx, false)
	if err != nil {
		return c, nil, err
	}
	if err = contactLock(ctx, tx); err != nil {
		return c, nil, err
	}
	if purpose == "bind" {
		if err = contactActiveTx(ctx, tx, p); err != nil {
			return c, err, nil
		}
	}
	var now time.Time
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return c, nil, err
	}
	allowed, err := contactClaimLimits(ctx, tx, now, contactLimit{"verify:peer:" + contactMAC(secret, peer), 100, 15 * time.Minute, 0})
	if err != nil {
		return c, nil, err
	}
	if !allowed {
		return c, domain.E("rate_limited", "验证码尝试过于频繁，请十五分钟后再试"), nil
	}
	if !domain.ValidID(id) {
		return c, contactDenied(), nil
	}
	var frozen []byte
	err = tx.QueryRow(ctx, `SELECT id::text,purpose,method,address,subject_user_id::text,settings_revision,code_digest,state,expires_at,membership_revisions FROM auth_contact_codes WHERE id=$1 FOR UPDATE`, id).Scan(&c.id, &c.purpose, &c.method, &c.address, &c.subject, &c.revision, &c.digest, &c.state, &c.expires, &frozen)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, contactDenied(), nil
	}
	if err != nil {
		return c, nil, err
	}
	if json.Unmarshal(frozen, &c.memberships) != nil {
		return c, contactDenied(), nil
	}
	if c.purpose != purpose || purpose == "bind" && (c.subject == nil || *c.subject != p.UserID) {
		return c, contactDenied(), nil
	}
	allowed, err = contactClaimLimits(ctx, tx, now, contactLimit{"verify:target:" + contactMAC(secret, c.method, c.address), 8, 15 * time.Minute, 0})
	if err != nil {
		return c, nil, err
	}
	if !allowed {
		return c, domain.E("rate_limited", "验证码尝试过于频繁，请十五分钟后再试"), nil
	}
	expected := contactMAC(secret, c.id, c.purpose, c.method, c.address, code)
	if c.state != "delivered" || !now.Before(c.expires) || c.revision != settings.Revision || !contactEnabled(settings, c.method) || !contactDigits.MatchString(code) || subtle.ConstantTimeCompare([]byte(expected), []byte(c.digest)) != 1 {
		return c, contactDenied(), nil
	}
	if purpose == "bind" {
		frozen, ok := c.memberships[p.WorkspaceID]
		if !ok || !domain.ValidID(frozen.MembershipID) || frozen.Revision < 1 {
			return c, contactDenied(), nil
		}
		var id string
		var revision int64
		err = tx.QueryRow(ctx, `SELECT id::text,revision FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL FOR SHARE`, p.UserID, p.WorkspaceID).Scan(&id, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return c, contactDenied(), nil
		}
		if err != nil {
			return c, nil, err
		}
		if id != frozen.MembershipID || revision != frozen.Revision {
			return c, contactDenied(), nil
		}
	}
	return c, nil, nil
}

func (s *Store) LoginWithContactCode(ctx context.Context, challengeID, code, peer string, secret []byte) (Session, error) {
	if err := contactSecret(secret); err != nil {
		return Session{}, err
	}
	if strings.TrimSpace(peer) == "" || len(peer) > 256 || len(code) > 128 {
		return Session{}, contactDenied()
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx)
	c, reject, err := contactVerifyTx(ctx, tx, Principal{}, "login", challengeID, code, peer, secret)
	if err != nil {
		return Session{}, err
	}
	if reject != nil {
		if err = tx.Commit(ctx); err != nil {
			return Session{}, err
		}
		return Session{}, reject
	}
	var uid, wid string
	if c.subject != nil {
		rows, queryErr := tx.Query(ctx, `SELECT c.user_id::text,m.workspace_id::text,m.id::text,m.revision FROM auth_verified_contacts c JOIN memberships m ON m.user_id=c.user_id WHERE c.method=$1 AND c.address=$2 AND c.user_id=$3 AND m.disabled_at IS NULL ORDER BY m.created_at,m.id FOR SHARE OF c,m`, c.method, c.address, *c.subject)
		if queryErr != nil {
			return Session{}, queryErr
		}
		for rows.Next() {
			var userID, workspaceID, membershipID string
			var revision int64
			if err = rows.Scan(&userID, &workspaceID, &membershipID, &revision); err != nil {
				rows.Close()
				return Session{}, err
			}
			if frozen, ok := c.memberships[workspaceID]; uid == "" && ok && frozen.MembershipID == membershipID && frozen.Revision == revision {
				uid, wid = userID, workspaceID
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return Session{}, err
		}
	}
	if uid == "" {
		if err = tx.Commit(ctx); err != nil {
			return Session{}, err
		}
		return Session{}, contactDenied()
	}
	token, err := contactRandomToken()
	if err != nil {
		return Session{}, err
	}
	csrf, err := contactRandomToken()
	if err != nil {
		return Session{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_contact_codes SET state='consumed' WHERE id=$1`, c.id); err != nil {
		return Session{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO auth_sessions(id,user_id,workspace_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,$4,$5,clock_timestamp()+interval '30 days')`, domain.ID(), uid, wid, Hash(token), csrf); err != nil {
		return Session{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Session{}, err
	}
	out, err := s.Authenticate(ctx, token, false)
	out.Token = token
	return out, err
}

func contactRandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Store) BindContactCode(ctx context.Context, p Principal, challengeID, code, peer string, secret []byte) (Contact, error) {
	if err := contactPrincipal(p); err != nil {
		return Contact{}, err
	}
	if err := contactSecret(secret); err != nil {
		return Contact{}, err
	}
	if strings.TrimSpace(peer) == "" || len(peer) > 256 || len(code) > 128 {
		return Contact{}, contactDenied()
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Contact{}, err
	}
	defer tx.Rollback(ctx)
	c, reject, err := contactVerifyTx(ctx, tx, p, "bind", challengeID, code, peer, secret)
	if err != nil {
		return Contact{}, err
	}
	if reject != nil {
		if err = tx.Commit(ctx); err != nil {
			return Contact{}, err
		}
		return Contact{}, reject
	}
	var owner string
	err = tx.QueryRow(ctx, `SELECT user_id::text FROM auth_verified_contacts WHERE method=$1 AND address=$2`, c.method, c.address).Scan(&owner)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, err
	}
	if owner != "" && owner != p.UserID {
		if _, err = tx.Exec(ctx, `UPDATE auth_contact_codes SET state='consumed' WHERE id=$1`, c.id); err != nil {
			return Contact{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return Contact{}, err
		}
		return Contact{}, domain.E("conflict", "这个邮箱或手机号已绑定其他账号，请先在原账号解除绑定")
	}
	var old string
	err = tx.QueryRow(ctx, `SELECT address FROM auth_verified_contacts WHERE user_id=$1 AND method=$2`, p.UserID, c.method).Scan(&old)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, err
	}
	out := Contact{Method: c.method, Address: c.address}
	err = tx.QueryRow(ctx, `INSERT INTO auth_verified_contacts(user_id,method,address) VALUES($1,$2,$3) ON CONFLICT(user_id,method) DO UPDATE SET address=excluded.address,verified_at=clock_timestamp() RETURNING verified_at`, p.UserID, c.method, c.address).Scan(&out.VerifiedAt)
	if err != nil {
		return Contact{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_contact_codes SET state=CASE WHEN id=$1::uuid THEN 'consumed' ELSE 'failed' END WHERE method=$2 AND state IN ('pending','delivered') AND (address=$3 OR address=$4 OR (purpose='bind' AND subject_user_id=$5))`, c.id, c.method, c.address, old, p.UserID); err != nil {
		return Contact{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO auth_contact_audit(id,actor_user_id,action,method) VALUES($1,$2,'bind',$3)`, domain.ID(), p.UserID, c.method); err != nil {
		return Contact{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) DeleteContact(ctx context.Context, p Principal, method, password string) error {
	if method != "email" && method != "phone" {
		return domain.E("invalid_argument", "请选择邮箱或手机号")
	}
	if err := s.contactPassword(ctx, p, password); err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = contactSettingsTx(ctx, tx, false); err != nil {
		return err
	}
	if err = contactLock(ctx, tx); err != nil {
		return err
	}
	if err = contactActiveTx(ctx, tx, p); err != nil {
		return err
	}
	var address string
	err = tx.QueryRow(ctx, `DELETE FROM auth_verified_contacts WHERE user_id=$1 AND method=$2 RETURNING address`, p.UserID, method).Scan(&address)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_contact_codes SET state='failed' WHERE method=$1 AND state IN ('pending','delivered') AND (address=$2 OR subject_user_id=$3)`, method, address, p.UserID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO auth_contact_audit(id,actor_user_id,action,method) VALUES($1,$2,'remove',$3)`, domain.ID(), p.UserID, method); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
