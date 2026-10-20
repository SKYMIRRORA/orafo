-- Ephemeral client state is not a work revision or a durable activity history.
CREATE UNLOGGED TABLE collaboration_clients (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id),
  token_hash text NOT NULL,
  sequence bigint NOT NULL CHECK (sequence > 0),
  state jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  expires_at timestamptz NOT NULL
);
CREATE INDEX collaboration_clients_scope ON collaboration_clients(project_id,branch_id,expires_at);

CREATE TABLE edit_leases (
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
  resource_kind text NOT NULL CHECK(resource_kind IN ('timeline','mask')),
  resource_id uuid NOT NULL,
  generation bigint NOT NULL DEFAULT 0,
  holder_user_id uuid REFERENCES users(id),
  holder_client_id uuid,
  holder_membership_revision bigint,
  token_hash text,
  acquired_at timestamptz,
  renewed_at timestamptz,
  expires_at timestamptz,
  reserved_user_id uuid REFERENCES users(id),
  reserved_client_id uuid,
  reserved_request_id uuid,
  reserved_until timestamptz,
  PRIMARY KEY(project_id,resource_kind,resource_id)
);
CREATE INDEX edit_leases_scope ON edit_leases(project_id,branch_id);
CREATE TABLE edit_takeover_requests (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
  resource_kind text NOT NULL CHECK(resource_kind IN ('timeline','mask')),
  resource_id uuid NOT NULL,
  requested_generation bigint NOT NULL,
  requester_user_id uuid NOT NULL REFERENCES users(id),
  requester_client_id uuid NOT NULL,
  reason text NOT NULL,
  status text NOT NULL CHECK(status IN ('pending','declined','withdrawn','offered','claimed','superseded')),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  expires_at timestamptz NOT NULL,
  resolved_at timestamptz
);
CREATE INDEX edit_takeover_requests_scope ON edit_takeover_requests(project_id,resource_kind,resource_id,expires_at);
CREATE TABLE edit_lease_operations (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  actor_id uuid NOT NULL REFERENCES users(id),
  action text NOT NULL,
  request_hash text NOT NULL,
  receipt jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE edit_lease_audit (
  seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
  resource_kind text NOT NULL,
  resource_id uuid NOT NULL,
  operation_id uuid NOT NULL,
  actor_id uuid NOT NULL REFERENCES users(id),
  action text NOT NULL,
  reason text NOT NULL DEFAULT '',
  before_state jsonb NOT NULL,
  after_state jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
