-- Purpose permission lives on the original knowledge document. These tables
-- hold only command/retrieval identities and hashes, never another source body.
CREATE TABLE knowledge_model_input_commands (
 command_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 knowledge_id uuid NOT NULL,
 action text NOT NULL CHECK(action IN ('grant','withdraw')),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 result_meta jsonb NOT NULL CHECK(jsonb_typeof(result_meta)='object'),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX knowledge_model_input_commands_scope ON knowledge_model_input_commands(workspace_id,actor_id,knowledge_id,created_at);
CREATE TABLE drama_knowledge_previews (
 command_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 target_object_id uuid NOT NULL,
 task_type text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 preview_digest text NOT NULL CHECK(preview_digest ~ '^[a-f0-9]{64}$'),
 goal_digest text NOT NULL CHECK(goal_digest ~ '^[a-f0-9]{64}$'),
 scope_digest text NOT NULL CHECK(scope_digest ~ '^[a-f0-9]{64}$'),
 refs jsonb NOT NULL CHECK(jsonb_typeof(refs)='array'),
 max_entries integer NOT NULL CHECK(max_entries BETWEEN 1 AND 3),
 max_characters integer NOT NULL CHECK(max_characters BETWEEN 1 AND 12000),
 invalidated boolean NOT NULL DEFAULT false,
 payload_deleted boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX drama_knowledge_previews_scope ON drama_knowledge_previews(workspace_id,actor_id,project_id,branch_id,target_object_id,created_at);
