CREATE UNIQUE INDEX billing_orders_one_pending_subscription ON billing_orders (workspace_id) WHERE kind='subscription' AND status='pending';
CREATE TABLE auth_login_failures (
 name_key text PRIMARY KEY,
 hits integer NOT NULL CHECK (hits>0),
 window_start timestamptz NOT NULL
);
