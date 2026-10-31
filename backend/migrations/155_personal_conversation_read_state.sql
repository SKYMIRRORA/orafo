-- Personal ConversationReadState (R-1021-16 design): per-device read tip.
-- Does not bump personal_agent_conversations.updated_at / last turn.
-- Client hard scroll sync and node read-state remain deferred.
CREATE TABLE personal_conversation_read_states (
  workspace_id text NOT NULL,
  actor_id text NOT NULL,
  conversation_id text NOT NULL REFERENCES personal_agent_conversations (id),
  device_id text NOT NULL,
  anchor_item_id text NOT NULL DEFAULT '',
  relative_offset double precision NOT NULL DEFAULT 0,
  last_read_seq bigint NOT NULL DEFAULT 0 CHECK (last_read_seq >= 0),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision >= 1),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, actor_id, conversation_id, device_id)
);

CREATE INDEX personal_conversation_read_states_tip
  ON personal_conversation_read_states (workspace_id, actor_id, conversation_id, last_read_seq DESC, updated_at DESC);
