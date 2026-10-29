package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// These fixtures contain only synthetic accounts in testAPI's private schema.
// Keep response bodies, passwords, hashes and one-time invitations out of logs.
func invitationPasswordRow(t *testing.T, response *httptest.ResponseRecorder, status int) domain.Row {
	t.Helper()
	if response.Code != status {
		t.Fatalf("invitation password regression HTTP %d, want %d", response.Code, status)
	}
	row := domain.Row{}
	if json.Unmarshal(response.Body.Bytes(), &row) != nil {
		t.Fatal("invitation password regression returned invalid JSON")
	}
	return row
}

func invitationPasswordInvite(t *testing.T, api *Server, cookie *http.Cookie, csrf string) domain.Row {
	t.Helper()
	return invitationPasswordRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer"}, cookie, csrf), 201)
}

func invitationPasswordAccept(t *testing.T, api *Server, invite domain.Row, name, password, mode string, status int) domain.Row {
	t.Helper()
	body := domain.Row{"token": invite["token"], "name": name, "password": password}
	if mode != "" {
		body["accountMode"] = mode
	}
	return invitationPasswordRow(t, request(api, "POST", "/api/v1/invitations/accept", body, nil, ""), status)
}

func invitationPasswordCounts(t *testing.T, store *data.Store) [4]int {
	t.Helper()
	var counts [4]int
	if store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM memberships),(SELECT count(*) FROM auth_sessions),(SELECT count(*) FROM workspace_audit)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3]) != nil {
		t.Fatal("cannot read synthetic invitation mutation counts")
	}
	return counts
}

func invitationPasswordWantCounts(t *testing.T, store *data.Store, want [4]int) {
	t.Helper()
	if got := invitationPasswordCounts(t, store); got != want {
		t.Fatalf("unexpected user/member/session/audit counts: got %v, want %v", got, want)
	}
}

func invitationPasswordWantActive(t *testing.T, store *data.Store, invite domain.Row) {
	t.Helper()
	var active bool
	id := domain.String(domain.DecodeRow(invite["invitation"]), "id")
	if store.Pool.QueryRow(context.Background(), `SELECT accepted_at IS NULL AND accepted_by IS NULL AND revoked_at IS NULL AND expires_at>clock_timestamp() FROM workspace_invitations WHERE id=$1`, id).Scan(&active) != nil || !active {
		t.Fatal("rejected acceptance consumed or changed the synthetic invitation")
	}
}

func invitationPasswordLegacyAccount(t *testing.T, store *data.Store, name, password string) (data.Session, string) {
	t.Helper()
	ctx := context.Background()
	session, err := store.Register(ctx, name, "synthetic-initial-password")
	if err != nil {
		t.Fatal("cannot create synthetic legacy account")
	}
	// Registration correctly enforces today's policy. Only this private fixture
	// installs a real bcrypt hash representing a pre-existing legacy password.
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal("cannot hash synthetic legacy password")
	}
	changed, err := store.Pool.Exec(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, session.Principal.UserID, string(hash))
	if err != nil || changed.RowsAffected() != 1 {
		t.Fatal("cannot set synthetic legacy account hash")
	}
	return session, string(hash)
}

func TestInvitationExistingPasswordReusesLegacyUTF8Accounts(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	for _, tc := range []struct {
		name     string
		password string
	}{
		{"ascii_one_byte", "q"},
		{"ascii_nine_bytes", "abcdefghi"},
		{"utf8_nine_bytes", strings.Repeat("密", 3)},
		{"utf8_seventy_two_bytes", strings.Repeat("密", 24)},
		{"whitespace_one_byte", " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			name := "legacy-" + tc.name
			legacy, originalHash := invitationPasswordLegacyAccount(t, store, name, tc.password)
			uid, sourceWorkspace := legacy.Principal.UserID, legacy.Principal.WorkspaceID
			var sourceMembership string
			if store.Pool.QueryRow(ctx, `SELECT id FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND role='owner' AND disabled_at IS NULL`, uid, sourceWorkspace).Scan(&sourceMembership) != nil {
				t.Fatal("synthetic original owner membership missing")
			}
			login := invitationPasswordRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": name, "password": tc.password, "workspaceId": sourceWorkspace}, nil, ""), 200)
			if domain.String(domain.DecodeRow(login["user"]), "id") != uid || domain.String(domain.DecodeRow(login["workspace"]), "id") != sourceWorkspace {
				t.Fatal("ordinary login did not retain the synthetic original identity")
			}
			invite := invitationPasswordInvite(t, api, cookie, csrf)
			before := invitationPasswordCounts(t, store)
			joined := invitationPasswordAccept(t, api, invite, strings.ToUpper(name), tc.password, "existing", 201)
			if domain.String(domain.DecodeRow(joined["user"]), "id") != uid || domain.String(domain.DecodeRow(joined["workspace"]), "id") != owner.WorkspaceID || joined["role"] != "viewer" {
				t.Fatal("existing invitation did not retain original identity and invited role")
			}
			want := before
			want[1]++
			want[2]++
			want[3]++
			invitationPasswordWantCounts(t, store, want)
			var originalIntact, targetIntact, accepted bool
			var storedHash string
			if store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE id=$1 AND user_id=$2 AND workspace_id=$3 AND role='owner' AND disabled_at IS NULL),EXISTS(SELECT 1 FROM memberships WHERE user_id=$2 AND workspace_id=$4 AND role='viewer' AND disabled_at IS NULL),(SELECT password_hash FROM users WHERE id=$2),(SELECT accepted_by=$2 AND accepted_at IS NOT NULL FROM workspace_invitations WHERE id=$5)`, sourceMembership, uid, sourceWorkspace, owner.WorkspaceID, domain.String(domain.DecodeRow(invite["invitation"]), "id")).Scan(&originalIntact, &targetIntact, &storedHash, &accepted) != nil || !originalIntact || !targetIntact || !accepted || storedHash != originalHash {
				t.Fatal("existing invitation changed account credentials, source membership or acceptance identity")
			}
			invitationPasswordAccept(t, api, invite, name, tc.password, "existing", 409)
			invitationPasswordWantCounts(t, store, want)
		})
	}
}

func TestInvitationExistingShortPasswordFailuresDoNotMutateIdentity(t *testing.T) {
	api, store, _, cookie, csrf := managementOwner(t)
	legacy, originalHash := invitationPasswordLegacyAccount(t, store, "short-existing-account", "q")
	invite := invitationPasswordInvite(t, api, cookie, csrf)
	before := invitationPasswordCounts(t, store)
	wrong := invitationPasswordAccept(t, api, invite, "short-existing-account", "z", "existing", 401)
	invitationPasswordWantCounts(t, store, before)
	invitationPasswordWantActive(t, store, invite)
	missing := invitationPasswordAccept(t, api, invite, "short-missing-account", "z", "existing", 401)
	if wrong["code"] != "unauthenticated" || missing["code"] != wrong["code"] || missing["message"] != wrong["message"] {
		t.Fatal("short existing-password errors disclose whether an account exists")
	}
	invitationPasswordWantCounts(t, store, before)
	invitationPasswordWantActive(t, store, invite)
	var storedHash string
	if store.Pool.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id=$1`, legacy.Principal.UserID).Scan(&storedHash) != nil || storedHash != originalHash {
		t.Fatal("failed acceptance changed the synthetic original password hash")
	}
	for _, name := range []string{"short-existing-account", "short-missing-account"} {
		var hits int
		if store.Pool.QueryRow(context.Background(), `SELECT hits FROM auth_login_failures WHERE name_key=$1`, name).Scan(&hits) != nil || hits != 1 {
			t.Fatal("short existing-password failure bypassed the shared login attempt window")
		}
	}
}

func TestInvitationPasswordModeLengthBoundsRejectBeforeMutation(t *testing.T) {
	api, store, _, cookie, csrf := managementOwner(t)
	invite := invitationPasswordInvite(t, api, cookie, csrf)
	before := invitationPasswordCounts(t, store)
	for _, mode := range []string{"existing", "new", ""} {
		for index, password := range []string{"", strings.Repeat("a", 73), strings.Repeat("密", 25)} {
			label := mode
			if label == "" {
				label = "default"
			}
			t.Run(label+"_outside_"+strconv.Itoa(index), func(t *testing.T) {
				invitationPasswordAccept(t, api, invite, "bounded-"+label, password, mode, 400)
				invitationPasswordWantCounts(t, store, before)
				invitationPasswordWantActive(t, store, invite)
			})
		}
	}
	for _, mode := range []string{"new", ""} {
		label := mode
		if label == "" {
			label = "default"
		}
		passwords := []string{strings.Repeat("密", 3)}
		for size := 1; size <= 9; size++ {
			passwords = append(passwords, strings.Repeat("a", size))
		}
		for index, password := range passwords {
			t.Run(label+"_short_"+strconv.Itoa(index), func(t *testing.T) {
				invitationPasswordAccept(t, api, invite, "bounded-"+label, password, mode, 400)
				invitationPasswordWantCounts(t, store, before)
				invitationPasswordWantActive(t, store, invite)
			})
		}
	}
	var attempts int
	if store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM auth_login_failures`).Scan(&attempts) != nil || attempts != 0 {
		t.Fatal("invalid invitation password lengths reached account authentication")
	}
}

func TestInvitationNewAndDefaultPasswordsKeepCreationBounds(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	for _, mode := range []string{"new", ""} {
		label := mode
		if label == "" {
			label = "default"
		}
		for _, tc := range []struct {
			name     string
			password string
		}{
			{"utf8_ten_bytes", "密密密a"},
			{"utf8_seventy_two_bytes", strings.Repeat("密", 24)},
		} {
			t.Run(label+"_"+tc.name, func(t *testing.T) {
				invite := invitationPasswordInvite(t, api, cookie, csrf)
				before := invitationPasswordCounts(t, store)
				joined := invitationPasswordAccept(t, api, invite, "created-"+label+"-"+tc.name, tc.password, mode, 201)
				uid := domain.String(domain.DecodeRow(joined["user"]), "id")
				if uid == "" || uid == owner.UserID || domain.String(domain.DecodeRow(joined["workspace"]), "id") != owner.WorkspaceID || joined["role"] != "viewer" {
					t.Fatal("new/default invitation did not create a distinct invited account")
				}
				want := before
				for index := range want {
					want[index]++
				}
				invitationPasswordWantCounts(t, store, want)
				var hash string
				var memberships int
				if store.Pool.QueryRow(context.Background(), `SELECT password_hash,(SELECT count(*) FROM memberships WHERE user_id=$1) FROM users WHERE id=$1`, uid).Scan(&hash, &memberships) != nil || memberships != 1 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(tc.password)) != nil {
					t.Fatal("new/default account credentials or membership were not preserved")
				}
			})
		}
	}
}
