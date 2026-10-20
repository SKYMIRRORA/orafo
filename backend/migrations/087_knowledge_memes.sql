-- Workspace knowledge is separate from personal memory and project runtime.
CREATE TABLE knowledge_memes (
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  id uuid NOT NULL,
  author_id uuid NOT NULL REFERENCES users(id),
  origin_key text NOT NULL,
  request_digest text NOT NULL,
  document jsonb NOT NULL CHECK (jsonb_typeof(document) = 'object'),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, id),
  UNIQUE (workspace_id, origin_key)
);
CREATE INDEX knowledge_memes_workspace_updated ON knowledge_memes(workspace_id, updated_at DESC);

CREATE TABLE knowledge_meme_refresh (
  workspace_id uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
  enabled boolean NOT NULL DEFAULT false,
  actor_id uuid NOT NULL REFERENCES users(id),
  lease_id uuid,
  lease_until timestamptz,
  next_refresh_at timestamptz NOT NULL DEFAULT now(),
  state jsonb NOT NULL DEFAULT '{"state":"idle","message":"尚未检查公开热榜"}'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now()
);
