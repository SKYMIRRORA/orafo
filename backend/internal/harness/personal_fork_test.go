package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPersonalConversationFork(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	source, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "可分支来源")
	if err != nil {
		t.Fatal(err)
	}
	msgID := uuid.NewString()
	run, _, err := a.Repo.CreatePersonalTurn(ctx, scope, source.ID, PersonalMessageRequest{ID: msgID, RunID: uuid.NewString(), Text: "完成轮正文"})
	if err != nil || run.ID == "" {
		t.Fatal(err, run)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	digest, throughSeq, err := a.Repo.PersonalForkSourceDigest(ctx, scope, source.ID, msgID)
	if err != nil || throughSeq < 1 || len(digest) != 64 {
		t.Fatalf("digest %q seq=%d err=%v", digest, throughSeq, err)
	}
	s := personalTestService(t, a, p)
	newID, requestID := uuid.NewString(), uuid.NewString()

	// In-progress boundary: reset run to running and expect 409.
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='running' WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	w := personalHTTP(t, s, http.MethodPost, "/personal/conversations/"+source.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": msgID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "PERSONAL_FORK_BOUNDARY_CONFLICT") {
		t.Fatalf("busy boundary %d %s", w.Code, w.Body.String())
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}

	// Digest mismatch.
	bad := strings.Repeat("a", 64)
	w = personalHTTP(t, s, http.MethodPost, "/personal/conversations/"+source.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": msgID, "expectedSourceDigest": bad,
	}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "PERSONAL_FORK_DIGEST_CONFLICT") {
		t.Fatalf("digest conflict %d %s", w.Code, w.Body.String())
	}

	w = personalHTTP(t, s, http.MethodPost, "/personal/conversations/"+source.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": msgID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 201 {
		t.Fatalf("fork create %d %s", w.Code, w.Body.String())
	}
	var payload struct {
		Conversation PersonalConversation     `json:"conversation"`
		Fork         PersonalConversationFork `json:"fork"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Conversation.ID != newID || payload.Conversation.SourceConversationID != source.ID || payload.Conversation.ForkThroughTurnID != msgID || payload.Conversation.ForkThroughSeq != throughSeq || payload.Conversation.ForkSourceDigest != digest {
		t.Fatalf("conversation lineage %+v", payload.Conversation)
	}
	if payload.Fork.ConversationID != newID || payload.Fork.ForkThroughSeq != throughSeq || payload.Fork.SourceDigest != digest {
		t.Fatalf("fork receipt %+v", payload.Fork)
	}

	// Idempotent replay.
	w = personalHTTP(t, s, http.MethodPost, "/personal/conversations/"+source.ID+"/forks", map[string]any{
		"id": newID, "requestId": requestID, "throughTurnId": msgID, "expectedSourceDigest": digest,
	}, "")
	if w.Code != 200 {
		t.Fatalf("idempotent fork %d %s", w.Code, w.Body.String())
	}

	// Forked thread has no local turns and must not have started a run by forking.
	page, err := a.Repo.PersonalTurnsPage(ctx, scope, newID, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 0 {
		t.Fatalf("fork copied turns: %+v", page.Turns)
	}
	var runCount int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM personal_agent_turns WHERE conversation_id=$1`, newID).Scan(&runCount); err != nil || runCount != 0 {
		t.Fatalf("fork must not invent turns count=%d err=%v", runCount, err)
	}
}
