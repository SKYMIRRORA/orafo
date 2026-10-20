-- Domain records only. Production/Run/Attempt/outbox remain execution owners.
CREATE TABLE product_visual_method_invocations (
 invocation_id text PRIMARY KEY REFERENCES production_plans(id),
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 input jsonb NOT NULL,
 frozen_source jsonb NOT NULL,
 frozen_plan jsonb NOT NULL,
 dependency_lock jsonb NOT NULL,
 renderer_profile_digest text NOT NULL CHECK(renderer_profile_digest ~ '^[0-9a-f]{64}$'),
 image_operations_used integer NOT NULL DEFAULT 0 CHECK(image_operations_used>=0),
 selected_background jsonb,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE product_visual_method_admissions (
 invocation_id text PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 state text NOT NULL CHECK(state IN('accepted','rejected')),
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE product_visual_method_actions (
 message_id text PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 actor_id uuid NOT NULL REFERENCES users(id),
 kind text NOT NULL,
 state text NOT NULL CHECK(state IN('accepted','rejected')),
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX product_visual_actions_history ON product_visual_method_actions(invocation_id,recorded_at,message_id);
CREATE TABLE product_visual_method_backgrounds (
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 item_id uuid NOT NULL,
 generation integer NOT NULL CHECK(generation>0),
 operation_id text NOT NULL UNIQUE,
 run_id text UNIQUE REFERENCES runtime_runs(id),
 state text NOT NULL CHECK(state IN('planned','queued','running','waiting_external','succeeded','failed','cancelled','rejected')),
 request jsonb NOT NULL,
 candidate jsonb,
 reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(invocation_id,item_id,generation)
);
CREATE TABLE product_visual_method_designs (
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 output_size text NOT NULL CHECK(output_size IN('square','portrait','landscape')),
 design_id uuid NOT NULL UNIQUE REFERENCES creative_entities(id),
 product_layer_id uuid NOT NULL,
 background_layer_id uuid NOT NULL,
 composed_background jsonb NOT NULL,
 command_id uuid NOT NULL REFERENCES commands(id),
 PRIMARY KEY(invocation_id,output_size)
);
CREATE TABLE product_visual_method_renders (
 render_id text PRIMARY KEY REFERENCES product_visual_render_bindings(plan_id),
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 output_size text NOT NULL CHECK(output_size IN('square','portrait','landscape')),
 request jsonb NOT NULL,
 output jsonb,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE product_visual_method_reviews (
 review_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 render_id text NOT NULL REFERENCES product_visual_method_renders(render_id),
 actor_id uuid NOT NULL REFERENCES users(id),
 review jsonb NOT NULL,
 review_hash text NOT NULL CHECK(review_hash ~ '^[0-9a-f]{64}$'),
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE product_visual_method_packages (
 package_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 name text NOT NULL,
 version text NOT NULL,
 prepared_snapshot jsonb NOT NULL,
 manifest jsonb NOT NULL,
 manifest_hash text NOT NULL CHECK(manifest_hash ~ '^[0-9a-f]{64}$'),
 asset_id uuid REFERENCES assets(id),
 asset_sha256 text CHECK(asset_sha256 ~ '^[0-9a-f]{64}$'),
 asset_bytes bigint CHECK(asset_bytes>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 registered_at timestamptz,
 UNIQUE(invocation_id,version),
 CHECK((asset_id IS NULL AND asset_sha256 IS NULL AND asset_bytes IS NULL AND registered_at IS NULL) OR (asset_id IS NOT NULL AND asset_sha256 IS NOT NULL AND asset_bytes IS NOT NULL AND registered_at IS NOT NULL))
);

CREATE TABLE product_visual_method_run_admissions (
 run_id text PRIMARY KEY,
 message_id text NOT NULL UNIQUE REFERENCES product_visual_method_actions(message_id),
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 state text NOT NULL CHECK(state IN('accepted','rejected'))
);

-- The immutable original command is reserved before the existing command
-- transaction runs. GET never executes a received operation.
CREATE TABLE product_visual_method_commands (
 message_id text PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 actor_id uuid NOT NULL REFERENCES users(id),
 command_id uuid NOT NULL UNIQUE,
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 state text NOT NULL CHECK(state IN('received','applied','rejected')),
 receipt jsonb NOT NULL,
 received_at timestamptz NOT NULL,
 applied_at timestamptz,
 CHECK((state='applied')=(applied_at IS NOT NULL))
);

CREATE TABLE product_visual_method_package_operations (
 message_id text PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES product_visual_method_invocations(invocation_id),
 actor_id uuid NOT NULL REFERENCES users(id),
 command_id uuid NOT NULL UNIQUE,
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 state text NOT NULL CHECK(state IN('received','applied','rejected')),
 receipt jsonb NOT NULL,
 prepared jsonb NOT NULL,
 command jsonb NOT NULL,
 received_at timestamptz NOT NULL,
 applied_at timestamptz,
 CHECK((state='applied')=(applied_at IS NOT NULL))
);
