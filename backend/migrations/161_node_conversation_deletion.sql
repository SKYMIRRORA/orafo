-- Node conversation logical delete + deletion_epoch write gate (Batch O thin slice).
-- Sync tombstone only. No node DeletionMarker table / cron / full-chain claimed.
ALTER TABLE node_conversations
  ADD COLUMN deleted boolean NOT NULL DEFAULT false,
  ADD COLUMN deletion_epoch bigint NOT NULL DEFAULT 0 CHECK (deletion_epoch >= 0),
  ADD COLUMN deleted_at timestamptz;

CREATE INDEX node_conversations_active_owner
  ON node_conversations (workspace_id, actor_id, project_id, branch_id, updated_at DESC, id)
  WHERE deleted = false;
