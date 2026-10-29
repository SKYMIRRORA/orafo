package data

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLoginFailureWindow(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.Login(ctx, "test-owner", "wrong-password-xx"); err == nil || errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE auth_login_failures SET hits=8 WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "Test-Owner", "test-password-1234"); err == nil || errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "test-owner", "test-password-1234"); err != nil {
		t.Fatal(err)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='test-owner'`).Scan(&hits); err != nil || hits != 0 {
		t.Fatal(hits, err)
	}
}

func TestLoginBurstStopsBeforePasswordHash(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	const n = 16
	codes := make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := s.Login(ctx, "test-owner", "wrong-password-xx")
			codes[i] = errorCode(err)
		}(i)
	}
	close(start)
	wg.Wait()
	denied, limited := 0, 0
	for _, code := range codes {
		switch code {
		case "unauthenticated":
			denied++
		case "rate_limited":
			limited++
		default:
			t.Fatal(codes)
		}
	}
	if denied != 8 || limited != n-8 {
		t.Fatal(denied, limited, codes)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT hits FROM auth_login_failures WHERE name_key='test-owner'`).Scan(&hits); err != nil || hits != 8 {
		t.Fatal(hits, err)
	}
}

func TestLoginRejectsOversizedNameWithoutLookup(t *testing.T) {
	_, err := (&Store{}).Login(context.Background(), strings.Repeat("名", 101), "test-password-1234")
	if err == nil || errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	_, err = (&Store{}).Login(context.Background(), "test-owner", "")
	if err == nil || errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
}

func TestSessionLastsThirtyDaysAcrossRestart(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	ss, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	expires := sessionExpiry(t, s, ctx, ss.Token)
	if expires.Before(time.Now().Add(29*24*time.Hour)) || expires.After(time.Now().Add(31*24*time.Hour)) {
		t.Fatal(expires)
	}
	if err = s.TouchSession(ctx, ss.Token); err != nil {
		t.Fatal(err)
	}
	if unchanged := sessionExpiry(t, s, ctx, ss.Token); !unchanged.Equal(expires) {
		t.Fatal("a session with more than 29 days left was unnecessarily extended")
	}
	if _, err = s.Authenticate(ctx, ss.Token, false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE auth_sessions SET expires_at=now() + interval '2 days' WHERE token_hash=$1`, Hash(ss.Token)); err != nil {
		t.Fatal(err)
	}
	// A fresh store and database pool must read the same persisted session.
	reopenedPool, err := pgxpool.NewWithConfig(ctx, s.Pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	defer reopenedPool.Close()
	reopened := &Store{Pool: reopenedPool}
	if _, err = reopened.Authenticate(ctx, ss.Token, false); err != nil {
		t.Fatal(err)
	}
	if err = reopened.TouchSession(ctx, ss.Token); err != nil {
		t.Fatal(err)
	}
	expires = sessionExpiry(t, s, ctx, ss.Token)
	if expires.Before(time.Now().Add(29 * 24 * time.Hour)) {
		t.Fatal(expires)
	}
	if _, err = s.Authenticate(ctx, ss.Token, false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE auth_sessions SET expires_at=now() - interval '1 minute' WHERE token_hash=$1`, Hash(ss.Token)); err != nil {
		t.Fatal(err)
	}
	if err = reopened.TouchSession(ctx, ss.Token); err != nil {
		t.Fatal(err)
	}
	if expires = sessionExpiry(t, s, ctx, ss.Token); !expires.Before(time.Now()) {
		t.Fatal("an expired session was revived")
	}
	if _, err = reopened.Authenticate(ctx, ss.Token, false); errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
}


func TestSetupShortCircuitsWhenAlreadyConfigured(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "late-owner", "late-password-1234"); errorCode(err) != "already_configured" {
		t.Fatal(err)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='late-owner'`).Scan(&hits); err != nil || hits != 0 {
		t.Fatal("already-configured setup must not burn the attempt window", hits, err)
	}
}

func TestSetupFailureWindow(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO auth_login_failures(name_key,hits,window_start) VALUES('setup-owner',8,now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Setup(ctx, "Setup-Owner", "setup-password-1234"); errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key='setup-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Setup(ctx, "setup-owner", "setup-password-1234"); err != nil {
		t.Fatal(err)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='setup-owner'`).Scan(&hits); err != nil || hits != 0 {
		t.Fatal("successful setup must clear the attempt window", hits, err)
	}
}

func TestRegisterSharesLoginAttemptWindow(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "test-owner", "register-password-1234"); errorCode(err) != "conflict" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE auth_login_failures SET hits=8 WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(ctx, "Test-Owner", "register-password-1234"); errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "test-owner", "test-password-1234"); errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	ss, err := s.Register(ctx, "window-register", "register-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	if ss.Role != "owner" {
		t.Fatal(ss.Role)
	}
	var hits int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='window-register'`).Scan(&hits); err != nil || hits != 0 {
		t.Fatal("successful register must clear the attempt window", hits, err)
	}
}

func TestRegisterBurstStopsBeforePasswordHash(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	const n = 16
	codes := make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := s.Register(ctx, "burst-register", "register-password-1234")
			if err == nil {
				codes[i] = "ok"
				return
			}
			codes[i] = errorCode(err)
		}(i)
	}
	close(start)
	wg.Wait()
	ok, limited, conflict := 0, 0, 0
	for _, code := range codes {
		switch code {
		case "ok":
			ok++
		case "rate_limited":
			limited++
		case "conflict":
			conflict++
		default:
			t.Fatal(codes)
		}
	}
	// Eight claims pass the shared window; one creates the account and clears hits,
	// the other allowed callers hit conflict after hashing, and the rest are limited.
	if ok != 1 || conflict != 7 || limited != 8 {
		t.Fatal(ok, conflict, limited, codes)
	}
}

func TestRegisterWithoutInvitationGetsOwnWorkspace(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "register-guest", "short"); err == nil || errorCode(err) != "invalid_argument" {
		t.Fatal(err)
	}
	ss, err := s.Register(ctx, "register-guest", "register-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	if ss.Role != "owner" || ss.Workspace["name"] != "register-guest的工作室" {
		t.Fatal(ss.Role, ss.Workspace)
	}
	var ownerWorkspace string
	if err = s.Pool.QueryRow(ctx, `SELECT workspace_id FROM memberships m JOIN users u ON u.id=m.user_id WHERE lower(u.name)='test-owner'`).Scan(&ownerWorkspace); err != nil {
		t.Fatal(err)
	}
	if ss.Workspace["id"] == ownerWorkspace {
		t.Fatal("registration joined the existing workspace")
	}
	if _, err = s.Login(ctx, "register-guest", "register-password-1234"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Register(ctx, "Register-Guest", "register-password-1234"); err == nil || errorCode(err) != "conflict" {
		t.Fatal(err)
	}
}

func sessionExpiry(t *testing.T, s *Store, ctx context.Context, token string) time.Time {
	t.Helper()
	var expires time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT expires_at FROM auth_sessions WHERE token_hash=$1`, Hash(token)).Scan(&expires); err != nil {
		t.Fatal(err)
	}
	return expires
}
