ALTER TABLE memberships DROP CONSTRAINT memberships_role_check;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_check CHECK(role IN ('owner','editor','reviewer','viewer'));
ALTER TABLE memberships ADD COLUMN disabled_at timestamptz;
ALTER TABLE memberships ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE memberships ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE memberships ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
CREATE UNIQUE INDEX users_login_name ON users(lower(name));
CREATE TABLE workspace_invitations (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 created_by uuid NOT NULL REFERENCES users,
 role text NOT NULL CHECK(role IN ('editor','reviewer','viewer')),
 token_hash text NOT NULL UNIQUE,
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz,
 accepted_at timestamptz,
 accepted_by uuid REFERENCES users,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workspace_invitations_scope ON workspace_invitations(workspace_id,created_at DESC);
CREATE TABLE workspace_audit (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 actor_id uuid NOT NULL REFERENCES users,
 type text NOT NULL,
 subject_id uuid NOT NULL,
 before jsonb,
 after jsonb,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workspace_audit_scope ON workspace_audit(workspace_id,created_at DESC);
