-- Creative Admin (创作管理员) P0 task journal. Workspace-owner scoped like council;
-- Numbering lock: 158 = admin_tasks (153 reserved for account starred on main; do not renumber to 153).
-- document jsonb holds AdminTask including folded Brief and action history.
-- Does not enter project snapshots or grant payment / G-04 / GPU / harness.
CREATE TABLE admin_tasks (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES users(id),
 status text NOT NULL CHECK(status IN ('running','needs_you','done','blocked')),
 document jsonb NOT NULL CHECK(jsonb_typeof(document)='object'),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_tasks_workspace_project ON admin_tasks(workspace_id,project_id,updated_at DESC,id);
CREATE INDEX admin_tasks_workspace_status ON admin_tasks(workspace_id,status,updated_at DESC);
