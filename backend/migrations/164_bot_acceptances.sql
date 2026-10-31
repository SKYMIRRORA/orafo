-- P1-F bot acceptances: creator-private pending-acceptance queue (list + decide).
-- Not Decision/G-04/payment/GPU. No bot↔bot messaging. No public create in v1 (producers/tests insert).
CREATE TABLE bot_acceptances (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  bot_id uuid NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
  task_id uuid,
  title text NOT NULL CHECK (char_length(title) >= 1 AND char_length(title) <= 200),
  summary text CHECK (summary IS NULL OR char_length(summary) <= 2000),
  status text NOT NULL CHECK (status IN ('pending', 'accepted', 'rejected')),
  reason text CHECK (reason IS NULL OR char_length(reason) <= 2000),
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX bot_acceptances_owner_status
  ON bot_acceptances(workspace_id, owner_user_id, status, created_at DESC, id);
CREATE INDEX bot_acceptances_bot
  ON bot_acceptances(workspace_id, owner_user_id, bot_id, created_at DESC, id);
