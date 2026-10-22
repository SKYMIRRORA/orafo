-- Fixed author-scoped creation history is independent of live execution.
-- No triggers update versions when Runs finish, candidates change, or shares expire.
CREATE TABLE creation_versions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL,
 actor_id uuid NOT NULL REFERENCES users(id), operation_id uuid NOT NULL,
 name text NOT NULL CHECK(length(name) BETWEEN 1 AND 120), project_revision bigint NOT NULL,
 request_hash text NOT NULL, digest text NOT NULL, snapshot jsonb NOT NULL,
 process jsonb NOT NULL, coverage jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(project_id,actor_id,operation_id)
);
CREATE INDEX creation_versions_scope ON creation_versions(project_id,branch_id,actor_id,created_at DESC,id);
CREATE TABLE creation_shares (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL,
 actor_id uuid NOT NULL REFERENCES users(id), version_id uuid NOT NULL REFERENCES creation_versions(id),
 prepare_operation_id uuid NOT NULL, request_hash text NOT NULL,
 mode text NOT NULL CHECK(mode IN ('result','process')),
 state text NOT NULL DEFAULT 'prepared' CHECK(state IN ('prepared','published','revoked')),
 digest text NOT NULL, manifest jsonb NOT NULL, token text NOT NULL UNIQUE,
 expires_at timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 published_at timestamptz, revoked_at timestamptz,
 UNIQUE(project_id,actor_id,prepare_operation_id)
);
CREATE INDEX creation_shares_scope ON creation_shares(project_id,branch_id,actor_id,created_at DESC,id);
CREATE TABLE creation_share_commands (
 operation_id uuid PRIMARY KEY, share_id uuid NOT NULL REFERENCES creation_shares(id),
 actor_id uuid NOT NULL REFERENCES users(id), action text NOT NULL,
 request_hash text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
