-- P0 bots registry: creator-private multi-bot list+create (Option A).
-- Not personal_agents / members / persona_id. local-assistant stays out-of-band.
CREATE TABLE bots (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name text NOT NULL CHECK (char_length(name) >= 1 AND char_length(name) <= 40),
  summary text CHECK (summary IS NULL OR char_length(summary) <= 500),
  instructions text CHECK (instructions IS NULL OR char_length(instructions) <= 2000),
  client_request_id uuid,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX bots_owner_list ON bots(workspace_id, owner_user_id, created_at DESC, id);
CREATE UNIQUE INDEX bots_owner_client_request
  ON bots(workspace_id, owner_user_id, client_request_id)
  WHERE client_request_id IS NOT NULL;
