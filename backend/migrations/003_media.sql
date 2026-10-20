CREATE TABLE IF NOT EXISTS media_exports (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), actor_id uuid NOT NULL REFERENCES users(id),
 request_hash text NOT NULL, snapshot jsonb NOT NULL, options jsonb NOT NULL,
 state text NOT NULL CHECK (state IN ('queued','running','succeeded','failed','cancelled')),
 asset_id uuid REFERENCES assets(id), report jsonb, error text NOT NULL DEFAULT '',
 dispatched_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS media_exports_pending ON media_exports(created_at) WHERE dispatched_at IS NULL;
