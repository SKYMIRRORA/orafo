-- Original rejected declarations remain recoverable, separate from applied-only approvals.
CREATE TABLE long_video_method_cover_review_rejections (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES long_video_method_invocations(invocation_id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);
CREATE TABLE long_video_method_package_rejections (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES long_video_method_invocations(invocation_id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);
