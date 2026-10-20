-- Method audit/state only. Comic Entity properties remain the sole document head.
CREATE TABLE comic_method_admissions (
 invocation_id text PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL,
 branch_id uuid NOT NULL, actor_id uuid NOT NULL, canonical_request text NOT NULL,
 request_hash text NOT NULL, state text NOT NULL CHECK(state IN('accepted','rejected')),
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE comic_method_invocations (
 invocation_id text PRIMARY KEY REFERENCES comic_method_admissions(invocation_id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), frozen jsonb NOT NULL,
 candidate jsonb, draft jsonb, draft_revision bigint NOT NULL DEFAULT 0,
 reviewed_digest text NOT NULL DEFAULT '', reviewed_actor uuid,
 command_id uuid UNIQUE, adopted_result jsonb,
 reason text NOT NULL DEFAULT '', control text NOT NULL DEFAULT '' CHECK(control IN('','pause','cancel')),
 revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE comic_method_actions (
 message_id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES comic_method_invocations(invocation_id),
 actor_id uuid NOT NULL, kind text NOT NULL CHECK(kind IN('save','review','adopt','pause','resume','cancel')),
 canonical_request text NOT NULL, request_hash text NOT NULL,
 state text NOT NULL CHECK(state IN('applied','rejected')), receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
