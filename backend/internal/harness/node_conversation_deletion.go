package harness

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// NodeConversationDeletion is the synchronous logical-delete / sync-tombstone
// receipt for a private node thread (Batch O thin slice).
// DeletionMarker cron / async full-chain are NOT claimed here.
type NodeConversationDeletion struct {
	ConversationID string    `json:"conversationId"`
	Deleted        bool      `json:"deleted"`
	DeletionEpoch  int64     `json:"deletionEpoch"`
	Revision       int64     `json:"revision"`
	DeletedAt      time.Time `json:"deletedAt"`
}

// NodeConversationDeletionHonesty is the Batch O honesty envelope for empty /
// error / partial / not_ready residuals. Never upgrades DeletionMarker cron or
// full-chain to done.
type NodeConversationDeletionHonesty struct {
	SyncTombstone   string `json:"syncTombstone"`
	DeletionMarker  string `json:"deletionMarker"`
	AsyncCleanup    string `json:"asyncCleanup"`
	ExportRevoke    string `json:"exportRevoke"`
	OutboxTombstone string `json:"outboxTombstone"`
	CronDispatch    string `json:"cronDispatch"`
	FullChain       string `json:"fullChain"`
	Note            string `json:"note"`
}

func nodeConversationDeletedErr() error {
	return nodeError("NODE_CONVERSATION_DELETED", "这段节点对话已删除，不能再写入或读取详情")
}

// NodeDeletionHonestyEnvelope returns the fixed Batch O residual honesty for a
// successful sync tombstone. Cron / DeletionMarker / full-chain stay not_ready.
func NodeDeletionHonestyEnvelope(sync string) NodeConversationDeletionHonesty {
	if sync == "" {
		sync = "applied"
	}
	return NodeConversationDeletionHonesty{
		SyncTombstone:   sync,
		DeletionMarker:  "not_ready",
		AsyncCleanup:    "not_ready",
		ExportRevoke:    "not_ready",
		OutboxTombstone: "not_ready",
		CronDispatch:    "not_ready",
		FullChain:       "not_ready",
		Note:            "Batch O node sync tombstone only; DeletionMarker cron / async cleanup / export revoke / outbox / full-chain not claimed",
	}
}

// NodeDeletionHonestyEmpty is honest empty when no deleteable row matched.
func NodeDeletionHonestyEmpty() NodeConversationDeletionHonesty {
	h := NodeDeletionHonestyEnvelope("empty")
	h.DeletionMarker = "empty"
	h.Note = "Batch O: no node conversation delete target; DeletionMarker cron / full-chain not claimed"
	return h
}

// NodeDeletionHonestyError is honest error residual (no pretend-complete).
func NodeDeletionHonestyError() NodeConversationDeletionHonesty {
	h := NodeDeletionHonestyEnvelope("error")
	h.DeletionMarker = "error"
	h.AsyncCleanup = "error"
	h.FullChain = "refused"
	h.Note = "Batch O: node delete error residual; refuse pretend DeletionMarker cron / full-chain complete"
	return h
}

// NodeDeletionHonestyPartial is honest partial when sync tombstone applied but
// downstream async paths remain residual.
func NodeDeletionHonestyPartial() NodeConversationDeletionHonesty {
	h := NodeDeletionHonestyEnvelope("partial")
	h.DeletionMarker = "partial"
	h.Note = "Batch O: node sync tombstone partial honesty; DeletionMarker cron / full-chain still residual"
	return h
}

// DeleteNodeConversation logically deletes an owner-private node thread under
// the same row lock used by writers. expectedRevision CAS against live revision;
// deletion_epoch increments once per successful delete. No DeletionMarker row
// is written (node marker table / cron not in this thin slice).
func (r *Repository) DeleteNodeConversation(ctx context.Context, owner Scope, id string, expectedRevision int64) (NodeConversationDeletion, error) {
	out := NodeConversationDeletion{ConversationID: id, Deleted: true}
	if !personalID(id) || expectedRevision < 1 {
		return out, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "节点对话删除请求无效：需要合法会话与 revision")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = nodeOwnerReadAuthority(ctx, tx, owner); err != nil {
		return out, err
	}
	var projectID, branchID string
	var deleted bool
	var revision, epoch int64
	var deletedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT project_id::text,branch_id::text,revision,deleted,deletion_epoch,deleted_at FROM node_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 FOR UPDATE`, id, owner.WorkspaceID, owner.ActorID).Scan(&projectID, &branchID, &revision, &deleted, &epoch, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if err != nil {
		return out, err
	}
	scope := Scope{WorkspaceID: owner.WorkspaceID, ActorID: owner.ActorID, ProjectID: projectID, BranchID: branchID}
	if err = nodeArchiveAuthorityTx(ctx, tx, scope); err != nil {
		return out, err
	}
	if deleted {
		if deletedAt == nil {
			return out, nodeConversationDeletedErr()
		}
		out.DeletionEpoch, out.Revision, out.DeletedAt = epoch, revision, *deletedAt
		if expectedRevision != revision {
			return out, nodeError("NODE_CONVERSATION_REVISION_CONFLICT", "节点对话 revision 冲突，请刷新后再删除")
		}
		return out, tx.Commit(ctx)
	}
	if expectedRevision != revision {
		return out, nodeError("NODE_CONVERSATION_REVISION_CONFLICT", "节点对话 revision 冲突，请刷新后再删除")
	}
	err = tx.QueryRow(ctx, `UPDATE node_conversations SET deleted=true, deletion_epoch=deletion_epoch+1, deleted_at=now(), revision=revision+1, updated_at=now() WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND deleted=false RETURNING revision,deletion_epoch,deleted_at`, id, owner.WorkspaceID, owner.ActorID).Scan(&out.Revision, &out.DeletionEpoch, &out.DeletedAt)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
