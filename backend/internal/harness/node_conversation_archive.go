package harness

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Only organization metadata is stored; no transcript, title or draft copy.
type NodeConversationArchiveRequest struct {
	OperationID              string `json:"operationId"`
	ProjectID                string `json:"projectId"`
	BranchID                 string `json:"branchId"`
	TargetObjectID           string `json:"targetObjectId"`
	ExpectedMetadataRevision string `json:"expectedMetadataRevision"`
	Archived                 bool   `json:"archived"`
}
type NodeConversationArchiveReceipt struct {
	SchemaVersion    int                            `json:"schemaVersion"`
	WorkspaceID      string                         `json:"workspaceId"`
	ActorID          string                         `json:"actorId"`
	ThreadID         string                         `json:"threadId"`
	Request          NodeConversationArchiveRequest `json:"request"`
	RequestDigest    string                         `json:"requestDigest"`
	State            string                         `json:"state"`
	MetadataRevision string                         `json:"metadataRevision"`
	Archived         bool                           `json:"archived"`
	RecordedAt       time.Time                      `json:"recordedAt"`
}

// Lock project -> current membership -> branch before a thread/operation. Read
// permission suffices to organize one's private history, even after the target
// disappears or the project becomes read-only. No source object is modified.
func nodeArchiveAuthorityTx(ctx context.Context, tx pgx.Tx, scope Scope) error {
	var found string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, scope.ProjectID, scope.WorkspaceID).Scan(&found); err != nil {
		return err
	}
	err := tx.QueryRow(ctx, `SELECT user_id::text FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL FOR SHARE`, scope.WorkspaceID, scope.ActorID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return nodeError("AUTH_REVOKED", "当前工作室访问权限已失效，原操作编号保持不变")
	}
	if err != nil {
		return err
	}
	return tx.QueryRow(ctx, `SELECT id::text FROM branches WHERE id::text=$1 AND project_id::text=$2 AND workspace_id::text=$3 FOR SHARE`, scope.BranchID, scope.ProjectID, scope.WorkspaceID).Scan(&found)
}
func nodeArchiveRequestValid(in NodeConversationArchiveRequest) bool {
	n, ok := nodeDecimal(in.ExpectedMetadataRevision)
	return personalID(in.OperationID) && personalID(in.ProjectID) && personalID(in.BranchID) && personalID(in.TargetObjectID) && ok && n > 0
}
func nodeArchiveSameScope(c NodeConversation, in NodeConversationArchiveRequest) bool {
	return c.ProjectID == in.ProjectID && c.BranchID == in.BranchID && c.TargetObjectID == in.TargetObjectID
}
func nodeArchiveReceipt(ctx context.Context, q branchQuery, owner Scope, thread, id string) (out NodeConversationArchiveReceipt, err error) {
	var raw []byte
	err = q.QueryRow(ctx, `SELECT receipt FROM node_conversation_archive_operations WHERE workspace_id::text=$1 AND actor_id::text=$2 AND conversation_id::text=$3 AND operation_id::text=$4`, owner.WorkspaceID, owner.ActorID, thread, id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return
}

func (r *Repository) ArchiveNodeConversation(ctx context.Context, owner Scope, thread string, in NodeConversationArchiveRequest) (out NodeConversationArchiveReceipt, err error) {
	if !personalID(thread) || !nodeArchiveRequestValid(in) {
		return out, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "请核对原话题、归档动作及元数据版本")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	scope := Scope{WorkspaceID: owner.WorkspaceID, ActorID: owner.ActorID, ProjectID: in.ProjectID, BranchID: in.BranchID, ObjectIDs: []string{in.TargetObjectID}}
	if err = nodeArchiveAuthorityTx(ctx, tx, scope); err != nil {
		return out, err
	}
	c, err := loadNodeConversation(ctx, tx, owner, thread, true)
	if err != nil {
		return out, err
	}
	if !nodeArchiveSameScope(c, in) {
		return out, pgx.ErrNoRows
	}
	if c.Deleted {
		return out, nodeConversationDeletedErr()
	}
	// A single operation identity is private to its actor/workspace, across all
	// of that actor's threads. Never silently bind a reused ID to a new thread.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,13616))`, owner.WorkspaceID+":"+owner.ActorID+":"+in.OperationID); err != nil {
		return out, err
	}
	digest := nodeDigest(struct {
		ThreadID string                         `json:"threadId"`
		Request  NodeConversationArchiveRequest `json:"request"`
	}{thread, in})
	var oldThread, oldDigest string
	err = tx.QueryRow(ctx, `SELECT conversation_id::text,request_digest FROM node_conversation_archive_operations WHERE workspace_id::text=$1 AND actor_id::text=$2 AND operation_id::text=$3`, owner.WorkspaceID, owner.ActorID, in.OperationID).Scan(&oldThread, &oldDigest)
	if err == nil {
		if oldThread != thread || oldDigest != digest {
			return out, nodeError("IDEMPOTENCY_CONFLICT", "原归档操作编号已绑定另一份请求")
		}
		out, err = nodeArchiveReceipt(ctx, tx, owner, thread, in.OperationID)
		if err != nil {
			return out, err
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out = NodeConversationArchiveReceipt{SchemaVersion: 1, WorkspaceID: owner.WorkspaceID, ActorID: owner.ActorID, ThreadID: thread, Request: in, RequestDigest: digest, State: "conflict", MetadataRevision: c.MetadataRevision, Archived: c.Archived, RecordedAt: time.Now().UTC()}
	// Archive metadata CAS is separate from append/head CAS. In-flight original
	// turns and replies can continue without invalidating list organization.
	if c.MetadataRevision == in.ExpectedMetadataRevision && c.MetadataRevision != "9223372036854775807" {
		err = tx.QueryRow(ctx, `UPDATE node_conversations SET archived=$2,metadata_revision=metadata_revision+1,revision=revision+1 WHERE id::text=$1 AND metadata_revision::text=$3 RETURNING metadata_revision::text`, thread, in.Archived, in.ExpectedMetadataRevision).Scan(&out.MetadataRevision)
		if err != nil {
			return out, err
		}
		out.State = "applied"
		out.Archived = in.Archived
	}
	_, err = tx.Exec(ctx, `INSERT INTO node_conversation_archive_operations(workspace_id,actor_id,operation_id,project_id,branch_id,target_object_id,conversation_id,request_digest,receipt)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, owner.WorkspaceID, owner.ActorID, in.OperationID, in.ProjectID, in.BranchID, in.TargetObjectID, thread, digest, marshal(out))
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) NodeConversationArchiveOperation(ctx context.Context, owner Scope, thread, id string) (out NodeConversationArchiveReceipt, err error) {
	if !personalID(thread) || !personalID(id) {
		return out, pgx.ErrNoRows
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// Discover only this actor's private scope, then lock fresh authority on the
	// same connection. Never acquire the Pool again while this tx is held.
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = nodeOwnerReadAuthority(ctx, tx, owner); err != nil {
		return out, err
	}
	var scope Scope
	scope.WorkspaceID, scope.ActorID = owner.WorkspaceID, owner.ActorID
	err = tx.QueryRow(ctx, `SELECT project_id::text,branch_id::text FROM node_conversations WHERE id::text=$1 AND workspace_id::text=$2 AND actor_id::text=$3`, thread, owner.WorkspaceID, owner.ActorID).Scan(&scope.ProjectID, &scope.BranchID)
	if err != nil {
		return out, err
	}
	if err = nodeArchiveAuthorityTx(ctx, tx, scope); err != nil {
		return out, err
	}
	out, err = nodeArchiveReceipt(ctx, tx, owner, thread, id)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
