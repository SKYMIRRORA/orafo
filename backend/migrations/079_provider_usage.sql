-- Workspace and project totals for paid provider work. Image rows are written
-- before the provider call; video and speech stay unused until those paths exist.
CREATE TABLE provider_usage (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  project_id uuid NOT NULL,
  run_id uuid,
  modality text NOT NULL CHECK (modality IN ('image', 'video', 'speech', 'text')),
  units numeric NOT NULL CHECK (units >= 0),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX provider_usage_workspace_modality ON provider_usage (workspace_id, modality);
CREATE INDEX provider_usage_project ON provider_usage (project_id);
