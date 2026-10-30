-- A non-billable user plan. It never creates an order, grants credits or renews.
CREATE TABLE billing_change_schedules (
 workspace_id uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
 expected_subscription_ends_at timestamptz NOT NULL,
 target_tier text NOT NULL CHECK(target_tier IN ('chenghuai','yishi','yufeng','lingxu','yuhua')),
 target_cycle text NOT NULL CHECK(target_cycle IN ('month','year')),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 updated_by uuid NOT NULL REFERENCES users(id), updated_at timestamptz NOT NULL DEFAULT now()
);
