-- Recoverable library classification only. Original bytes, references, and
-- registered storage accounting are intentionally unchanged.
CREATE TABLE asset_trash (
 asset_id uuid PRIMARY KEY REFERENCES assets(id),
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 trashed boolean NOT NULL,
 revision bigint NOT NULL CHECK(revision>0),
 updated_by uuid NOT NULL REFERENCES users(id),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX asset_trash_workspace ON asset_trash(workspace_id,trashed,asset_id);
CREATE TABLE asset_trash_requests (
 request_id uuid NOT NULL,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 user_id uuid NOT NULL REFERENCES users(id),
 asset_id uuid NOT NULL REFERENCES assets(id),
 action text NOT NULL CHECK(action IN ('trash','restore')),
 expected_revision bigint NOT NULL CHECK(expected_revision>=0),
 result jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,user_id,request_id)
);
