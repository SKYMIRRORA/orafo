-- Project management extends the existing project. Default fields never gate
-- legacy projects; only an explicit pause blocks new production admission.
ALTER TABLE projects ADD COLUMN lead_user_id uuid REFERENCES users;
ALTER TABLE projects ADD COLUMN due_date date;
ALTER TABLE projects ADD COLUMN paused_at timestamptz;
ALTER TABLE projects ADD COLUMN paused_by uuid REFERENCES users;
ALTER TABLE projects ADD COLUMN pause_reason text NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN lifecycle jsonb NOT NULL DEFAULT '{}';
ALTER TABLE projects ADD CONSTRAINT projects_pause_consistency CHECK (
 (paused_at IS NULL AND paused_by IS NULL AND pause_reason='') OR
 (paused_at IS NOT NULL AND paused_by IS NOT NULL AND length(trim(pause_reason))>0)
);
CREATE TABLE project_lifecycle_events (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 cycle bigint NOT NULL CHECK(cycle>0),
 event_type text NOT NULL CHECK(event_type IN ('arranged','began','paused','resumed','reopened','branch_changed','provided','provision_corrected','provision_voided')),
 actor_id uuid NOT NULL REFERENCES users,
 command_id uuid NOT NULL UNIQUE REFERENCES commands DEFERRABLE INITIALLY DEFERRED,
 project_revision bigint NOT NULL,
 revision bigint NOT NULL DEFAULT 1,
 previous_event_id uuid REFERENCES project_lifecycle_events,
 basis_digest text NOT NULL,
 data jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX project_lifecycle_history ON project_lifecycle_events(project_id,project_revision DESC,id);
