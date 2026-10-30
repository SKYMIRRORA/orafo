package data

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestAccountSecurityPGPasswordChangeRejectsPreviouslyVerifiedInvitation(t *testing.T) {
	s, p, _ := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	current, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	host, err := s.Register(ctx, "invitation-security-host", "invitation-host-password")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.GrantTier(ctx, host.Principal.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	invite, err := s.CreateInvitation(ctx, host.Principal, "viewer", 1)
	if err != nil {
		t.Fatal(err)
	}
	// This fixture-only barrier is after invitation bcrypt and before any new
	// membership/session. Real password change can therefore commit while the
	// original invitation request still carries its prevalidated old hash.
	const barrier = 103015601
	blocker, err := s.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Release()
	if _, err = blocker.Exec(ctx, `SELECT pg_advisory_lock($1)`, int64(barrier)); err != nil {
		t.Fatal(err)
	}
	defer blocker.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, int64(barrier))
	if _, err = s.Pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION account_security_pause_invitation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF OLD.name_key='test-owner' THEN PERFORM pg_advisory_xact_lock(%d); END IF; RETURN OLD; END $$; CREATE TRIGGER account_security_pause_invitation BEFORE DELETE ON auth_login_failures FOR EACH ROW EXECUTE FUNCTION account_security_pause_invitation()`, barrier)); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		session Session
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		ss, e := s.AcceptInvitationWithMode(ctx, domain.String(invite, "token"), "test-owner", "test-password-1234", "existing")
		done <- outcome{ss, e}
	}()
	paused := false
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		if err = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND classid=0 AND objid=$1 AND NOT granted)`, uint32(barrier)).Scan(&paused); err != nil {
			t.Fatal(err)
		}
		if paused {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !paused {
		t.Fatal("invitation did not reach the post-bcrypt barrier")
	}
	changed, err := s.ChangeOwnAccountPassword(ctx, p, current.Token, ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "test-password-1234", NewPassword: "new-invitation-password"})
	if err != nil || changed.Kind != "password" {
		t.Fatal("real password change did not commit", err)
	}
	if _, err = blocker.Exec(ctx, `SELECT pg_advisory_unlock($1)`, int64(barrier)); err != nil {
		t.Fatal(err)
	}
	var stale outcome
	select {
	case stale = <-done:
	case <-ctx.Done():
		t.Fatal("invitation did not return after the barrier")
	}
	if stale.err == nil {
		_, authErr := s.Authenticate(ctx, stale.session.Token, false)
		if authErr == nil {
			t.Fatal("previously verified old password minted a surviving invitation session after password change")
		}
		t.Fatal("old invitation incorrectly reported success after password change")
	}
	if errorCode(stale.err) != "unauthenticated" {
		t.Fatal("old credential was not rejected at the final invitation gate", stale.err)
	}
	var members, sessions int
	var unconsumed bool
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE workspace_id=$1 AND user_id=$2`, host.Principal.WorkspaceID, p.UserID).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_sessions WHERE workspace_id=$1 AND user_id=$2`, host.Principal.WorkspaceID, p.UserID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT accepted_at IS NULL AND accepted_by IS NULL FROM workspace_invitations WHERE token_hash=$1`, Hash(domain.String(invite, "token"))).Scan(&unconsumed); err != nil {
		t.Fatal(err)
	}
	if members != 0 || sessions != 0 || !unconsumed {
		t.Fatal("stale credential left membership, session or consumed invitation", members, sessions, unconsumed)
	}
	accepted, err := s.AcceptInvitationWithMode(ctx, domain.String(invite, "token"), "test-owner", "new-invitation-password", "existing")
	if err != nil || accepted.Principal.UserID != p.UserID || accepted.Principal.WorkspaceID != host.Principal.WorkspaceID {
		t.Fatal("current credential could not consume the original invitation", err)
	}
	if _, err = s.Authenticate(ctx, accepted.Token, false); err != nil {
		t.Fatal("valid invitation no longer issued its browser session", err)
	}
}

func TestAccountSecurityPGPasswordReceiptAndPrivateSessionRevocation(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	current, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	extra, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	in := ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "test-password-1234", NewPassword: "new-password-5678"}
	wrong := in
	wrong.RequestID = domain.ID()
	wrong.CurrentPassword = "wrong-password"
	if _, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, wrong); errorCode(err) != "invalid_argument" {
		t.Fatal("wrong current credential changed password", err)
	}
	receipt, err := s.ChangeOwnAccountPassword(ctx, p, current.Token, in)
	if err != nil || receipt.Kind != "password" || receipt.RevokedSessions < 1 {
		t.Fatal(receipt, err)
	}
	if _, err = s.Authenticate(ctx, extra.Token, false); errorCode(err) != "unauthenticated" {
		t.Fatal("other session was not revoked", err)
	}
	if _, err = s.Authenticate(ctx, current.Token, false); err != nil {
		t.Fatal("current session needed for original recovery was lost", err)
	}
	var savedHash string
	if err = s.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, p.UserID).Scan(&savedHash); err != nil {
		t.Fatal(err)
	}
	if cost, costErr := bcrypt.Cost([]byte(savedHash)); costErr != nil || cost < 12 {
		t.Fatal("password change weakened original bcrypt work factor", cost, costErr)
	}
	replay, err := s.ChangeOwnAccountPassword(ctx, p, current.Token, in)
	if err != nil || replay != receipt {
		t.Fatal("original password request was rerun", replay, err)
	}
	changed := in
	changed.NewPassword = "different-new-password"
	if _, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, changed); errorCode(err) != "conflict" {
		t.Fatal("same original ID changed password again", err)
	}
	original, err := s.OwnAccountSecurityReceipt(ctx, p, current.Token, in.RequestID)
	if err != nil || original != receipt {
		t.Fatal(original, err)
	}
	if _, err = s.Login(ctx, "test-owner", in.CurrentPassword); errorCode(err) != "unauthenticated" {
		t.Fatal("old password still logged in", err)
	}
	newer, err := s.Login(ctx, "test-owner", in.NewPassword)
	if err != nil {
		t.Fatal("new credential did not work", err)
	}
	sessions, err := s.OwnAccountSessions(ctx, p, current.Token)
	if err != nil || len(sessions.Sessions) != 2 {
		t.Fatal(sessions, err)
	}
	target := ""
	for _, row := range sessions.Sessions {
		if row.Current {
			if _, err = s.RevokeOtherOwnSessions(ctx, p, current.Token, RevokeOwnSessions{RequestID: domain.ID(), TargetSessionID: row.ID}); errorCode(err) != "invalid_argument" {
				t.Fatal("security panel revoked its own recovery session", err)
			}
		}
		if !row.Current {
			target = row.ID
		}
	}
	revoke := RevokeOwnSessions{RequestID: domain.ID(), TargetSessionID: target}
	revoked, err := s.RevokeOtherOwnSessions(ctx, p, current.Token, revoke)
	if err != nil || revoked.RevokedSessions != 1 {
		t.Fatal(revoked, err)
	}
	again, err := s.RevokeOtherOwnSessions(ctx, p, current.Token, revoke)
	if err != nil || again != revoked {
		t.Fatal("revoke replay changed receipt", again, err)
	}
	if _, err = s.Authenticate(ctx, newer.Token, false); errorCode(err) != "unauthenticated" {
		t.Fatal("target browser still valid", err)
	}
	other, err := s.Register(ctx, "security-other", "security-other-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.OwnAccountSecurityReceipt(ctx, other.Principal, other.Token, in.RequestID); errorCode(err) != "not_found" {
		t.Fatal("another actor read private security receipt", err)
	}
	foreign, err := s.OwnAccountSessions(ctx, other.Principal, other.Token)
	if err != nil || len(foreign.Sessions) != 1 {
		t.Fatal(foreign, err)
	}
	foreignTarget, err := s.RevokeOtherOwnSessions(ctx, p, current.Token, RevokeOwnSessions{RequestID: domain.ID(), TargetSessionID: foreign.Sessions[0].ID})
	if err != nil || foreignTarget.RevokedSessions != 0 {
		t.Fatal("foreign session target disclosed or changed", foreignTarget, err)
	}
	if _, err = s.Authenticate(ctx, other.Token, false); err != nil {
		t.Fatal("another actor's session was revoked", err)
	}
	bearer := p
	bearer.TokenScope = "write"
	if _, err = s.OwnAccountSessions(ctx, bearer, current.Token); errorCode(err) != "forbidden" {
		t.Fatal("bearer inspected browser sessions", err)
	}
	var raw string
	if err = s.Pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(c))::text FROM account_security_commands c WHERE actor_id=$1`, p.UserID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{in.CurrentPassword, in.NewPassword, current.Token, "password_hash", "csrf_token"} {
		if strings.Contains(raw, secret) {
			t.Fatal("security receipt retained secret material")
		}
	}
	public, _ := json.Marshal(sessions)
	for _, secret := range []string{current.Token, "token_hash", "csrf"} {
		if strings.Contains(string(public), secret) {
			t.Fatal("session metadata exposed credential")
		}
	}
}

func TestAccountSecurityPGPasswordLoginFinalGateRejectsPrevalidatedOldHash(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	current, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	var oldHash string
	if err = s.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, p.UserID).Scan(&oldHash); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "test-password-1234", NewPassword: "changed-after-verify"}); err != nil {
		t.Fatal(err)
	}
	// Negative control: the old finalizer blindly creates a valid session even
	// after credential change. This shows why deleting existing sessions alone
	// cannot close the paused-bcrypt/late-issuance race.
	legacy, err := s.newSession(ctx, p.UserID, p.WorkspaceID)
	if err != nil {
		t.Fatal("legacy finalizer control did not issue", err)
	}
	if _, err = s.Authenticate(ctx, legacy.Token, false); err != nil {
		t.Fatal("legacy negative control did not reproduce stale issuance", err)
	}
	if _, err = s.newPasswordSession(ctx, p.UserID, p.WorkspaceID, oldHash); errorCode(err) != "unauthenticated" {
		t.Fatal("final gate accepted a prevalidated old hash", err)
	}
	if err = s.Logout(ctx, legacy.Token); err != nil {
		t.Fatal(err)
	}
}

func TestAccountSecurityPGActualOldPasswordLoginRacesChange(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	current, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	password := "test-password-1234"
	for i := 0; i < 4; i++ {
		next := fmt.Sprintf("new-secure-password-%d", i)
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var login Session
		var loginErr, changeErr error
		go func() { defer wg.Done(); <-start; login, loginErr = s.Login(ctx, "test-owner", password) }()
		go func() {
			defer wg.Done()
			<-start
			_, changeErr = s.ChangeOwnAccountPassword(ctx, p, current.Token, ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: password, NewPassword: next})
		}()
		close(start)
		wg.Wait()
		if changeErr != nil {
			t.Fatal("credential change lost current authority", changeErr)
		}
		if loginErr == nil {
			if _, err = s.Authenticate(ctx, login.Token, false); errorCode(err) != "unauthenticated" {
				t.Fatal("racing old-password login survived password change", err)
			}
		} else if errorCode(loginErr) != "unauthenticated" {
			t.Fatal(loginErr)
		}
		rows, err := s.OwnAccountSessions(ctx, p, current.Token)
		if err != nil || len(rows.Sessions) != 1 || !rows.Sessions[0].Current {
			t.Fatal("stale login survived serialized final gate", rows, err)
		}
		password = next
	}
}

func TestAccountSecurityPGFreshMembershipAndBoundedPasswordChecks(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	current, err := s.Login(ctx, "test-owner", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		_, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "incorrect-password", NewPassword: "candidate-password"})
		if errorCode(err) != "invalid_argument" {
			t.Fatal("credential check did not reject", i, err)
		}
	}
	_, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "test-password-1234", NewPassword: "candidate-password"})
	if errorCode(err) != "rate_limited" {
		t.Fatal("ninth check was not bounded", err)
	}
	if _, err = s.Login(ctx, "test-owner", "test-password-1234"); err != nil {
		t.Fatal("throttle changed original credential or login limiter", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE account_password_checks SET window_start=now()-interval '16 minutes' WHERE actor_id=$1`, p.UserID); err != nil {
		t.Fatal(err)
	}
	original := ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "test-password-1234", NewPassword: "candidate-password"}
	if _, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, original); err != nil {
		t.Fatal("bounded checks did not expire", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.OwnAccountSessions(ctx, p, current.Token); errorCode(err) != "forbidden" {
		t.Fatal("revoked member listed sessions using stale principal", err)
	}
	if _, err = s.OwnAccountSecurityReceipt(ctx, p, current.Token, original.RequestID); errorCode(err) != "forbidden" {
		t.Fatal("revoked member recovered private command", err)
	}
	if _, err = s.RevokeOtherOwnSessions(ctx, p, current.Token, RevokeOwnSessions{RequestID: domain.ID()}); errorCode(err) != "forbidden" {
		t.Fatal("revoked member changed sessions", err)
	}
	if _, err = s.ChangeOwnAccountPassword(ctx, p, current.Token, ChangeOwnPassword{RequestID: domain.ID(), CurrentPassword: "candidate-password", NewPassword: "another-password"}); errorCode(err) != "forbidden" {
		t.Fatal("revoked member changed password", err)
	}
}
