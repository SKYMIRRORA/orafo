package data

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

var contactTestKey = []byte("contact-auth-test-hmac-key-32-bytes-minimum")

func TestContactNormalizationAndPrivateReceipt(t *testing.T) {
	for _, tc := range []struct{ method, address, want string }{
		{"email", " Person.Name+Tag@EXAMPLE.COM ", "person.name+tag@example.com"},
		{"phone", "13800138000", "+8613800138000"},
		{"phone", " +14155552671 ", "+14155552671"},
	} {
		got, err := NormalizeContact(tc.method, tc.address)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %s %v", tc, got, err)
		}
	}
	for _, tc := range []struct{ method, address string }{
		{"email", "Display <person@example.com>"}, {"email", "person@example.com\r\nBcc: a@example.com"},
		{"email", "person@localhost"}, {"email", "a@bad_domain.example"}, {"email", "a@-bad.example"},
		{"email", "名字@example.com"}, {"email", strings.Repeat("a", 65) + "@example.com"},
		{"phone", "4155552671"}, {"phone", "+0123456789"}, {"phone", "+86138 0013 8000"}, {"sms", "+14155552671"},
	} {
		if _, err := NormalizeContact(tc.method, tc.address); errorCode(err) != "invalid_argument" {
			t.Fatalf("accepted %+v: %v", tc, err)
		}
	}
	d := ContactCodeDelivery{ChallengeID: domain.ID(), Code: "314159", Address: "private@example.com", RetryAfter: 60}
	b, err := json.Marshal(d)
	if err != nil || strings.Contains(string(b), d.Code) || strings.Contains(string(b), d.Address) {
		t.Fatal(string(b), err)
	}
	if contactMAC(contactTestKey, "ab", "c") == contactMAC(contactTestKey, "a", "bc") {
		t.Fatal("ambiguous HMAC domain")
	}
	if _, err = (&Store{}).PrepareContactCode(context.Background(), Principal{}, "login", "email", "a@example.com", "", "peer", nil); errorCode(err) != "dependency_unavailable" {
		t.Fatal(err)
	}
	if _, err = (&Store{}).Contacts(context.Background(), Principal{TokenScope: "write"}); errorCode(err) != "forbidden" {
		t.Fatal(err)
	}
}

func contactEnable(t *testing.T, s *Store, p Principal, email, phone bool) LoginMethodSettings {
	t.Helper()
	ctx := context.Background()
	settings, err := s.LoginMethods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings, err = s.SaveLoginMethods(ctx, p, settings.Revision, email, phone)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func contactPrepare(t *testing.T, s *Store, p Principal, purpose, method, address, peer string) ContactCodeDelivery {
	t.Helper()
	password := ""
	if purpose == "bind" {
		password = "test-password-1234"
	}
	d, err := s.PrepareContactCode(context.Background(), p, purpose, method, address, password, peer, contactTestKey)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MarkContactCodeDelivery(context.Background(), d.ChallengeID, true); err != nil {
		t.Fatal(err)
	}
	return d
}

func contactCooldown(t *testing.T, s *Store, method, address string) {
	t.Helper()
	_, err := s.Pool.Exec(context.Background(), `UPDATE auth_contact_limits SET last_hit=clock_timestamp()-interval '61 seconds' WHERE key=$1`, "send:target:"+contactMAC(contactTestKey, method, address))
	if err != nil {
		t.Fatal(err)
	}
}

func contactBind(t *testing.T, s *Store, p Principal, method, address string) Contact {
	t.Helper()
	d := contactPrepare(t, s, p, "bind", method, address, "binding-peer")
	c, err := s.BindContactCode(context.Background(), p, d.ChallengeID, d.Code, "binding-peer", contactTestKey)
	if err != nil {
		t.Fatal(err)
	}
	contactCooldown(t, s, method, c.Address)
	return c
}

func TestContactDefaultClosedAndSettingsCAS(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	settings, err := s.LoginMethods(ctx)
	if err != nil || settings.EmailEnabled || settings.PhoneEnabled || settings.Revision != 1 {
		t.Fatal(settings, err)
	}
	_, err = s.PrepareContactCode(ctx, Principal{}, "login", "email", "private@example.com", "", "peer", contactTestKey)
	if errorCode(err) != "forbidden" {
		t.Fatal(err)
	}
	var count int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_contact_codes`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	updated := contactEnable(t, s, p, true, false)
	if updated.Revision != 2 || !updated.EmailEnabled || updated.PhoneEnabled {
		t.Fatal(updated)
	}
	_, err = s.SaveLoginMethods(ctx, p, 1, false, true)
	if errorCode(err) != "conflict" {
		t.Fatal(err)
	}
	same, err := s.SaveLoginMethods(ctx, p, 2, true, false)
	if err != nil || same.Revision != 2 {
		t.Fatal(same, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_contact_audit WHERE action='settings'`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestContactEmailAndPhoneBoundLoginAndOriginalPassword(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, true)
	for _, tc := range []struct{ method, address string }{{"email", "Person.Name+tag@example.com"}, {"phone", "13800138000"}} {
		c := contactBind(t, s, p, tc.method, tc.address)
		d := contactPrepare(t, s, Principal{}, "login", tc.method, c.Address, "login-peer")
		var digest string
		var state string
		if err := s.Pool.QueryRow(ctx, `SELECT code_digest,state FROM auth_contact_codes WHERE id=$1`, d.ChallengeID).Scan(&digest, &state); err != nil || digest == d.Code || len(digest) != 64 || state != "delivered" {
			t.Fatal(digest, state, err)
		}
		method, err := s.ContactCodeMethod(ctx, d.ChallengeID)
		if err != nil || method != tc.method {
			t.Fatal(method, err)
		}
		ss, err := s.LoginWithContactCode(ctx, d.ChallengeID, d.Code, "login-peer", contactTestKey)
		if err != nil || ss.Principal.UserID != p.UserID || ss.Principal.WorkspaceID != p.WorkspaceID || ss.Token == "" || ss.CSRFToken == "" {
			t.Fatal(ss, err)
		}
		if _, err = s.LoginWithContactCode(ctx, d.ChallengeID, d.Code, "login-peer", contactTestKey); errorCode(err) != "unauthenticated" {
			t.Fatal("replay", err)
		}
		if err = s.Pool.QueryRow(ctx, `SELECT state FROM auth_contact_codes WHERE id=$1`, d.ChallengeID).Scan(&state); err != nil || state != "consumed" {
			t.Fatal(state, err)
		}
	}
	contacts, err := s.Contacts(ctx, p)
	if err != nil || len(contacts) != 2 {
		t.Fatal(contacts, err)
	}
	if _, err = s.Login(ctx, "test-owner", "test-password-1234"); err != nil {
		t.Fatal("original password changed", err)
	}
}

func TestContactUnknownDeliveryNeverRegistersOrLinksProfile(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	if _, err := s.Pool.Exec(ctx, `UPDATE users SET name='test-owner@example.com' WHERE id=$1`, p.UserID); err != nil {
		t.Fatal(err)
	}
	d := contactPrepare(t, s, Principal{}, "login", "email", "test-owner@example.com", "unknown-peer")
	if _, err := s.LoginWithContactCode(ctx, d.ChallengeID, d.Code, "unknown-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	var users, contacts int
	if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM auth_verified_contacts)`).Scan(&users, &contacts); err != nil || users != 1 || contacts != 0 {
		t.Fatal(users, contacts, err)
	}
	if _, err := s.BindContactCode(ctx, p, d.ChallengeID, d.Code, "unknown-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("login code accepted as binding", err)
	}
}

func TestContactWrongExpiredPendingAndFailedCode(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	contactBind(t, s, p, "email", "expiry@example.com")
	for _, state := range []string{"pending", "failed", "expired", "wrong"} {
		contactCooldown(t, s, "email", "expiry@example.com")
		d, err := s.PrepareContactCode(ctx, Principal{}, "login", "email", "expiry@example.com", "", "expiry-peer", contactTestKey)
		if err != nil {
			t.Fatal(err)
		}
		switch state {
		case "failed":
			err = s.MarkContactCodeDelivery(ctx, d.ChallengeID, false)
		case "expired":
			err = s.MarkContactCodeDelivery(ctx, d.ChallengeID, true)
			if err == nil {
				_, err = s.Pool.Exec(ctx, `UPDATE auth_contact_codes SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, d.ChallengeID)
			}
		case "wrong":
			err = s.MarkContactCodeDelivery(ctx, d.ChallengeID, true)
			if d.Code == "000000" {
				d.Code = "000001"
			} else {
				d.Code = "000000"
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.LoginWithContactCode(ctx, d.ChallengeID, d.Code, "expiry-peer", contactTestKey); errorCode(err) != "unauthenticated" {
			t.Fatal(state, err)
		}
	}
}

func TestContactConcurrentVerificationCreatesOneSession(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	contactBind(t, s, p, "email", "race@example.com")
	d := contactPrepare(t, s, Principal{}, "login", "email", "race@example.com", "race-peer")
	var before int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_sessions`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	const n = 12
	codes := make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := s.LoginWithContactCode(ctx, d.ChallengeID, d.Code, "race-peer", contactTestKey)
			if err == nil {
				codes[i] = "success"
			} else {
				codes[i] = errorCode(err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	success := 0
	for _, code := range codes {
		if code == "success" {
			success++
		} else if code != "unauthenticated" && code != "rate_limited" {
			t.Fatal(codes)
		}
	}
	var after int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_sessions`).Scan(&after); err != nil || success != 1 || after != before+1 {
		t.Fatal(success, before, after, codes, err)
	}
}

func TestContactFailureLimitSurvivesResendAndSettingsChangeInvalidatesCodes(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	contactBind(t, s, p, "email", "retry@example.com")
	d := contactPrepare(t, s, Principal{}, "login", "email", "retry@example.com", "retry-peer")
	wrong := "000000"
	if d.Code == wrong {
		wrong = "000001"
	}
	// Binding consumed one target attempt; seven wrong attempts exhaust the same persisted bucket.
	for range 7 {
		if _, err := s.LoginWithContactCode(ctx, d.ChallengeID, wrong, "retry-peer", contactTestKey); errorCode(err) != "unauthenticated" {
			t.Fatal(err)
		}
	}
	contactCooldown(t, s, "email", "retry@example.com")
	newCode := contactPrepare(t, s, Principal{}, "login", "email", "retry@example.com", "retry-peer")
	if _, err := s.LoginWithContactCode(ctx, newCode.ChallengeID, newCode.Code, "retry-peer", contactTestKey); errorCode(err) != "rate_limited" {
		t.Fatal("resend reset failures", err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE auth_contact_limits SET window_start=clock_timestamp()-interval '16 minutes' WHERE key LIKE 'verify:%'`); err != nil {
		t.Fatal(err)
	}
	contactEnable(t, s, p, false, false)
	contactEnable(t, s, p, true, false)
	if _, err := s.LoginWithContactCode(ctx, newCode.ChallengeID, newCode.Code, "retry-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("re-enabled resurrected code", err)
	}
	contactCooldown(t, s, "email", "retry@example.com")
	fresh := contactPrepare(t, s, Principal{}, "login", "email", "retry@example.com", "retry-peer")
	if _, err := s.LoginWithContactCode(ctx, fresh.ChallengeID, fresh.Code, "retry-peer", contactTestKey); err != nil {
		t.Fatal(err)
	}
}

func TestContactBindingActorUniquenessPasswordAndRemoval(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	other, err := s.Register(ctx, "contact-other", "test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareContactCode(ctx, p, "bind", "email", "owned@example.com", "wrong-password", "owner-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	d := contactPrepare(t, s, p, "bind", "email", "owned@example.com", "owner-peer")
	if _, err = s.BindContactCode(ctx, other.Principal, d.ChallengeID, d.Code, "owner-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("actor swap", err)
	}
	if _, err = s.BindContactCode(ctx, p, d.ChallengeID, d.Code, "owner-peer", contactTestKey); err != nil {
		t.Fatal(err)
	}
	contactCooldown(t, s, "email", "owned@example.com")
	collision := contactPrepare(t, s, other.Principal, "bind", "email", "owned@example.com", "other-peer")
	if _, err = s.BindContactCode(ctx, other.Principal, collision.ChallengeID, collision.Code, "other-peer", contactTestKey); errorCode(err) != "conflict" {
		t.Fatal("identity merged", err)
	}
	contactCooldown(t, s, "email", "owned@example.com")
	login := contactPrepare(t, s, Principal{}, "login", "email", "owned@example.com", "remove-peer")
	if err = s.DeleteContact(ctx, p, "email", "wrong-password"); errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	if err = s.DeleteContact(ctx, p, "email", "test-password-1234"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.LoginWithContactCode(ctx, login.ChallengeID, login.Code, "remove-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("unbind retained login", err)
	}
	contacts, err := s.Contacts(ctx, p)
	if err != nil || len(contacts) != 0 {
		t.Fatal(contacts, err)
	}
	if _, err = s.Login(ctx, "test-owner", "test-password-1234"); err != nil {
		t.Fatal(err)
	}
}

func TestContactPersistentSendLimitsAndBudget(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	d, err := s.PrepareContactCode(ctx, Principal{}, "login", "email", "limited@example.com", "", "limited-peer", contactTestKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareContactCode(ctx, Principal{}, "login", "email", "LIMITED@example.com", "", "different-peer", contactTestKey); errorCode(err) != "rate_limited" {
		t.Fatal("identity cooldown bypass", err)
	}
	var hits int
	if err = s.Pool.QueryRow(ctx, `SELECT hits FROM auth_contact_limits WHERE key='send:global'`).Scan(&hits); err != nil || hits != 1 {
		t.Fatal("rejected cooldown burned global budget", hits, err)
	}
	if err = s.MarkContactCodeDelivery(ctx, d.ChallengeID, false); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 5; i++ {
		contactCooldown(t, s, "email", "limited@example.com")
		if _, err = s.PrepareContactCode(ctx, Principal{}, "login", "email", "limited@example.com", "", fmt.Sprintf("peer-%d", i), contactTestKey); err != nil {
			t.Fatal(err)
		}
	}
	contactCooldown(t, s, "email", "limited@example.com")
	if _, err = s.PrepareContactCode(ctx, Principal{}, "login", "email", "limited@example.com", "", "sixth-peer", contactTestKey); errorCode(err) != "rate_limited" {
		t.Fatal("identity window bypass", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE auth_contact_limits SET hits=999 WHERE key='send:global'`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareContactCode(ctx, Principal{}, "login", "email", "last-budget@example.com", "", "budget-peer", contactTestKey); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareContactCode(ctx, Principal{}, "login", "email", "over-budget@example.com", "", "budget-peer", contactTestKey); errorCode(err) != "rate_limited" {
		t.Fatal("global budget bypass", err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT hits FROM auth_contact_limits WHERE key='send:global'`).Scan(&hits); err != nil || hits != 1000 {
		t.Fatal(hits, err)
	}
}

func TestContactDisabledMembershipAndLateDelivery(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	contactBind(t, s, p, "email", "disabled@example.com")
	d := contactPrepare(t, s, Principal{}, "login", "email", "disabled@example.com", "disabled-peer")
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginWithContactCode(ctx, d.ChallengeID, d.Code, "disabled-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("disabled membership logged in", err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	contactCooldown(t, s, "email", "disabled@example.com")
	pending, err := s.PrepareContactCode(ctx, Principal{}, "login", "email", "disabled@example.com", "", "disabled-peer", contactTestKey)
	if err != nil {
		t.Fatal(err)
	}
	contactEnable(t, s, p, false, false)
	if err = s.MarkContactCodeDelivery(ctx, pending.ChallengeID, true); errorCode(err) != "unauthenticated" {
		t.Fatal("delivery accepted after channel shutdown", err)
	}
	var state string
	if err = s.Pool.QueryRow(ctx, `SELECT state FROM auth_contact_codes WHERE id=$1`, pending.ChallengeID).Scan(&state); err != nil || state != "failed" {
		t.Fatal(state, err)
	}
	if !pending.ExpiresAt.After(time.Now().Add(4 * time.Minute)) {
		t.Fatal(pending.ExpiresAt)
	}
}

func TestContactSendLimitsAcrossIndependentPools(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, false)
	secondPool, err := pgxpool.NewWithConfig(ctx, s.Pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	defer secondPool.Close()
	second := &Store{Pool: secondPool}
	const requests = 24
	results := make([]string, requests)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range requests {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			store := s
			if i%2 == 0 {
				store = second
			}
			_, e := store.PrepareContactCode(ctx, Principal{}, "login", "email", fmt.Sprintf("parallel-%d@example.com", i), "", "same-network-peer", contactTestKey)
			if e == nil {
				results[i] = "success"
			} else {
				results[i] = errorCode(e)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	accepted, limited := 0, 0
	for _, result := range results {
		switch result {
		case "success":
			accepted++
		case "rate_limited":
			limited++
		default:
			t.Fatal(results)
		}
	}
	var hits int
	if err = second.Pool.QueryRow(ctx, `SELECT hits FROM auth_contact_limits WHERE key='send:global'`).Scan(&hits); err != nil || accepted != 20 || limited != 4 || hits != 20 {
		t.Fatal(accepted, limited, hits, err)
	}
}

func TestContactPasswordProofSharesLoginFailureBudget(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	for range 4 {
		if _, err := s.Login(ctx, "TEST-OWNER", "wrong-password"); errorCode(err) != "unauthenticated" {
			t.Fatal(err)
		}
	}
	for range 4 {
		if err := s.contactPassword(ctx, p, "wrong-password"); errorCode(err) != "unauthenticated" {
			t.Fatal(err)
		}
	}
	if _, err := s.Login(ctx, "test-owner", "test-password-1234"); errorCode(err) != "rate_limited" {
		t.Fatal("binding proof bypassed shared password budget", err)
	}
	if err := s.contactPassword(ctx, p, "test-password-1234"); errorCode(err) != "rate_limited" {
		t.Fatal("login lock bypassed by binding proof", err)
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_login_failures WHERE name_key='test-owner'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "test-owner", "wrong-password"); errorCode(err) != "unauthenticated" {
		t.Fatal(err)
	}
	if err := s.contactPassword(ctx, p, "test-password-1234"); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='test-owner'`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("successful password proof did not clear its shared failures", remaining, err)
	}
}

func TestContactPendingProofsCannotSurviveMembershipChanges(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	contactEnable(t, s, p, true, true)
	contactBind(t, s, p, "email", "membership-fence@example.com")
	login := contactPrepare(t, s, Principal{}, "login", "email", "membership-fence@example.com", "membership-peer")
	bind := contactPrepare(t, s, p, "bind", "phone", "+8613800138000", "membership-peer")
	// Mirror the durable membership generation movement made by UpdateMember.
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp(),updated_at=clock_timestamp()-interval '1 day',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL,updated_at=clock_timestamp()-interval '1 day',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginWithContactCode(ctx, login.ChallengeID, login.Code, "membership-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("re-enabled membership resurrected original login proof", err)
	}
	if _, err := s.BindContactCode(ctx, p, bind.ChallengeID, bind.Code, "membership-peer", contactTestKey); errorCode(err) != "unauthenticated" {
		t.Fatal("re-enabled membership resurrected original binding proof", err)
	}
	contactCooldown(t, s, "email", "membership-fence@example.com")
	fresh := contactPrepare(t, s, Principal{}, "login", "email", "membership-fence@example.com", "membership-peer")
	if _, err := s.LoginWithContactCode(ctx, fresh.ChallengeID, fresh.Code, "membership-peer", contactTestKey); err != nil {
		t.Fatal("fresh proof rejected after membership restored", err)
	}
}

func TestContactSettingsRejectDisabledCurrentWorkspaceDespiteOtherMembership(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	otherWorkspace := domain.ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other admin workspace')`, otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), p.UserID, otherWorkspace); err != nil {
		t.Fatal(err)
	}
	settings, err := s.LoginMethods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp(),revision=revision+1 WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveLoginMethods(ctx, p, settings.Revision, true, false); errorCode(err) != "forbidden" {
		t.Fatal("other workspace revived stale admin principal", err)
	}
	unchanged, err := s.LoginMethods(ctx)
	if err != nil || unchanged.Revision != settings.Revision || unchanged.EmailEnabled {
		t.Fatal(unchanged, err)
	}
	current := Principal{UserID: p.UserID, WorkspaceID: otherWorkspace, Role: "owner"}
	if _, err = s.SaveLoginMethods(ctx, current, settings.Revision, true, false); err != nil {
		t.Fatal(err)
	}
	current.TokenScope = "write"
	if _, err = s.SaveLoginMethods(ctx, current, settings.Revision+1, false, false); errorCode(err) != "forbidden" {
		t.Fatal("bearer changed global settings", err)
	}
}
