-- Operator observations are not project documents, dispatch authority or fees.
CREATE TABLE console_worker_heartbeats (
 instance_id uuid PRIMARY KEY,
 kind text NOT NULL CHECK(kind='general'),
 queues jsonb NOT NULL CHECK(jsonb_typeof(queues)='array'),
 state text NOT NULL CHECK(state IN ('starting','ready','startup_failed','stopped')),
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX console_worker_heartbeats_recent ON console_worker_heartbeats(observed_at DESC);
