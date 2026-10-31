package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestNodeConversationFork(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("node fork source"))
	owner := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}

	runID := uuid.NewString()
	w := personalHTTP(t, s, "POST", "/canvas-agent/runs", nodeTestCanvas(c, runID, "完成轮正文可分支", "0"), "")
	if w.Code != 202 {
		t.Fatalf("admit run %d %s", w.Code, w.Body.String())
	}
	nodeTestFinish(t, store.Pool, runID, Succeeded, `{"reply":"ok","proposal":null,"issues":[]}`)

	var turnID string
	var throughSeq int64
	if err := store.Pool.QueryRow(ctx, `SELECT id::text, history_order FROM node_conversation_turns WHERE conversation_id=$1 AND run_id=$2`, c.ID, runID).Scan(&turnID, &throughSeq); err != nil || throughSeq < 1 {
		t.Fatalf("turn lookup %v seq=%d", err, throughSeq)
	}
	digest, gotSeq, err := a.Repo.NodeForkSourceDigest(ctx, owner, c.ID, turnID)
	if err != nil || gotSeq != throughSeq || len(digest) != 64 {
		t.Fatalf("digest %q seq=%d err=%v", digest, gotSeq, err)
	}
	newID, requestID := uuid.NewString(), uuid.NewString()

	// In-progress boundary: reset run to running and expect 409.
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET state='running' WHERE id=$1`, runID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE node_conversation_turns SET finished=false WHERE run_id=$1`, runID); err != nil {
		// finished may be immutable except via trigger; ignore if blocked
		_ = err
	}
	w = personalHTTP(t, s, http.MethodPost, "/node-conversations/"+c.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": turnID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NODE_FORK_BOUNDARY_CONFLICT") {
		t.Fatalf("busy boundary %d %s", w.Code, w.Body.String())
	}
	nodeTestFinish(t, store.Pool, runID, Succeeded, `{"reply":"ok","proposal":null,"issues":[]}`)
	digest, _, err = a.Repo.NodeForkSourceDigest(ctx, owner, c.ID, turnID)
	if err != nil {
		t.Fatal(err)
	}

	// Digest mismatch.
	bad := strings.Repeat("a", 64)
	w = personalHTTP(t, s, http.MethodPost, "/node-conversations/"+c.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": turnID, "expectedSourceDigest": bad,
	}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NODE_FORK_DIGEST_CONFLICT") {
		t.Fatalf("digest conflict %d %s", w.Code, w.Body.String())
	}

	w = personalHTTP(t, s, http.MethodPost, "/node-conversations/"+c.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": turnID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 201 {
		t.Fatalf("fork create %d %s", w.Code, w.Body.String())
	}
	var payload struct {
		Conversation NodeConversation             `json:"conversation"`
		Fork         NodeConversationFork         `json:"fork"`
		Honesty      NodeConversationForkHonesty  `json:"honesty"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Conversation.ID != newID || payload.Conversation.SourceConversationID != c.ID || payload.Conversation.ForkThroughTurnID != turnID || payload.Conversation.ForkThroughSeq != throughSeq || payload.Conversation.ForkSourceDigest != digest {
		t.Fatalf("conversation lineage %+v", payload.Conversation)
	}
	if payload.Fork.ConversationID != newID || payload.Fork.ForkThroughSeq != throughSeq || payload.Fork.SourceDigest != digest {
		t.Fatalf("fork receipt %+v", payload.Fork)
	}
	if payload.Honesty.SyncFork != "applied" {
		t.Fatalf("sync fork: %+v", payload.Honesty)
	}
	if payload.Honesty.DeletionMarker != "not_ready" || payload.Honesty.AsyncCleanup != "not_ready" || payload.Honesty.ExportRevoke != "not_ready" || payload.Honesty.OutboxTombstone != "not_ready" {
		t.Fatalf("async residuals must stay not_ready: %+v", payload.Honesty)
	}
	if payload.Honesty.CronDispatch != "not_ready" || payload.Honesty.FullChain != "not_ready" {
		t.Fatalf("cron/full-chain must stay not_ready: %+v", payload.Honesty)
	}

	// Idempotent replay.
	w = personalHTTP(t, s, http.MethodPost, "/node-conversations/"+c.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": turnID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 200 {
		t.Fatalf("idempotent fork %d %s", w.Code, w.Body.String())
	}
	var again struct {
		Honesty NodeConversationForkHonesty `json:"honesty"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if again.Honesty.CronDispatch != "not_ready" || again.Honesty.FullChain != "not_ready" {
		t.Fatalf("idempotent honesty upgraded: %+v", again.Honesty)
	}

	// Forked thread has no local turns and must not have started a run by forking.
	var turnCount int
	if err = store.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM node_conversation_turns WHERE conversation_id=$1`, newID).Scan(&turnCount); err != nil || turnCount != 0 {
		t.Fatalf("fork must not invent turns count=%d err=%v", turnCount, err)
	}
	if payload.Conversation.ProjectID != c.ProjectID || payload.Conversation.TargetObjectID != c.TargetObjectID {
		t.Fatalf("fork binding mismatch %+v vs %+v", payload.Conversation, c)
	}
}

func TestNodeForkHonestyEmptyErrorRefuse(t *testing.T) {
	empty := NodeForkHonestyEmpty()
	if empty.SyncFork != "empty" || empty.FullChain != "not_ready" || empty.CronDispatch != "not_ready" {
		t.Fatalf("empty %+v", empty)
	}
	errH := NodeForkHonestyError()
	if errH.SyncFork != "error" || errH.FullChain != "refused" || errH.CronDispatch != "not_ready" {
		t.Fatalf("error %+v", errH)
	}
	refuse := NodeForkHonestyRefuse()
	if refuse.SyncFork != "refuse" || refuse.FullChain != "refused" || refuse.CronDispatch != "refused" {
		t.Fatalf("refuse %+v", refuse)
	}
	applied := NodeForkHonestyEnvelope("applied")
	if applied.DeletionMarker != "not_ready" || applied.AsyncCleanup != "not_ready" || applied.ExportRevoke != "not_ready" || applied.OutboxTombstone != "not_ready" {
		t.Fatalf("applied residual %+v", applied)
	}
}

func TestNodeConversationForkMissingSource(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	owner := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	_, _, _, err := a.Repo.ForkNodeConversation(context.Background(), owner, uuid.NewString(), nodeForkPut{
		ID: uuid.NewString(), RequestID: uuid.NewString(), ThroughTurnID: uuid.NewString(), ExpectedSourceDigest: strings.Repeat("ab", 32),
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing source: %v", err)
	}
}

func TestNodeConversationForkRefuseDeletedSource(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("node fork deleted source"))
	owner := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	runID := uuid.NewString()
	w := personalHTTP(t, s, "POST", "/canvas-agent/runs", nodeTestCanvas(c, runID, "将被删除来源", "0"), "")
	if w.Code != 202 {
		t.Fatalf("admit %d %s", w.Code, w.Body.String())
	}
	nodeTestFinish(t, store.Pool, runID, Succeeded, `{"reply":"ok","proposal":null,"issues":[]}`)
	var turnID string
	if err := store.Pool.QueryRow(ctx, `SELECT id::text FROM node_conversation_turns WHERE conversation_id=$1 AND run_id=$2`, c.ID, runID).Scan(&turnID); err != nil {
		t.Fatal(err)
	}
	digest, _, err := a.Repo.NodeForkSourceDigest(ctx, owner, c.ID, turnID)
	if err != nil {
		t.Fatal(err)
	}
	// Admit/finish bumps revision; reload CAS before soft-delete.
	loaded, err := loadNodeConversation(ctx, store.Pool, owner, c.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	w = personalHTTP(t, s, http.MethodDelete, "/node-conversations/"+c.ID, map[string]any{"expectedRevision": loaded.Revision}, "")
	if w.Code != 200 {
		t.Fatalf("delete source %d %s", w.Code, w.Body.String())
	}
	w = personalHTTP(t, s, http.MethodPost, "/node-conversations/"+c.ID+"/forks", map[string]any{
		"id": uuid.NewString(), "requestId": uuid.NewString(), "throughTurnId": turnID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NODE_CONVERSATION_DELETED") {
		t.Fatalf("fork deleted source %d %s", w.Code, w.Body.String())
	}
}
