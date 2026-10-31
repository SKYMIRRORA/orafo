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

func TestNodeConversationDeletionGate(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	ctx := context.Background()
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("node delete gate"))
	if c.Revision < 1 {
		t.Fatalf("create revision unset: %+v", c)
	}
	owner := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	scope := nodeScope(owner, c)

	w := personalHTTP(t, s, http.MethodDelete, "/node-conversations/"+c.ID, map[string]any{"expectedRevision": c.Revision + 1}, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NODE_CONVERSATION_REVISION_CONFLICT") {
		t.Fatalf("stale/ahead delete %d %s", w.Code, w.Body.String())
	}

	w = personalHTTP(t, s, http.MethodDelete, "/node-conversations/"+c.ID, map[string]any{"expectedRevision": c.Revision}, "")
	if w.Code != 200 {
		t.Fatalf("delete %d %s", w.Code, w.Body.String())
	}
	var payload struct {
		Deletion NodeConversationDeletion        `json:"deletion"`
		Honesty  NodeConversationDeletionHonesty `json:"honesty"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || !payload.Deletion.Deleted || payload.Deletion.DeletionEpoch != 1 {
		t.Fatalf("receipt %+v %v", payload, err)
	}
	if payload.Honesty.SyncTombstone != "applied" {
		t.Fatalf("sync tombstone: %+v", payload.Honesty)
	}
	if payload.Honesty.DeletionMarker != "not_ready" || payload.Honesty.AsyncCleanup != "not_ready" || payload.Honesty.ExportRevoke != "not_ready" || payload.Honesty.OutboxTombstone != "not_ready" {
		t.Fatalf("async residuals must stay not_ready: %+v", payload.Honesty)
	}
	if payload.Honesty.CronDispatch != "not_ready" || payload.Honesty.FullChain != "not_ready" {
		t.Fatalf("cron/full-chain must stay not_ready: %+v", payload.Honesty)
	}

	page, err := a.Repo.NodeConversationsPage(ctx, scope, "", "", 30)
	if err != nil || len(page.Conversations) != 0 {
		t.Fatalf("deleted still listed: %+v %v", page, err)
	}
	archived, err := a.Repo.NodeConversationsArchivePage(ctx, scope, "", "", 30, true)
	if err != nil || len(archived.Conversations) != 0 {
		t.Fatalf("deleted must not appear in archive list either: %+v %v", archived, err)
	}

	w = personalHTTP(t, s, "GET", "/node-conversations/"+c.ID, nil, "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NODE_CONVERSATION_DELETED") {
		t.Fatalf("get deleted %d %s", w.Code, w.Body.String())
	}

	in := archiveInput(c, true)
	if w := archivePOST(t, s, c, in); w.Code == 200 || !strings.Contains(w.Body.String(), "NODE_CONVERSATION_DELETED") {
		t.Fatalf("archive after delete %d %s", w.Code, w.Body.String())
	}

	_, err = a.Repo.CreateNodeConversationNotice(ctx, scope, c.ID, NodeConversationNoticeRequest{
		ID: uuid.NewString(), BaseHead: "0", Instruction: "late notice", CreativeMode: "general",
		Notice: NodeConversationNotice{Kind: "general_prerequisite", Text: "local", Issues: []string{}},
	})
	if err == nil {
		t.Fatal("late notice admitted on deleted thread")
	}
	loaded, loadErr := loadNodeConversation(ctx, a.Repo.Pool, owner, c.ID, false)
	if loadErr != nil || !loaded.Deleted || !loaded.ReadOnly {
		t.Fatalf("late write err=%v loaded=%+v loadErr=%v", err, loaded, loadErr)
	}

	w = personalHTTP(t, s, http.MethodDelete, "/node-conversations/"+c.ID, map[string]any{"expectedRevision": payload.Deletion.Revision}, "")
	if w.Code != 200 {
		t.Fatalf("idempotent delete %d %s", w.Code, w.Body.String())
	}
	var again struct {
		Deletion NodeConversationDeletion        `json:"deletion"`
		Honesty  NodeConversationDeletionHonesty `json:"honesty"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &again); err != nil || again.Deletion.DeletionEpoch != 1 || !again.Deletion.Deleted {
		t.Fatalf("idempotent receipt %+v %v", again, err)
	}
	if again.Honesty.CronDispatch != "not_ready" || again.Honesty.FullChain != "not_ready" {
		t.Fatalf("idempotent honesty upgraded: %+v", again.Honesty)
	}
}

func TestNodeDeletionHonestyEmptyErrorPartial(t *testing.T) {
	empty := NodeDeletionHonestyEmpty()
	if empty.SyncTombstone != "empty" || empty.FullChain != "not_ready" || empty.CronDispatch != "not_ready" {
		t.Fatalf("empty %+v", empty)
	}
	errH := NodeDeletionHonestyError()
	if errH.SyncTombstone != "error" || errH.FullChain != "refused" || errH.CronDispatch != "not_ready" {
		t.Fatalf("error %+v", errH)
	}
	partial := NodeDeletionHonestyPartial()
	if partial.SyncTombstone != "partial" || partial.DeletionMarker != "partial" || partial.FullChain != "not_ready" {
		t.Fatalf("partial %+v", partial)
	}
	applied := NodeDeletionHonestyEnvelope("applied")
	if applied.DeletionMarker != "not_ready" || applied.AsyncCleanup != "not_ready" || applied.ExportRevoke != "not_ready" || applied.OutboxTombstone != "not_ready" {
		t.Fatalf("applied residual %+v", applied)
	}
}

func TestNodeConversationDeletionMissingRow(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	owner := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	_, err := a.Repo.DeleteNodeConversation(context.Background(), owner, uuid.NewString(), 1)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing row: %v", err)
	}
}

