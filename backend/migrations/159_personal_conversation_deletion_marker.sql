-- Personal DeletionMarker pending write (R-1021-16 design DeletionMarker thin slice).
-- Written in the same DELETE transaction as the sync tombstone.
-- Async cleanup worker, export revoke, and outbox tombstone sweep remain deferred.
CREATE TABLE personal_conversation_deletion_markers (
  workspace_id text NOT NULL,
  actor_id text NOT NULL,
  conversation_id text NOT NULL,
  deletion_epoch bigint NOT NULL CHECK (deletion_epoch >= 1),
  deleted_at timestamptz NOT NULL,
  affected_refs jsonb NOT NULL DEFAULT '[]'::jsonb,
  processing_state text NOT NULL DEFAULT 'pending'
    CHECK (processing_state IN ('pending', 'processing', 'done', 'failed')),
  backup_expiry_status text NOT NULL DEFAULT 'unset',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, actor_id, conversation_id, deletion_epoch)
);

CREATE INDEX personal_conversation_deletion_markers_pending
  ON personal_conversation_deletion_markers (workspace_id, processing_state, deleted_at)
  WHERE processing_state IN ('pending', 'processing');
