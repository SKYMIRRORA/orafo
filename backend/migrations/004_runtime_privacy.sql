CREATE TABLE IF NOT EXISTS runtime_payload_purge (
 operation_id text PRIMARY KEY,run_id text NOT NULL,requested_at timestamptz NOT NULL DEFAULT now(),completed_at timestamptz,last_error text NOT NULL DEFAULT ''
);
