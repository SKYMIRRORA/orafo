-- Immutable author review revisions. The original 065 algorithm result is never
-- rewritten; its revision1 projection is materialized on first author mutation.
CREATE TABLE reference_video_reviews (
 plan_id text PRIMARY KEY REFERENCES reference_video_bindings(plan_id),
 revision bigint NOT NULL CHECK(revision>=1),
 document_hash text NOT NULL,
 canonical_document text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE reference_video_review_revisions (
 plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id),
 revision bigint NOT NULL CHECK(revision>=1),
 document_hash text NOT NULL,
 canonical_document text NOT NULL,
 operation_id uuid,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(plan_id,revision)
);
CREATE TABLE reference_video_review_operations (
 operation_id uuid PRIMARY KEY,
 plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id),
 workspace_id uuid NOT NULL,
 project_id uuid NOT NULL,
 branch_id uuid NOT NULL,
 actor_id uuid NOT NULL,
 state text NOT NULL CHECK(state IN('accepted','rejected')),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE reference_video_boundary_results(
 plan_id text PRIMARY KEY REFERENCES reference_video_bindings(plan_id),
 parent_plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id),
 canonical_result text NOT NULL,
 result_hash text NOT NULL,
 total_bytes bigint NOT NULL CHECK(total_bytes>0 AND total_bytes<=67108864),
 review_revision bigint NOT NULL CHECK(review_revision>1),
 review_digest text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE reference_video_boundary_frames(
 plan_id text NOT NULL REFERENCES reference_video_boundary_results(plan_id),
 frame_index integer NOT NULL CHECK(frame_index>=0 AND frame_index<32),
 sha256 text NOT NULL,
 size bigint NOT NULL CHECK(size>0),
 png bytea NOT NULL,
 PRIMARY KEY(plan_id,frame_index),
 CHECK(octet_length(png)=size)
);

CREATE TABLE reference_video_adoptions (
 command_id uuid PRIMARY KEY, plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id),
 workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL, actor_id uuid NOT NULL,
 state text NOT NULL CHECK(state IN('accepted','rejected')), canonical_request text NOT NULL,request_hash text NOT NULL,
 canonical_command text NOT NULL, command_hash text NOT NULL, receipt jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE reference_video_shot_sources (
 entity_id uuid PRIMARY KEY, take_id uuid NOT NULL, asset_id uuid NOT NULL, command_id uuid NOT NULL REFERENCES commands(id) DEFERRABLE INITIALLY DEFERRED,
 plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id), review_revision bigint NOT NULL, review_digest text NOT NULL,
 segment_id uuid NOT NULL, source_record jsonb NOT NULL
);

-- Exact original command receipts; renewable edit-lease proofs are excluded.
CREATE TABLE reference_video_sounds (
 command_id uuid PRIMARY KEY, plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id),
 workspace_id uuid NOT NULL,project_id uuid NOT NULL,branch_id uuid NOT NULL,actor_id uuid NOT NULL,
 state text NOT NULL CHECK(state IN ('accepted','rejected')),
 canonical_request text NOT NULL,request_hash text NOT NULL,canonical_command text NOT NULL,command_hash text NOT NULL,
 receipt jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE reference_video_method_bindings (
 plan_id text PRIMARY KEY REFERENCES reference_video_bindings(plan_id),
 workspace_id uuid NOT NULL,project_id uuid NOT NULL,branch_id uuid NOT NULL,actor_id uuid NOT NULL,
 canonical_pin text NOT NULL,pin_hash text NOT NULL CHECK(pin_hash ~ '^[a-f0-9]{64}$'),
 created_at timestamptz NOT NULL DEFAULT now()
);
