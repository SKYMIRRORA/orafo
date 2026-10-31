-- Personal ConversationThread fork lineage (R-1021-16 design §6/§10).
-- Immutable prefix reference: source_conversation_id + fork_through_seq/turn + digest.
-- Does not copy turns or start a Run. History prefix lazy-load remains client/source GET.
ALTER TABLE personal_agent_conversations
  ADD COLUMN source_conversation_id text REFERENCES personal_agent_conversations (id),
  ADD COLUMN fork_through_turn_id text,
  ADD COLUMN fork_through_seq bigint,
  ADD COLUMN fork_source_digest text NOT NULL DEFAULT '',
  ADD COLUMN fork_request_id text NOT NULL DEFAULT '',
  ADD CONSTRAINT personal_conversation_fork_lineage_consistent CHECK (
    (
      source_conversation_id IS NULL
      AND fork_through_turn_id IS NULL
      AND fork_through_seq IS NULL
      AND fork_source_digest = ''
      AND fork_request_id = ''
    )
    OR (
      source_conversation_id IS NOT NULL
      AND fork_through_turn_id IS NOT NULL
      AND fork_through_seq IS NOT NULL
      AND fork_through_seq >= 1
      AND char_length(fork_source_digest) = 64
      AND fork_request_id <> ''
    )
  );

CREATE UNIQUE INDEX personal_conversation_fork_request
  ON personal_agent_conversations (workspace_id, actor_id, fork_request_id)
  WHERE fork_request_id <> '';

CREATE INDEX personal_conversation_fork_source
  ON personal_agent_conversations (workspace_id, actor_id, source_conversation_id)
  WHERE source_conversation_id IS NOT NULL;
