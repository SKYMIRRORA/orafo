package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

func personalCommandBusinessDigest(t *testing.T, store *Store) string {
	t.Helper()
	var result strings.Builder
	for _, table := range []string{"personal_agent_profiles", "personal_agent_memories", "personal_agent_mutations", "personal_agents", "commands", "runtime_runs", "runtime_attempts", "billing_holds", "billing_hold_slices", "billing_admit", "billing_inflight", "provider_usage", "billing_orders", "billing_grants"} {
		var raw string
		if err := store.Pool.QueryRow(context.Background(), "SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM "+table+" t").Scan(&raw); err != nil {
			t.Fatal(table, err)
		}
		result.WriteString(table + ":" + Hash(raw) + "\n")
	}
	return Hash(result.String())
}

func TestPersonalAgentCommandMetadataShapeAndInvalidID(t *testing.T) {
	id := "d7e98e16-c5db-49a9-8657-8c9d7cc3a536"
	for _, kind := range []string{"profile", "memory.create", "memory.patch", "memory.delete"} {
		command := PersonalAgentCommand{SchemaVersion: 1, WorkspaceID: id, ActorID: id, MessageID: id, Kind: kind, RequestDigest: Hash("typed request"), AppliedAt: "2026-10-25T01:02:03.123Z"}
		if kind != "profile" {
			command.TargetID = id
		}
		if !personalCommandMetadataValid(command) {
			t.Fatal(kind)
		}
		raw, _ := json.Marshal(command)
		var row map[string]any
		_ = json.Unmarshal(raw, &row)
		want := 7
		if kind != "profile" {
			want = 8
		}
		if len(row) != want {
			t.Fatal("unexpected private command fields", string(raw))
		}
		if _, ok := row["targetId"]; ok != (kind != "profile") {
			t.Fatal("target binding changed", kind)
		}
		wrong := command
		wrong.TargetID = ""
		if kind != "profile" && personalCommandMetadataValid(wrong) {
			t.Fatal("missing memory target accepted")
		}
		wrong = command
		wrong.RequestDigest = "not-a-digest"
		if personalCommandMetadataValid(wrong) {
			t.Fatal("unverifiable operation accepted")
		}
	}
	if _, err := (&Store{}).PersonalAgentCommand(context.Background(), Principal{}, "not-an-id"); errorCode(err) != "invalid_argument" {
		t.Fatal(err)
	}
	if _, err := (&Store{}).PersonalAgentCommand(context.Background(), Principal{TokenScope: "read"}, id); errorCode(err) != "forbidden" {
		t.Fatal("data-level bearer scope accepted", err)
	}
}

func TestPersonalAgentCommandMetadataAfterLostACKEditAndForget(t *testing.T) {
	store, p, _ := fixture(t)
	ctx := context.Background()
	profile := PatchPersonalProfile{MessageID: domain.ID(), ExpectedRevision: 0, Name: "PROFILE-ORIGINAL-SECRET", Instructions: "PRIVATE-PROFILE-BODY"}
	if _, err := store.SavePersonalProfile(ctx, p, profile); err != nil {
		t.Fatal(err)
	}
	create := CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "ORIGINAL-MEMORY-SECRET"}
	// Deliberately discard the applied POST's resource ACK; recover only by GET.
	if _, err := store.CreatePersonalMemory(ctx, p, create); err != nil {
		t.Fatal(err)
	}
	text := "UPDATED-MEMORY-SECRET"
	patch := PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: 1, Text: &text}
	if _, err := store.UpdatePersonalMemory(ctx, p, create.ID, patch); err != nil {
		t.Fatal(err)
	}
	remove := DeletePersonalMemory{MessageID: domain.ID(), ExpectedRevision: 2}
	if _, err := store.DeletePersonalMemory(ctx, p, create.ID, remove); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SavePersonalProfile(ctx, p, PatchPersonalProfile{MessageID: domain.ID(), ExpectedRevision: 1, Name: "CURRENT-PROFILE-SECRET", Instructions: "CURRENT-BODY-SECRET"}); err != nil {
		t.Fatal(err)
	}
	before := personalCommandBusinessDigest(t, store)
	for _, test := range []struct {
		kind, target, id string
		payload          any
	}{{"profile", "", profile.MessageID, profile}, {"memory.create", create.ID, create.MessageID, create}, {"memory.patch", create.ID, patch.MessageID, patch}, {"memory.delete", create.ID, remove.MessageID, remove}} {
		command, err := store.PersonalAgentCommand(ctx, p, test.id)
		if err != nil {
			t.Fatal(test.kind, err)
		}
		rawPayload, _ := json.Marshal(test.payload)
		if command.Kind != test.kind || command.TargetID != test.target || command.RequestDigest != Hash(string(rawPayload)) || command.WorkspaceID != p.WorkspaceID || command.ActorID != p.UserID || command.MessageID != test.id {
			t.Fatal("original operation binding changed", command)
		}
		raw, _ := json.Marshal(command)
		for _, secret := range []string{profile.Name, profile.Instructions, create.Text, text, "CURRENT-PROFILE-SECRET", "CURRENT-BODY-SECRET"} {
			if strings.Contains(string(raw), secret) {
				t.Fatal("private resource text leaked")
			}
		}
		again, err := store.PersonalAgentCommand(ctx, p, test.id)
		if err != nil || again != command {
			t.Fatal("read rewrote the original receipt", again, err)
		}
	}
	if personalCommandBusinessDigest(t, store) != before {
		t.Fatal("metadata GET changed business rows")
	}
}

func TestPersonalAgentCommandOriginalActorWorkspaceAndCurrentMembership(t *testing.T) {
	store, p, _ := fixture(t)
	ctx := context.Background()
	in := CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "OWNER-ONLY-PRIVATE"}
	if _, err := store.CreatePersonalMemory(ctx, p, in); err != nil {
		t.Fatal(err)
	}
	other := Principal{UserID: domain.ID(), WorkspaceID: p.WorkspaceID, Role: "viewer"}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'command-other','test-hash')`, other.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), other.WorkspaceID, other.UserID); err != nil {
		t.Fatal(err)
	}
	foreign := p
	foreign.WorkspaceID = domain.ID()
	if _, err := store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'command-other-workspace')`, foreign.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), foreign.WorkspaceID, foreign.UserID); err != nil {
		t.Fatal(err)
	}
	for _, principal := range []Principal{other, foreign} {
		if _, err := store.PersonalAgentCommand(ctx, principal, in.MessageID); errorCode(err) != "not_found" {
			t.Fatal("operation crossed actor/workspace", err)
		}
	}
	if _, err := store.PersonalAgentCommand(ctx, p, domain.ID()); errorCode(err) != "not_found" {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PersonalAgentCommand(ctx, p, in.MessageID); errorCode(err) != "forbidden" {
		t.Fatal("revoked membership retained metadata", err)
	}
}

func TestPersonalAgentCommandSingleConnectionAndCancelledLockRead(t *testing.T) {
	store, p, _ := fixture(t)
	ctx := context.Background()
	in := CreatePersonalMemory{ID: domain.ID(), MessageID: domain.ID(), Text: "LOCK-READ-PRIVATE"}
	if _, err := store.CreatePersonalMemory(ctx, p, in); err != nil {
		t.Fatal(err)
	}
	config := store.Pool.Config()
	config.MaxConns = 1
	config.MinConns = 0
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	single := &Store{Pool: pool}
	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	original, err := single.PersonalAgentCommand(readCtx, p, in.MessageID)
	if err != nil {
		t.Fatal("single connection read borrowed another connection", err)
	}
	blocker, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(context.Background())
	if _, err = blocker.Exec(ctx, `SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2 FOR UPDATE`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	waitCtx, stop := context.WithTimeout(ctx, 60*time.Millisecond)
	_, err = single.PersonalAgentCommand(waitCtx, p, in.MessageID)
	stop()
	if err == nil || waitCtx.Err() == nil {
		t.Fatal("cancelled membership-lock read succeeded", err)
	}
	if err = blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	retryCtx, finish := context.WithTimeout(ctx, 2*time.Second)
	defer finish()
	again, err := single.PersonalAgentCommand(retryCtx, p, in.MessageID)
	if err != nil || again != original {
		t.Fatal("read did not recover original metadata after timeout", again, err)
	}
}
