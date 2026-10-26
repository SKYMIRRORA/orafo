-- Operator-only provided-index byte evidence; never a project document or Run.
CREATE TABLE console_asset_verification_receipts (
 id uuid PRIMARY KEY,
 authority_id uuid NOT NULL,
 data_epoch bigint NOT NULL CHECK(data_epoch>0),
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 request_digest text NOT NULL CHECK(request_digest ~ '^[0-9a-f]{64}$'),
 index_digest text NOT NULL CHECK(index_digest ~ '^[0-9a-f]{64}$'),
 record_count integer NOT NULL CHECK(record_count BETWEEN 1 AND 10000),
 object_count integer NOT NULL CHECK(object_count BETWEEN 1 AND record_count),
 total_bytes bigint NOT NULL CHECK(total_bytes BETWEEN 1 AND 1099511627776),
 state text NOT NULL CHECK(state IN ('pending','verified','failed')),
 error_code text CHECK(error_code IS NULL OR error_code IN ('ROOT_UNAVAILABLE','OBJECT_UNAVAILABLE','SIZE_MISMATCH','HASH_MISMATCH','SOURCE_CHANGED')),
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 finished_at timestamptz,
 CHECK((state='pending' AND finished_at IS NULL AND error_code IS NULL) OR
       (state='verified' AND finished_at IS NOT NULL AND error_code IS NULL) OR
       (state='failed' AND finished_at IS NOT NULL AND error_code IS NOT NULL))
);
CREATE INDEX console_asset_verification_recent ON console_asset_verification_receipts(workspace_id,authority_id,data_epoch,started_at DESC,id);
