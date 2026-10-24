-- Body-free receipts for original project memories; never a second memory body.
CREATE TABLE drama_memory_commands (
 command_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 -- Historical scope identity survives ordinary target deletion.
 target_object_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('create','confirm','disable','contested','forget')),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 result_meta jsonb NOT NULL CHECK(jsonb_typeof(result_meta)='object'),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX drama_memory_commands_scope ON drama_memory_commands(workspace_id,project_id,branch_id,actor_id,target_object_id,created_at);
