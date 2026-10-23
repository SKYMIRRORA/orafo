-- Drafts may retain an end while their eventual publication start is undecided.
ALTER TABLE platform_messages DROP CONSTRAINT platform_messages_check1;
ALTER TABLE platform_messages ADD CONSTRAINT platform_messages_time_range CHECK (
  ends_at IS NULL OR (status = 'draft' AND starts_at IS NULL) OR (starts_at IS NOT NULL AND ends_at > starts_at)
);

-- Repair premature links created by the former scheduled-publication behavior.
-- Do not invent the predecessor's former pin value, which was not recorded.
UPDATE platform_messages predecessor
SET superseded_by = NULL, revision = predecessor.revision + 1, updated_at = now()
FROM platform_messages successor
WHERE predecessor.superseded_by = successor.id
  AND predecessor.workspace_id = successor.workspace_id
  AND successor.starts_at > now();

CREATE TABLE platform_message_requests (
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  author_id uuid NOT NULL REFERENCES users(id),
  client_request_id uuid NOT NULL,
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
  message_id uuid NOT NULL REFERENCES platform_messages(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, author_id, client_request_id)
);
