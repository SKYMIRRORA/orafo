-- Personal-agent preferences: durable personal-memory master toggle (Batch G / mem-2 prefs handoff).
-- Independent of per-turn useMemories on POST messages and of profile/memory authoring revisions.
CREATE TABLE personal_agent_preferences (
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  personal_memory_enabled boolean NOT NULL DEFAULT true,
  revision bigint NOT NULL DEFAULT 0 CHECK (revision >= 0 AND revision < 9007199254740991),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, user_id)
);
