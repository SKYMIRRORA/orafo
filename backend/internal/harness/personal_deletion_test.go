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

// TestPersonalDeletionMarkerAsyncCleanupEmptyRefs is Batch H: empty affected_refs
// pending → processing → done. Does not claim export revoke / outbox.
func TestPersonalDeletionMarkerAsyncCleanupEmptyRefs(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "异步清理待删")
	if err != nil {
		t.Fatal(err)
	}
	c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
	if err != nil || !del.Deleted {
		t.Fatalf("delete: %+v %v", del, err)
	}
	var state string
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state)
	if err != nil || state != "pending" {
		t.Fatalf("pre-worker state=%q err=%v", state, err)
	}

	result, err := a.Repo.ProcessPersonalDeletionMarkerOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Processed || result.Idle || result.ProcessingState != "done" || result.AsyncCleanup != "ran_empty" {
		t.Fatalf("worker result %+v", result)
	}
	if result.ConversationID != c.ID || result.DeletionEpoch != del.DeletionEpoch {
		t.Fatalf("worker target %+v want %s epoch %d", result, c.ID, del.DeletionEpoch)
	}
	if result.ExportRevoke != "not_ready" || result.OutboxTombstone != "not_ready" {
		t.Fatalf("must not claim export/outbox: %+v", result)
	}
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state)
	if err != nil || state != "done" {
		t.Fatalf("post-worker state=%q err=%v", state, err)
	}

	// Second call should be idle (no more empty pending for this fixture path at least
	// for this conversation). May process other fixtures' leftovers — accept idle or
	// processed-other, but this conversation must stay done.
	_, err = a.Repo.ProcessPersonalDeletionMarkerOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state)
	if err != nil || state != "done" {
		t.Fatalf("idempotent stay done state=%q err=%v", state, err)
	}
}

// TestPersonalDeletionMarkerAsyncSkipsNonEmptyRefs ensures non-empty affected_refs
// stay pending (export/outbox residual) and are not fake-completed.
func TestPersonalDeletionMarkerAsyncSkipsNonEmptyRefs(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "非空引用待删")
	if err != nil {
		t.Fatal(err)
	}
	c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs='[{"kind":"export","id":"x"}]'::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch)
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.Repo.ProcessPersonalDeletionMarkerOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Worker only claims empty-refs rows; this marker must remain pending.
	if result.Processed && result.ConversationID == c.ID {
		t.Fatalf("must not process non-empty refs: %+v", result)
	}
	var state string
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state)
	if err != nil || state != "pending" {
		t.Fatalf("non-empty must stay pending state=%q err=%v", state, err)
	}
}


// TestPersonalDeletionMarkerExportRevokeExportOnly is Batch I: export-kind
// affected_refs pending -> processing -> done with exportRevoke=ran_refs.
// Does not claim outbox tombstone or full chain.
func TestPersonalDeletionMarkerExportRevokeExportOnly(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "export-revoke")
	if err != nil {
		t.Fatal(err)
	}
	c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
	if err != nil || !del.Deleted {
		t.Fatalf("delete: %+v %v", del, err)
	}
	_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs='[{"kind":"export","id":"exp-1"},{"kind":"export","id":"exp-2"}]'::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch)
	if err != nil {
		t.Fatal(err)
	}

	result, err := a.Repo.ProcessPersonalDeletionMarkerExportRevokeOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Processed || result.Idle || result.ProcessingState != "done" || result.ExportRevoke != "ran_refs" {
		t.Fatalf("export revoke result %+v", result)
	}
	if result.ConversationID != c.ID || result.DeletionEpoch != del.DeletionEpoch {
		t.Fatalf("worker target %+v want %s epoch %d", result, c.ID, del.DeletionEpoch)
	}
	if result.OutboxTombstone != "not_ready" || result.AsyncCleanup != "not_ready" {
		t.Fatalf("must not claim outbox/asyncCleanup: %+v", result)
	}
	if result.AffectedRefsCount != 2 {
		t.Fatalf("refs count %+v", result)
	}
	var state, backup string
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state, backup_expiry_status FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state, &backup)
	if err != nil || state != "done" || backup != "export_refs_revoked" {
		t.Fatalf("post-worker state=%q backup=%q err=%v", state, backup, err)
	}
}

// TestPersonalDeletionMarkerExportRevokeSkipsOutboxOrMixed ensures outbox-kind
// and mixed refs stay pending (outbox tombstone residual; no fake complete).
// Export-revoke worker SQL claims export-kind-only rows, so these are never locked.
func TestPersonalDeletionMarkerExportRevokeSkipsOutboxOrMixed(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}

	mk := func(title, refsJSON string) (string, int64) {
		c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), title)
		if err != nil {
			t.Fatal(err)
		}
		c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs=$5::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch, refsJSON)
		if err != nil {
			t.Fatal(err)
		}
		return c.ID, del.DeletionEpoch
	}

	outboxID, outboxEpoch := mk("outbox-only", `[{"kind":"outbox","id":"ob-1"}]`)
	mixedID, mixedEpoch := mk("mixed-refs", `[{"kind":"export","id":"e1"},{"kind":"outbox","id":"o1"}]`)

	for i := 0; i < 8; i++ {
		result, err := a.Repo.ProcessPersonalDeletionMarkerExportRevokeOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if result.Processed && (result.ConversationID == outboxID || result.ConversationID == mixedID) {
			t.Fatalf("must not process outbox/mixed: %+v", result)
		}
		if result.Idle {
			break
		}
	}
	for id, epoch := range map[string]int64{outboxID: outboxEpoch, mixedID: mixedEpoch} {
		var state string
		err := a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, id, epoch).Scan(&state)
		if err != nil || state != "pending" {
			t.Fatalf("outbox/mixed must stay pending id=%s state=%q err=%v", id, state, err)
		}
	}
}


// TestPersonalDeletionMarkerOutboxTombstoneOutboxOnly is Batch J: outbox-kind
// affected_refs pending -> processing -> done with outboxTombstone=ran_refs.
// Does not claim export revoke, asyncCleanup, or full chain.
func TestPersonalDeletionMarkerOutboxTombstoneOutboxOnly(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "outbox-tombstone")
	if err != nil {
		t.Fatal(err)
	}
	c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
	if err != nil || !del.Deleted {
		t.Fatalf("delete: %+v %v", del, err)
	}
	_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs='[{"kind":"outbox","id":"ob-1"},{"kind":"outbox","id":"ob-2"}]'::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch)
	if err != nil {
		t.Fatal(err)
	}

	result, err := a.Repo.ProcessPersonalDeletionMarkerOutboxTombstoneOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Processed || result.Idle || result.ProcessingState != "done" || result.OutboxTombstone != "ran_refs" {
		t.Fatalf("outbox tombstone result %+v", result)
	}
	if result.ConversationID != c.ID || result.DeletionEpoch != del.DeletionEpoch {
		t.Fatalf("worker target %+v want %s epoch %d", result, c.ID, del.DeletionEpoch)
	}
	if result.ExportRevoke != "not_ready" || result.AsyncCleanup != "not_ready" {
		t.Fatalf("must not claim export/asyncCleanup: %+v", result)
	}
	if result.AffectedRefsCount != 2 {
		t.Fatalf("refs count %+v", result)
	}
	var state, backup string
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state, backup_expiry_status FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state, &backup)
	if err != nil || state != "done" || backup != "outbox_refs_tombstoned" {
		t.Fatalf("post-worker state=%q backup=%q err=%v", state, backup, err)
	}
}

// TestPersonalDeletionMarkerOutboxTombstoneSkipsExportOrMixed ensures export-kind
// and mixed refs stay pending (export revoke residual / mixed residual; no fake complete).
// Outbox-tombstone worker SQL claims outbox-kind-only rows, so these are never locked.
func TestPersonalDeletionMarkerOutboxTombstoneSkipsExportOrMixed(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}

	mk := func(title, refsJSON string) (string, int64) {
		c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), title)
		if err != nil {
			t.Fatal(err)
		}
		c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs=$5::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch, refsJSON)
		if err != nil {
			t.Fatal(err)
		}
		return c.ID, del.DeletionEpoch
	}

	exportID, exportEpoch := mk("export-only-for-outbox-skip", `[{"kind":"export","id":"e1"}]`)
	mixedID, mixedEpoch := mk("mixed-for-outbox-skip", `[{"kind":"export","id":"e1"},{"kind":"outbox","id":"o1"}]`)

	for i := 0; i < 8; i++ {
		result, err := a.Repo.ProcessPersonalDeletionMarkerOutboxTombstoneOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if result.Processed && (result.ConversationID == exportID || result.ConversationID == mixedID) {
			t.Fatalf("must not process export/mixed: %+v", result)
		}
		if result.Idle {
			break
		}
	}
	for id, epoch := range map[string]int64{exportID: exportEpoch, mixedID: mixedEpoch} {
		var state string
		err := a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, id, epoch).Scan(&state)
		if err != nil || state != "pending" {
			t.Fatalf("export/mixed must stay pending id=%s state=%q err=%v", id, state, err)
		}
	}
}


// TestClassifyPersonalAffectedRefsMixedKind is Batch M pure classification.
func TestClassifyPersonalAffectedRefsMixedKind(t *testing.T) {
	cases := []struct {
		raw   string
		class string
	}{
		{`[]`, "empty"},
		{`null`, "empty"},
		{`[{"kind":"export","id":"e1"}]`, "export_only"},
		{`[{"kind":"outbox","id":"o1"}]`, "outbox_only"},
		{`[{"kind":"export","id":"e1"},{"kind":"outbox","id":"o1"}]`, "mixed"},
		{`[{"kind":"blob","id":"x"}]`, "unknown"},
		{`{"not":"array"}`, "error"},
	}
	for _, tc := range cases {
		got := ClassifyPersonalAffectedRefs([]byte(tc.raw))
		if got.Class != tc.class {
			t.Fatalf("raw=%s class=%q want %q", tc.raw, got.Class, tc.class)
		}
		h := HonestyFromPersonalAffectedRefs([]byte(tc.raw))
		if h.Processed || h.ProcessingState == "done" {
			t.Fatalf("honesty must not claim done: %+v", h)
		}
		if tc.class == "mixed" {
			if h.ExportRevoke != "partial" || h.OutboxTombstone != "partial" || h.MixedKindClass != "mixed" {
				t.Fatalf("mixed honesty %+v", h)
			}
		}
		if tc.class == "unknown" {
			if h.ExportRevoke != "refused" || h.OutboxTombstone != "refused" {
				t.Fatalf("unknown honesty %+v", h)
			}
		}
		if tc.class == "error" {
			if h.AsyncCleanup != "error" || h.ExportRevoke != "error" {
				t.Fatalf("error honesty %+v", h)
			}
		}
	}
}

// TestPersonalDeletionMarkerMixedKindHonestySurface is Batch M: inspect mixed/unknown
// markers, surface partial/refused honesty, leave processing_state pending (no fake done).
func TestPersonalDeletionMarkerMixedKindHonestySurface(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}

	mk := func(title, refsJSON string) (string, int64) {
		c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), title)
		if err != nil {
			t.Fatal(err)
		}
		c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
		if err != nil {
			t.Fatal(err)
		}
		_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs=$5::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch, refsJSON)
		if err != nil {
			t.Fatal(err)
		}
		return c.ID, del.DeletionEpoch
	}

	mixedID, mixedEpoch := mk("mixed-honesty", `[{"kind":"export","id":"e1"},{"kind":"outbox","id":"o1"}]`)
	unknownID, unknownEpoch := mk("unknown-honesty", `[{"kind":"mystery","id":"m1"}]`)
	// export-only must NOT be claimed by mixed inspect
	exportID, exportEpoch := mk("export-skip-mixed", `[{"kind":"export","id":"e9"}]`)

	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		result, err := a.Repo.InspectPersonalDeletionMarkerMixedKindOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if result.Idle {
			break
		}
		if result.Processed {
			t.Fatalf("mixed inspect must not Processed=true: %+v", result)
		}
		if result.ProcessingState != "pending" {
			t.Fatalf("must stay pending: %+v", result)
		}
		if result.ConversationID == exportID {
			t.Fatalf("must not surface export-only as mixed: %+v", result)
		}
		seen[result.ConversationID] = true
		if result.ConversationID == mixedID {
			if result.MixedKindClass != "mixed" || result.ExportRevoke != "partial" || result.OutboxTombstone != "partial" {
				t.Fatalf("mixed receipt %+v", result)
			}
			if result.MixedDisposition != "surfaced" {
				t.Fatalf("disposition %+v", result)
			}
		}
		if result.ConversationID == unknownID {
			if result.MixedKindClass != "unknown" || result.ExportRevoke != "refused" {
				t.Fatalf("unknown receipt %+v", result)
			}
		}
	}
	if !seen[mixedID] || !seen[unknownID] {
		t.Fatalf("expected to surface mixed+unknown; seen=%v", seen)
	}
	for id, epoch := range map[string]int64{mixedID: mixedEpoch, unknownID: unknownEpoch, exportID: exportEpoch} {
		var state string
		err := a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, id, epoch).Scan(&state)
		if err != nil || state != "pending" {
			t.Fatalf("must stay pending id=%s state=%q err=%v", id, state, err)
		}
	}
}

// TestPersonalDeletionMarkerKindWorkersStillSkipMixed ensures H/I/J still leave mixed pending.
func TestPersonalDeletionMarkerKindWorkersStillSkipMixed(t *testing.T) {
	a, _, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "mixed-skip-workers")
	if err != nil {
		t.Fatal(err)
	}
	c, err = a.Repo.PersonalConversation(ctx, scope, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	del, err := a.Repo.DeletePersonalConversation(ctx, scope, c.ID, c.Revision)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.Pool.Exec(ctx, `UPDATE personal_conversation_deletion_markers SET affected_refs='[{"kind":"export","id":"e1"},{"kind":"outbox","id":"o1"}]'::jsonb WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []struct {
		name string
		fn   func(context.Context) (PersonalDeletionMarkerAsyncResult, error)
	}{
		{"async", a.Repo.ProcessPersonalDeletionMarkerOnce},
		{"export", a.Repo.ProcessPersonalDeletionMarkerExportRevokeOnce},
		{"outbox", a.Repo.ProcessPersonalDeletionMarkerOutboxTombstoneOnce},
	} {
		for i := 0; i < 4; i++ {
			result, err := run.fn(ctx)
			if err != nil {
				t.Fatalf("%s: %v", run.name, err)
			}
			if result.Processed && result.ConversationID == c.ID {
				t.Fatalf("%s must not process mixed: %+v", run.name, result)
			}
			if result.Idle {
				break
			}
		}
	}
	var state string
	err = a.Repo.Pool.QueryRow(ctx, `SELECT processing_state FROM personal_conversation_deletion_markers WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4`, scope.WorkspaceID, scope.ActorID, c.ID, del.DeletionEpoch).Scan(&state)
	if err != nil || state != "pending" {
		t.Fatalf("mixed must stay pending state=%q err=%v", state, err)
	}
	insp, err := a.Repo.InspectPersonalDeletionMarkerMixedKindOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if insp.Idle || insp.ConversationID != c.ID || insp.MixedKindClass != "mixed" || insp.Processed {
		t.Fatalf("inspect mixed %+v", insp)
	}
}
