package harness

import (
	"context"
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
	// Thin DeletionMarker write: pending only. No async cleanup / export revoke / outbox sweep claimed.
	_, err = tx.Exec(ctx, `INSERT INTO personal_conversation_deletion_markers (workspace_id, actor_id, conversation_id, deletion_epoch, deleted_at, affected_refs, processing_state, backup_expiry_status) VALUES ($1,$2,$3,$4,$5,'[]'::jsonb,'pending','unset') ON CONFLICT DO NOTHING`, scope.WorkspaceID, scope.ActorID, id, out.DeletionEpoch, out.DeletedAt)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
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
