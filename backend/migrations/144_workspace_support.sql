-- Original feedback receipts remain immutable. Processing is a separate log.
CREATE TABLE workspace_support_channels (
 workspace_id uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
 email text NOT NULL DEFAULT '' CHECK(char_length(email)<=254),
 business_email text NOT NULL DEFAULT '' CHECK(char_length(business_email)<=254),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 updated_by uuid NOT NULL REFERENCES users(id), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE support_feedback_progress_events (
 operation_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 feedback_id uuid NOT NULL REFERENCES support_feedback(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 revision bigint NOT NULL CHECK(revision>0),
 state text NOT NULL CHECK(state IN ('received','processing','needs_information','resolved')),
 reply text NOT NULL DEFAULT '' CHECK(char_length(reply)<=6000),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(feedback_id,revision)
);
CREATE INDEX support_feedback_progress_latest ON support_feedback_progress_events(workspace_id,feedback_id,revision DESC);
CREATE TABLE support_feedback_followups (
 operation_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 feedback_id uuid NOT NULL REFERENCES support_feedback(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 body text NOT NULL CHECK(char_length(body) BETWEEN 1 AND 6000),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX support_feedback_followups_original ON support_feedback_followups(workspace_id,feedback_id,created_at,operation_id);
