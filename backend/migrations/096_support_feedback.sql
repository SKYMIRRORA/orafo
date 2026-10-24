-- Private, member-authored support requests. Receipt means stored, not resolved.
CREATE TABLE support_feedback (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id),
  request_id uuid NOT NULL,
  category text NOT NULL CHECK (category IN ('bug', 'idea', 'billing', 'other', 'business')),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
  body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 6000),
  contact text NOT NULL DEFAULT '' CHECK (char_length(contact) <= 200),
  -- Reference snapshot checked on submission; a later project deletion must not alter an idempotent receipt.
  project_id uuid,
  status text NOT NULL DEFAULT 'received' CHECK (status = 'received'),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (workspace_id, user_id, request_id)
);
CREATE INDEX support_feedback_member ON support_feedback (workspace_id, user_id, created_at DESC, id DESC);
CREATE INDEX support_feedback_workspace ON support_feedback (workspace_id, created_at DESC, id DESC);
