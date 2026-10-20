-- Workspace council is an operational journal. It does not enter project
-- snapshots, copy with branches, or grant authority to apply suggestions.
CREATE TABLE council_configs (
 workspace_id uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES users(id),
 revision bigint NOT NULL DEFAULT 1,
 document jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE council_signals (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES users(id),
 request_digest text NOT NULL,
 document jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX council_signals_workspace ON council_signals(workspace_id,created_at DESC,id);
CREATE TABLE council_reports (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES users(id),
 report_day date NOT NULL,
 engine text NOT NULL CHECK(engine IN ('rules','ai')),
 revision bigint NOT NULL DEFAULT 1,
 document jsonb NOT NULL,
 lease_token uuid,
 lease_until timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(workspace_id,report_day,engine)
);
CREATE INDEX council_reports_workspace ON council_reports(workspace_id,created_at DESC,id);
CREATE TABLE council_report_requests (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 report_id uuid NOT NULL REFERENCES council_reports(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now()
);
