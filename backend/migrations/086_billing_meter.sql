ALTER TABLE billing_grants DROP CONSTRAINT billing_grants_bucket_check;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grants_bucket_check CHECK (bucket IN ('subscription','topup','daily','trial'));
ALTER TABLE billing_grants DROP CONSTRAINT billing_grants_source_check;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grants_source_check CHECK (source IN ('purchase','developer','allowance'));
ALTER TABLE billing_grants DROP CONSTRAINT billing_grant_origin;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grant_origin CHECK (
 (source='purchase' AND order_id IS NOT NULL AND bucket IN ('subscription','topup')) OR
 (source='developer' AND order_id IS NULL AND bucket='subscription') OR
 (source='allowance' AND order_id IS NULL AND bucket IN ('daily','trial'))
);
CREATE UNIQUE INDEX billing_grants_daily_period ON billing_grants (workspace_id, period) WHERE bucket='daily';
CREATE UNIQUE INDEX billing_grants_trial_once ON billing_grants (workspace_id) WHERE bucket='trial';

CREATE TABLE billing_holds (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 operation_id text NOT NULL,
 price_version text NOT NULL,
 sku text NOT NULL,
 reserved_credits bigint NOT NULL CHECK (reserved_credits>0),
 settled_credits bigint CHECK (settled_credits IS NULL OR (settled_credits>=0 AND settled_credits<=reserved_credits)),
 status text NOT NULL CHECK (status IN ('held','settled','released')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (workspace_id, operation_id)
);
CREATE TABLE billing_hold_slices (
 hold_id uuid NOT NULL REFERENCES billing_holds(id),
 grant_id uuid NOT NULL REFERENCES billing_grants(id),
 credits bigint NOT NULL CHECK (credits>0),
 PRIMARY KEY (hold_id, grant_id)
);
CREATE INDEX billing_holds_workspace_status ON billing_holds (workspace_id, status);

CREATE TABLE billing_admit (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 action text NOT NULL,
 window_start timestamptz NOT NULL,
 hits integer NOT NULL CHECK (hits>0),
 PRIMARY KEY (workspace_id, action, window_start)
);
CREATE TABLE billing_inflight (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 action text NOT NULL,
 slot text NOT NULL,
 started_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (workspace_id, action, slot)
);
