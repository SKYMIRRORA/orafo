-- File checkpoints are execution context, not a replacement task or ledger.
CREATE TABLE sandbox_execution_workspaces(
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id), actor_id uuid NOT NULL REFERENCES users(id),
 project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL REFERENCES branches(id),
 name text NOT NULL CHECK(length(name) BETWEEN 1 AND 80), profile_digest text NOT NULL CHECK(profile_digest ~ '^[0-9a-f]{64}$'),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0), lease_epoch bigint NOT NULL DEFAULT 0 CHECK(lease_epoch>=0),
 lease_owner uuid, lease_expires_at timestamptz, active_checkpoint_id uuid,
 created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL DEFAULT (now()+interval '7 days'),
 CHECK((lease_owner IS NULL)=(lease_expires_at IS NULL))
);
CREATE INDEX sandbox_execution_workspaces_scope ON sandbox_execution_workspaces(workspace_id,actor_id,project_id,branch_id);
CREATE TABLE sandbox_execution_checkpoints(
 id uuid PRIMARY KEY, execution_workspace_id uuid NOT NULL REFERENCES sandbox_execution_workspaces(id),
 source_run_id text NOT NULL REFERENCES runtime_runs(id), manifest jsonb NOT NULL,
 sha256 text NOT NULL CHECK(sha256 ~ '^[0-9a-f]{64}$'), created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL,
 UNIQUE(execution_workspace_id,id), UNIQUE(execution_workspace_id,source_run_id)
);
ALTER TABLE sandbox_execution_workspaces ADD CONSTRAINT sandbox_execution_workspaces_checkpoint_fk
 FOREIGN KEY(id,active_checkpoint_id) REFERENCES sandbox_execution_checkpoints(execution_workspace_id,id);
CREATE TABLE sandbox_execution_checkpoint_files(
 checkpoint_id uuid NOT NULL REFERENCES sandbox_execution_checkpoints(id) ON DELETE CASCADE,
 slot text NOT NULL CHECK(slot IN ('result-json','result-text','result-image')),
 media_type text NOT NULL CHECK(media_type IN ('application/json','text/plain','image/png')),
 size bigint NOT NULL CHECK(size BETWEEN 1 AND 1048576), sha256 text NOT NULL CHECK(sha256 ~ '^[0-9a-f]{64}$'), data bytea NOT NULL,
 PRIMARY KEY(checkpoint_id,slot), CHECK(octet_length(data)=size)
);
CREATE TABLE sandbox_execution_workspace_commands(
 id uuid PRIMARY KEY, execution_workspace_id uuid NOT NULL REFERENCES sandbox_execution_workspaces(id),
 kind text NOT NULL CHECK(kind IN ('lease','checkpoint','restore')), request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 response jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
