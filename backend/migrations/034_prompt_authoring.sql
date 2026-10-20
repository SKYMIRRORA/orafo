-- Prompt revisions remain immutable. Publishing and selecting a default are
-- distinct transactions; legacy definitions deliberately receive no default.
CREATE TABLE runtime_prompt_definitions (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 head_revision bigint NOT NULL DEFAULT 0,
 default_revision bigint,
 metadata_revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO runtime_prompt_definitions(id,workspace_id,project_id,head_revision)
SELECT id,min(workspace_id),min(project_id),max(revision)
FROM runtime_prompt_revisions GROUP BY id;
CREATE INDEX runtime_prompt_definitions_scope ON runtime_prompt_definitions(workspace_id,project_id,updated_at DESC);
CREATE TABLE runtime_prompt_previews (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 branch_id text NOT NULL,
 actor_id text NOT NULL,
 input_hash text NOT NULL,
 payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_previews_scope ON runtime_prompt_previews(workspace_id,project_id,created_at DESC);
CREATE TABLE runtime_prompt_commands (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 actor_id text NOT NULL,
 kind text NOT NULL,
 payload_hash text NOT NULL,
 result jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_commands_scope ON runtime_prompt_commands(workspace_id,project_id,created_at DESC);

