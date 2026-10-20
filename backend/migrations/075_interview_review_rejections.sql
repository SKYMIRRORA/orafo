-- A rejected declaration is a saved original request, never a human approval.
-- Keep it separate from the applied-only review tables consumed by packaging.
CREATE TABLE interview_method_audio_review_rejections (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 actor_id uuid NOT NULL,
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);
CREATE INDEX interview_method_audio_review_rejections_history ON interview_method_audio_review_rejections(invocation_id,recorded_at,operation_id);
CREATE TABLE interview_method_cover_review_rejections (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);
CREATE INDEX interview_method_cover_review_rejections_history ON interview_method_cover_review_rejections(invocation_id,recorded_at,operation_id);
