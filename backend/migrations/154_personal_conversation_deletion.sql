-- Personal conversation logical delete + deletion_epoch write gate (R-1021-16 design section 14).
-- Async DeletionMarker cleanup / export revoke / outbox sweep remain deferred.
ALTER TABLE personal_agent_conversations
  ADD COLUMN deleted boolean NOT NULL DEFAULT false,
  ADD COLUMN deletion_epoch bigint NOT NULL DEFAULT 0 CHECK (deletion_epoch >= 0),
  ADD COLUMN deleted_at timestamptz;

CREATE INDEX personal_agent_conversations_active_owner
  ON personal_agent_conversations (workspace_id, actor_id, persona_id, updated_at DESC, id)
  WHERE deleted = false;
