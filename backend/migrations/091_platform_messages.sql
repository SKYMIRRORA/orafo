-- Studio letters: model updates, retirements, discounts, campaigns, notices.
-- Distinct from runtime activity and community interaction notifications.
CREATE TABLE platform_messages (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  author_id uuid NOT NULL REFERENCES users(id),
  kind text NOT NULL CHECK (kind IN ('model_update', 'model_retire', 'discount', 'campaign', 'notice')),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80),
  summary text NOT NULL CHECK (char_length(summary) BETWEEN 1 AND 160),
  body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4000),
  status text NOT NULL CHECK (status IN ('draft', 'published', 'archived')),
  model_id text NOT NULL DEFAULT '' CHECK (model_id = '' OR model_id ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
  action text NOT NULL DEFAULT 'none' CHECK (action IN ('none', 'membership', 'home', 'projects', 'skills', 'knowledge', 'explore', 'director', 'console')),
  pinned boolean NOT NULL DEFAULT false,
  starts_at timestamptz,
  ends_at timestamptz,
  published_at timestamptz,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision >= 1),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (status <> 'published' OR starts_at IS NOT NULL),
  CHECK (ends_at IS NULL OR (starts_at IS NOT NULL AND ends_at > starts_at)),
  CHECK (status <> 'published' OR kind NOT IN ('model_update', 'model_retire') OR model_id <> ''),
  CHECK (status <> 'published' OR kind NOT IN ('discount', 'campaign') OR ends_at IS NOT NULL)
);
CREATE INDEX platform_messages_inbox ON platform_messages (workspace_id, pinned DESC, published_at DESC, id DESC) WHERE status = 'published';
CREATE INDEX platform_messages_manage ON platform_messages (workspace_id, updated_at DESC, id DESC);

CREATE TABLE platform_message_reads (
  message_id uuid NOT NULL REFERENCES platform_messages(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  read_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (message_id, user_id)
);
