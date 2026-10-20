CREATE TABLE billing_subscriptions (
 workspace_id uuid PRIMARY KEY REFERENCES workspaces(id),
 tier text NOT NULL, cycle text NOT NULL CHECK(cycle IN ('month','year')),
 monthly_credits bigint NOT NULL CHECK(monthly_credits>0),
 starts_at timestamptz NOT NULL, ends_at timestamptz NOT NULL
);
CREATE TABLE billing_orders (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id), request_key uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('subscription','topup')), tier text NOT NULL DEFAULT '',
 cycle text NOT NULL DEFAULT '', credits bigint NOT NULL CHECK(credits>0),
 amount_fen bigint NOT NULL CHECK(amount_fen>0),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','paid','cancelled')),
 created_at timestamptz NOT NULL DEFAULT now(), paid_at timestamptz,
 payment_ref text UNIQUE, UNIQUE(workspace_id,request_key)
);
CREATE TABLE billing_grants (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 order_id uuid NOT NULL REFERENCES billing_orders(id), period integer NOT NULL,
 bucket text NOT NULL CHECK(bucket IN ('subscription','topup')),
 credits bigint NOT NULL CHECK(credits>0), starts_at timestamptz NOT NULL, expires_at timestamptz NOT NULL,
 UNIQUE(order_id,period)
);
CREATE INDEX billing_grants_workspace ON billing_grants(workspace_id,expires_at);
