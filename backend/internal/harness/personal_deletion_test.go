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

func TestPersonalConversationDeletionGate(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "待删对话")
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "先留一条"})
	if err != nil || run.ID == "" {
		t.Fatal(err, run)
	}
	c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := personalTestService(t, a, p)
	w := personalHTTP(t, s, http.MethodDelete, "/personal/conversations/"+c.ID, map[string]any{"expectedRevision": c.Revision - 1}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "PERSONAL_CONVERSATION_REVISION_CONFLICT") {
		t.Fatalf("stale delete %d %s", w.Code, w.Body.String())
	}
	w = personalHTTP(t, s, http.MethodDelete, "/personal/conversations/"+c.ID, map[string]any{"expectedRevision": c.Revision}, "")
	if w.Code != 200 {
		t.Fatalf("delete %d %s", w.Code, w.Body.String())
	}
	var payload struct {
		Deletion PersonalConversationDeletion `json:"deletion"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || !payload.Deletion.Deleted || payload.Deletion.DeletionEpoch != 1 {
		t.Fatalf("receipt %+v %v", payload, err)
	}
	var markerState string
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, payload.Deletion.DeletionEpoch).Scan(&markerState)
	if err != nil || markerState != "pending" {
		t.Fatalf("deletion marker pending write: state=%q err=%v", markerState, err)
	}
	if _, err := a.Repo.PersonalConversation(ctx, scope, c.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("deleted still listed: %v", err)
	}
	_, _, err = a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "删后新消息"})
	var re *RuntimeError
	if !errors.As(err, &re) || re.Code != "PERSONAL_CONVERSATION_DELETED" {
		t.Fatalf("late write %v", err)
	}
	// Idempotent DELETE with post-delete revision returns the same tombstone.
	w = personalHTTP(t, s, http.MethodDelete, "/personal/conversations/"+c.ID, map[string]any{"expectedRevision": payload.Deletion.Revision}, "")
	if w.Code != 200 {
		t.Fatalf("idempotent delete %d %s", w.Code, w.Body.String())
	}
	var again struct {
		Deletion PersonalConversationDeletion `json:"deletion"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &again); err != nil || again.Deletion.DeletionEpoch != 1 {
		t.Fatalf("idempotent receipt %+v %v", again, err)
	}
}
