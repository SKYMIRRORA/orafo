-- Fixed local reference-video analysis; no provider scheduler or authored Shot.
CREATE TABLE reference_video_admissions (
 operation_id text PRIMARY KEY,
 workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL, actor_id uuid NOT NULL,
 state text NOT NULL CHECK(state IN ('accepted','rejected')),
 canonical_request text NOT NULL, request_hash text NOT NULL,
 receipt jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reference_video_admissions_scope ON reference_video_admissions(workspace_id,project_id,branch_id,actor_id,created_at,operation_id);
CREATE TABLE reference_video_bindings (
 plan_id text PRIMARY KEY REFERENCES production_plans(id), task_id text NOT NULL REFERENCES production_tasks(id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), generation integer NOT NULL CHECK(generation=1),
 binding jsonb NOT NULL, binding_hash text NOT NULL
);
CREATE TABLE reference_video_results (
 plan_id text PRIMARY KEY REFERENCES reference_video_bindings(plan_id), run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id),
 canonical_result text NOT NULL, result_hash text NOT NULL, total_bytes bigint NOT NULL CHECK(total_bytes>0 AND total_bytes<=67108864),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE reference_video_frames (
 plan_id text NOT NULL REFERENCES reference_video_results(plan_id), frame_index integer NOT NULL CHECK(frame_index>=0 AND frame_index<32),
 sha256 text NOT NULL, size bigint NOT NULL CHECK(size>0 AND size<=67108864), png bytea NOT NULL,
 PRIMARY KEY(plan_id,frame_index), CHECK(octet_length(png)=size)
);
CREATE TABLE reference_video_controls (
 message_id uuid PRIMARY KEY, plan_id text NOT NULL REFERENCES reference_video_bindings(plan_id),
 actor_id uuid NOT NULL, canonical_request text NOT NULL, request_hash text NOT NULL, receipt jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
