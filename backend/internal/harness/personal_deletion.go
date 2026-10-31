package harness

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// PersonalConversationDeletion is the synchronous tombstone receipt for a
// personal thread. Async DeletionMarker processing is not claimed here.
type PersonalConversationDeletion struct {
	ConversationID string    `json:"conversationId"`
	Deleted        bool      `json:"deleted"`
	DeletionEpoch  int64     `json:"deletionEpoch"`
	Revision       int64     `json:"revision"`
	DeletedAt      time.Time `json:"deletedAt"`
}

// PersonalDeletionMarkerAsyncResult is the DeletionMarker worker / honesty receipt
// (Batch H async-cleanup empty-refs; Batch I export-revoke; Batch J outbox tombstone;
// Batch M mixed-kind honesty surface — never advances mixed to done / full-chain).
// Full chain is never claimed by a single thin worker.
type PersonalDeletionMarkerAsyncResult struct {
	Processed         bool      `json:"processed"`
	Idle              bool      `json:"idle"`
	WorkspaceID       string    `json:"workspaceId,omitempty"`
	ActorID           string    `json:"actorId,omitempty"`
	ConversationID    string    `json:"conversationId,omitempty"`
	DeletionEpoch     int64     `json:"deletionEpoch,omitempty"`
	ProcessingState   string    `json:"processingState,omitempty"`
	AsyncCleanup      string    `json:"asyncCleanup,omitempty"` // ran_empty | empty | error | not_ready
	ExportRevoke      string    `json:"exportRevoke"`           // ran_refs | partial | refused | error | not_ready
	OutboxTombstone   string    `json:"outboxTombstone"`        // ran_refs | partial | refused | error | not_ready
	AffectedRefsCount int       `json:"affectedRefsCount,omitempty"`
	MixedKindClass    string    `json:"mixedKindClass,omitempty"`   // empty|export_only|outbox_only|mixed|unknown|error (Batch M)
	MixedDisposition  string    `json:"mixedDisposition,omitempty"` // surfaced|idle|n/a (Batch M)
	Note              string    `json:"note"`
	ProcessedAt       time.Time `json:"processedAt,omitempty"`
}

func personalConversationDeletedErr() error {
	return personalError("PERSONAL_CONVERSATION_DELETED", "这段对话已删除，不能再写入新消息")
}

// DeletePersonalConversation logically deletes an owner-private thread under
// the same row lock used by turn writers. expectedRevision is CAS against the
// live revision; deletion_epoch increments once per successful delete.
func (r *Repository) DeletePersonalConversation(ctx context.Context, scope Scope, id string, expectedRevision int64) (PersonalConversationDeletion, error) {
	out := PersonalConversationDeletion{ConversationID: id, Deleted: true}
	if !personalID(id) || expectedRevision < 1 {
		return out, personalError("PERSONAL_INPUT_INVALID", "请提供有效对话身份与期望修订")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = personalAuthority(ctx, tx, scope, true); err != nil {
		return out, err
	}
	var deleted bool
	var revision, epoch int64
	var deletedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT revision,deleted,deletion_epoch,deleted_at FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 FOR UPDATE`, id, scope.WorkspaceID, scope.ActorID).Scan(&revision, &deleted, &epoch, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if err != nil {
		return out, err
	}
	if deleted {
		if deletedAt == nil {
			return out, personalError("PERSONAL_CONVERSATION_DELETED", "这段对话已删除")
		}
		out.DeletionEpoch, out.Revision, out.DeletedAt = epoch, revision, *deletedAt
		if expectedRevision != revision {
			return out, personalError("PERSONAL_CONVERSATION_REVISION_CONFLICT", "对话修订已变化，请核对后再删除")
		}
		return out, tx.Commit(ctx)
	}
	if expectedRevision != revision {
		return out, personalError("PERSONAL_CONVERSATION_REVISION_CONFLICT", "对话修订已变化，请核对后再删除")
	}
	err = tx.QueryRow(ctx, `UPDATE personal_agent_conversations SET deleted=true, deletion_epoch=deletion_epoch+1, deleted_at=now(), revision=revision+1, updated_at=now() WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND deleted=false RETURNING revision,deletion_epoch,deleted_at`, id, scope.WorkspaceID, scope.ActorID).Scan(&out.Revision, &out.DeletionEpoch, &out.DeletedAt)
	if err != nil {
		return out, err
	}
	// Thin DeletionMarker write: pending only. Async cleanup / export revoke / outbox tombstone
	// are separate workers (Batch H/I/J); mixed honesty is Batch M inspect (no done). DELETE envelope stays residual not_ready.
	_, err = tx.Exec(ctx, `INSERT INTO personal_conversation_deletion_markers (workspace_id, actor_id, conversation_id, deletion_epoch, deleted_at, affected_refs, processing_state, backup_expiry_status) VALUES ($1,$2,$3,$4,$5,'[]'::jsonb,'pending','unset') ON CONFLICT DO NOTHING`, scope.WorkspaceID, scope.ActorID, id, out.DeletionEpoch, out.DeletedAt)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// ProcessPersonalDeletionMarkerOnce claims one pending marker with empty
// affected_refs and advances pending → processing → done. This is the Batch H
// async-cleanup thin slice only. Markers with non-empty affected_refs are left
// pending (export revoke / outbox not ready). No fake hard delete.
func (r *Repository) ProcessPersonalDeletionMarkerOnce(ctx context.Context) (PersonalDeletionMarkerAsyncResult, error) {
	out := PersonalDeletionMarkerAsyncResult{
		ExportRevoke:    "not_ready",
		OutboxTombstone: "not_ready",
		Note:            "DeletionMarker async cleanup thin slice: empty affected_refs only; export revoke / outbox tombstone not claimed",
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)

	var workspaceID, actorID, conversationID string
	var deletionEpoch int64
	var refsRaw []byte
	// Prefer empty-refs pending rows. Non-empty stay residual until export/outbox land.
	err = tx.QueryRow(ctx, `
		SELECT workspace_id, actor_id, conversation_id, deletion_epoch, affected_refs
		FROM personal_conversation_deletion_markers
		WHERE processing_state = 'pending'
		  AND (affected_refs = '[]'::jsonb OR affected_refs IS NULL OR affected_refs = 'null'::jsonb)
		ORDER BY deleted_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&workspaceID, &actorID, &conversationID, &deletionEpoch, &refsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		out.Idle = true
		out.AsyncCleanup = "not_ready"
		out.Note = "no empty-refs pending DeletionMarker; idle (export revoke / outbox still residual)"
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return out, err
	}

	refsCount := 0
	if len(refsRaw) > 0 && string(refsRaw) != "null" {
		var refs []any
		if json.Unmarshal(refsRaw, &refs) == nil {
			refsCount = len(refs)
		}
	}
	if refsCount != 0 {
		// Defensive: query filtered empty, but refuse fake-complete if count drifts.
		out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
		out.DeletionEpoch = deletionEpoch
		out.AffectedRefsCount = refsCount
		out.ProcessingState = "pending"
		out.AsyncCleanup = "not_ready"
		out.Note = "non-empty affected_refs left pending; export revoke / outbox tombstone not ready"
		return out, tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `
		UPDATE personal_conversation_deletion_markers
		SET processing_state = 'processing'
		WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4
		  AND processing_state = 'pending'`, workspaceID, actorID, conversationID, deletionEpoch)
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE personal_conversation_deletion_markers
		SET processing_state = 'done'
		WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4
		  AND processing_state = 'processing'`, workspaceID, actorID, conversationID, deletionEpoch)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Processed = true
	out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
	out.DeletionEpoch = deletionEpoch
	out.ProcessingState = "done"
	out.AsyncCleanup = "ran_empty"
	out.AffectedRefsCount = 0
	out.ProcessedAt = time.Now().UTC()
	out.Note = "async cleanup ran for empty affected_refs → done; export revoke / outbox tombstone still not_ready (full chain not claimed)"
	return out, nil
}

// ProcessPersonalDeletionMarkerExportRevokeOnce claims one pending marker whose
// non-empty affected_refs are all kind=export, then pending -> processing -> done.
// Batch I thin slice: marker-local export-ref revoke receipt only. No external
// export store, no fake hard delete, no outbox tombstone, no full-chain claim.
// Mixed / outbox-kind refs stay pending (residual).
func (r *Repository) ProcessPersonalDeletionMarkerExportRevokeOnce(ctx context.Context) (PersonalDeletionMarkerAsyncResult, error) {
	out := PersonalDeletionMarkerAsyncResult{
		AsyncCleanup:    "not_ready",
		ExportRevoke:    "not_ready",
		OutboxTombstone: "not_ready",
		Note:            "DeletionMarker export revoke thin slice: export-kind affected_refs only; outbox tombstone not claimed",
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)

	var workspaceID, actorID, conversationID string
	var deletionEpoch int64
	var refsRaw []byte
	// Export-kind-only pending rows. Outbox/mixed stay unclaimed (no queue starve).
	err = tx.QueryRow(ctx, `
		SELECT workspace_id, actor_id, conversation_id, deletion_epoch, affected_refs
		FROM personal_conversation_deletion_markers
		WHERE processing_state = 'pending'
		  AND affected_refs IS NOT NULL
		  AND jsonb_typeof(affected_refs) = 'array'
		  AND jsonb_array_length(affected_refs) > 0
		  AND NOT EXISTS (
		    SELECT 1 FROM jsonb_array_elements(affected_refs) AS elem
		    WHERE COALESCE(elem->>'kind', '') <> 'export'
		  )
		ORDER BY deleted_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&workspaceID, &actorID, &conversationID, &deletionEpoch, &refsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		out.Idle = true
		out.Note = "no non-empty pending DeletionMarker for export revoke; idle (outbox still residual)"
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return out, err
	}

	var refs []map[string]any
	if err = json.Unmarshal(refsRaw, &refs); err != nil {
		out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
		out.DeletionEpoch = deletionEpoch
		out.ProcessingState = "pending"
		out.Note = "affected_refs JSON unreadable; left pending (no fake export revoke)"
		return out, tx.Commit(ctx)
	}
	if len(refs) == 0 {
		out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
		out.DeletionEpoch = deletionEpoch
		out.ProcessingState = "pending"
		out.AffectedRefsCount = 0
		out.Note = "empty affected_refs after parse; use ProcessPersonalDeletionMarkerOnce (Batch H), not export revoke"
		return out, tx.Commit(ctx)
	}
	exportOnly := true
	for _, ref := range refs {
		kind, _ := ref["kind"].(string)
		if kind != "export" {
			exportOnly = false
			break
		}
	}
	out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
	out.DeletionEpoch = deletionEpoch
	out.AffectedRefsCount = len(refs)
	if !exportOnly {
		// Leave pending: mixed or outbox-kind refs need outbox tombstone residual.
		out.ProcessingState = "pending"
		out.Note = "non-export affected_refs left pending; outbox tombstone / mixed kinds not ready"
		return out, tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `
		UPDATE personal_conversation_deletion_markers
		SET processing_state = 'processing'
		WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4
		  AND processing_state = 'pending'`, workspaceID, actorID, conversationID, deletionEpoch)
	if err != nil {
		return out, err
	}
	// Marker-local revoke: stamp backup_expiry_status so receipt is durable without
	// inventing an external personal export store (none owned by this slice).
	_, err = tx.Exec(ctx, `
		UPDATE personal_conversation_deletion_markers
		SET processing_state = 'done', backup_expiry_status = 'export_refs_revoked'
		WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4
		  AND processing_state = 'processing'`, workspaceID, actorID, conversationID, deletionEpoch)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Processed = true
	out.ProcessingState = "done"
	out.ExportRevoke = "ran_refs"
	out.AsyncCleanup = "not_ready"
	out.OutboxTombstone = "not_ready"
	out.ProcessedAt = time.Now().UTC()
	out.Note = "export revoke ran for export-kind affected_refs -> done (marker-local); outbox tombstone still not_ready (full chain not claimed)"
	return out, nil
}

// ProcessPersonalDeletionMarkerOutboxTombstoneOnce claims one pending marker whose
// non-empty affected_refs are all kind=outbox, then pending -> processing -> done.
// Batch J thin slice: marker-local outbox-ref tombstone receipt only. No personal
// outbox store invented, no fake hard delete, no export revoke, no full-chain claim.
// Mixed / export-kind refs stay pending (residual for other workers / mixed path).
func (r *Repository) ProcessPersonalDeletionMarkerOutboxTombstoneOnce(ctx context.Context) (PersonalDeletionMarkerAsyncResult, error) {
	out := PersonalDeletionMarkerAsyncResult{
		AsyncCleanup:    "not_ready",
		ExportRevoke:    "not_ready",
		OutboxTombstone: "not_ready",
		Note:            "DeletionMarker outbox tombstone thin slice: outbox-kind affected_refs only; mixed/export not claimed",
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)

	var workspaceID, actorID, conversationID string
	var deletionEpoch int64
	var refsRaw []byte
	// Outbox-kind-only pending rows. Export/mixed stay unclaimed (no false starve).
	err = tx.QueryRow(ctx, `
		SELECT workspace_id, actor_id, conversation_id, deletion_epoch, affected_refs
		FROM personal_conversation_deletion_markers
		WHERE processing_state = 'pending'
		  AND affected_refs IS NOT NULL
		  AND jsonb_typeof(affected_refs) = 'array'
		  AND jsonb_array_length(affected_refs) > 0
		  AND NOT EXISTS (
		    SELECT 1 FROM jsonb_array_elements(affected_refs) AS elem
		    WHERE COALESCE(elem->>'kind', '') <> 'outbox'
		  )
		ORDER BY deleted_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&workspaceID, &actorID, &conversationID, &deletionEpoch, &refsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		out.Idle = true
		out.Note = "no non-empty pending DeletionMarker for outbox tombstone; idle (mixed still residual)"
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return out, err
	}

	var refs []map[string]any
	if err = json.Unmarshal(refsRaw, &refs); err != nil {
		out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
		out.DeletionEpoch = deletionEpoch
		out.ProcessingState = "pending"
		out.Note = "affected_refs JSON unreadable; left pending (no fake outbox tombstone)"
		return out, tx.Commit(ctx)
	}
	if len(refs) == 0 {
		out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
		out.DeletionEpoch = deletionEpoch
		out.ProcessingState = "pending"
		out.AffectedRefsCount = 0
		out.Note = "empty affected_refs after parse; use ProcessPersonalDeletionMarkerOnce (Batch H), not outbox tombstone"
		return out, tx.Commit(ctx)
	}
	outboxOnly := true
	for _, ref := range refs {
		kind, _ := ref["kind"].(string)
		if kind != "outbox" {
			outboxOnly = false
			break
		}
	}
	out.WorkspaceID, out.ActorID, out.ConversationID = workspaceID, actorID, conversationID
	out.DeletionEpoch = deletionEpoch
	out.AffectedRefsCount = len(refs)
	if !outboxOnly {
		// Leave pending: mixed or export-kind refs need other workers / mixed residual.
		out.ProcessingState = "pending"
		out.Note = "non-outbox affected_refs left pending; mixed / export kinds not claimed by outbox tombstone"
		return out, tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `
		UPDATE personal_conversation_deletion_markers
		SET processing_state = 'processing'
		WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4
		  AND processing_state = 'pending'`, workspaceID, actorID, conversationID, deletionEpoch)
	if err != nil {
		return out, err
	}
	// Marker-local tombstone: stamp backup_expiry_status so receipt is durable without
	// inventing a personal outbox store or performing fake hard delete.
	_, err = tx.Exec(ctx, `
		UPDATE personal_conversation_deletion_markers
		SET processing_state = 'done', backup_expiry_status = 'outbox_refs_tombstoned'
		WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND deletion_epoch=$4
		  AND processing_state = 'processing'`, workspaceID, actorID, conversationID, deletionEpoch)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Processed = true
	out.ProcessingState = "done"
	out.OutboxTombstone = "ran_refs"
	out.AsyncCleanup = "not_ready"
	out.ExportRevoke = "not_ready"
	out.ProcessedAt = time.Now().UTC()
	out.Note = "outbox tombstone ran for outbox-kind affected_refs -> done (marker-local); export revoke / asyncCleanup still not_ready (full chain not claimed)"
	return out, nil
}

// PersonalAffectedRefsClassification is the Batch M kind-class for honesty.
type PersonalAffectedRefsClassification struct {
	Class      string   `json:"class"` // empty|export_only|outbox_only|mixed|unknown|error
	Kinds      []string `json:"kinds,omitempty"`
	Count      int      `json:"count"`
	HasExport  bool     `json:"hasExport"`
	HasOutbox  bool     `json:"hasOutbox"`
	HasUnknown bool     `json:"hasUnknown"`
}

// ClassifyPersonalAffectedRefs classifies affected_refs JSON for Batch M honesty.
// Pure helper — does not mutate markers or claim worker completion.
func ClassifyPersonalAffectedRefs(refsRaw []byte) PersonalAffectedRefsClassification {
	out := PersonalAffectedRefsClassification{Class: "empty", Kinds: nil, Count: 0}
	if len(refsRaw) == 0 || string(refsRaw) == "null" {
		return out
	}
	var refs []map[string]any
	if err := json.Unmarshal(refsRaw, &refs); err != nil {
		out.Class = "error"
		return out
	}
	if len(refs) == 0 {
		return out
	}
	kindSet := map[string]struct{}{}
	for _, ref := range refs {
		kind, _ := ref["kind"].(string)
		kindSet[kind] = struct{}{}
		switch kind {
		case "export":
			out.HasExport = true
		case "outbox":
			out.HasOutbox = true
		default:
			out.HasUnknown = true
		}
	}
	for k := range kindSet {
		if k != "" {
			out.Kinds = append(out.Kinds, k)
		}
	}
	out.Count = len(refs)
	switch {
	case out.HasUnknown:
		out.Class = "unknown"
	case out.HasExport && out.HasOutbox:
		out.Class = "mixed"
	case out.HasExport:
		out.Class = "export_only"
	case out.HasOutbox:
		out.Class = "outbox_only"
	default:
		out.Class = "unknown"
		out.HasUnknown = true
	}
	return out
}

// HonestyFromPersonalAffectedRefs builds a Batch M honesty receipt from refs without
// claiming processing done / full-chain / cron. Used by inspect + tests.
func HonestyFromPersonalAffectedRefs(refsRaw []byte) PersonalDeletionMarkerAsyncResult {
	c := ClassifyPersonalAffectedRefs(refsRaw)
	out := PersonalDeletionMarkerAsyncResult{
		Processed:         false,
		ProcessingState:   "pending",
		AsyncCleanup:      "not_ready",
		ExportRevoke:      "not_ready",
		OutboxTombstone:   "not_ready",
		AffectedRefsCount: c.Count,
		MixedKindClass:    c.Class,
		MixedDisposition:  "surfaced",
	}
	switch c.Class {
	case "empty":
		out.AsyncCleanup = "empty"
		out.Note = "affected_refs empty: Batch H async cleanup path applicable; export/outbox not claimed; full chain not claimed"
	case "export_only":
		out.Note = "affected_refs export-only: Batch I export revoke applicable; not claimed done here; full chain not claimed"
	case "outbox_only":
		out.Note = "affected_refs outbox-only: Batch J outbox tombstone applicable; not claimed done here; full chain not claimed"
	case "mixed":
		out.ExportRevoke = "partial"
		out.OutboxTombstone = "partial"
		out.Note = "affected_refs mixed export+outbox: H/I/J kind-only workers do not claim; honest partial; full chain / cron not claimed"
	case "unknown":
		out.ExportRevoke = "refused"
		out.OutboxTombstone = "refused"
		out.Note = "affected_refs unknown kind: refuse pretend-complete; full chain / cron not claimed"
	default:
		out.AsyncCleanup = "error"
		out.ExportRevoke = "error"
		out.OutboxTombstone = "error"
		out.MixedKindClass = "error"
		out.Note = "affected_refs unreadable: honest error; refuse pretend-complete / full chain"
	}
	return out
}

// InspectPersonalDeletionMarkerMixedKindOnce surfaces honesty for one pending marker
// whose affected_refs are mixed (export+outbox) or unknown — without advancing
// processing_state to done. Batch M thin honesty slice (no fake full-chain / cron).
func (r *Repository) InspectPersonalDeletionMarkerMixedKindOnce(ctx context.Context) (PersonalDeletionMarkerAsyncResult, error) {
	out := PersonalDeletionMarkerAsyncResult{
		AsyncCleanup:     "not_ready",
		ExportRevoke:     "not_ready",
		OutboxTombstone:  "not_ready",
		MixedDisposition: "idle",
		Note:             "DeletionMarker mixed-kind honesty inspect: mixed/unknown pending only; does not claim done / full-chain / cron",
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)

	var workspaceID, actorID, conversationID string
	var deletionEpoch int64
	var refsRaw []byte
	var processingState string
	// Mixed or unknown: non-empty pending that is neither export-only nor outbox-only.
	err = tx.QueryRow(ctx, `
		SELECT workspace_id, actor_id, conversation_id, deletion_epoch, affected_refs, processing_state
		FROM personal_conversation_deletion_markers
		WHERE processing_state = 'pending'
		  AND affected_refs IS NOT NULL
		  AND jsonb_typeof(affected_refs) = 'array'
		  AND jsonb_array_length(affected_refs) > 0
		  AND EXISTS (
		    SELECT 1 FROM jsonb_array_elements(affected_refs) AS elem
		    WHERE COALESCE(elem->>'kind', '') <> 'export'
		  )
		  AND EXISTS (
		    SELECT 1 FROM jsonb_array_elements(affected_refs) AS elem
		    WHERE COALESCE(elem->>'kind', '') <> 'outbox'
		  )
		ORDER BY deleted_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1`).Scan(&workspaceID, &actorID, &conversationID, &deletionEpoch, &refsRaw, &processingState)
	if errors.Is(err, pgx.ErrNoRows) {
		out.Idle = true
		out.MixedDisposition = "idle"
		out.Note = "no pending mixed/unknown DeletionMarker; idle (no fake complete)"
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return out, err
	}

	honesty := HonestyFromPersonalAffectedRefs(refsRaw)
	honesty.WorkspaceID, honesty.ActorID, honesty.ConversationID = workspaceID, actorID, conversationID
	honesty.DeletionEpoch = deletionEpoch
	honesty.ProcessingState = processingState // remain pending
	honesty.Processed = false
	honesty.Idle = false
	honesty.MixedDisposition = "surfaced"
	// Explicitly do NOT update processing_state — honesty surface only.
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	return honesty, nil
}

// personalConversationPersonaLocked loads persona for delete auth, including
// already-deleted rows so idempotent DELETE can still enforce member gates.
func (r *Repository) personalConversationPersona(ctx context.Context, scope Scope, id string) (persona string, err error) {
	if !personalID(id) {
		return "", pgx.ErrNoRows
	}
	if err = personalAuthority(ctx, r.Pool, scope, false); err != nil {
		return "", err
	}
	err = r.Pool.QueryRow(ctx, `SELECT persona_id FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, id, scope.WorkspaceID, scope.ActorID).Scan(&persona)
	return persona, err
}
