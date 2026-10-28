package data

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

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
