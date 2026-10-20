-- Explicit project method selection; never infer enabled permission from a
-- published version or a pre-existing Run. Existing runtime records are untouched.
CREATE TABLE runtime_method_boundary (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 enforced_after timestamptz NOT NULL DEFAULT clock_timestamp()
);
INSERT INTO runtime_method_boundary(singleton) VALUES(true);
CREATE TABLE runtime_skill_installs (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 source_namespace text NOT NULL CHECK(source_namespace IN ('builtin','project')),
 skill_id text NOT NULL,
 selected_version text NOT NULL,
 status text NOT NULL CHECK(status IN ('disabled','enabled','removed')),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 dependency_lock_id text NOT NULL DEFAULT '',
 created_by text NOT NULL,
 updated_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(workspace_id,project_id,source_namespace,skill_id)
);
CREATE INDEX runtime_skill_installs_scope ON runtime_skill_installs(workspace_id,project_id,updated_at DESC);
CREATE TABLE runtime_method_dependency_locks (
 id text PRIMARY KEY,
 install_id text NOT NULL REFERENCES runtime_skill_installs(id),
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 digest text NOT NULL,
 payload jsonb NOT NULL CHECK(octet_length(payload::text)<=262144),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_method_locks_scope ON runtime_method_dependency_locks(workspace_id,project_id,install_id);
CREATE TABLE runtime_method_commands (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 actor_id text NOT NULL,
 install_id text NOT NULL,
 kind text NOT NULL,
 payload_hash text NOT NULL,
 result jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_method_commands_scope ON runtime_method_commands(workspace_id,project_id,created_at DESC);
CREATE TABLE runtime_method_run_bindings (
 run_id text PRIMARY KEY REFERENCES runtime_runs(id),
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 actor_id text NOT NULL,
 install_id text NOT NULL REFERENCES runtime_skill_installs(id),
 install_revision bigint NOT NULL,
 dependency_lock_id text NOT NULL REFERENCES runtime_method_dependency_locks(id),
 skill_ref text NOT NULL,
 binding_kind text NOT NULL CHECK(binding_kind IN ('new_run','legacy_confirmation')),
 command_id text,
 payload jsonb NOT NULL CHECK(octet_length(payload::text)<=262144),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_method_bindings_scope ON runtime_method_run_bindings(workspace_id,project_id,install_id,created_at DESC);
-- These are append-only source snapshots. Removal is an install tombstone, not
-- deletion of the dependency evidence or rebinding an accepted original Run.
CREATE FUNCTION runtime_method_snapshot_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'method dependency and original Run bindings are immutable' USING ERRCODE='23000';
END;
$$;
CREATE TRIGGER runtime_method_lock_immutable BEFORE UPDATE OR DELETE ON runtime_method_dependency_locks FOR EACH ROW EXECUTE FUNCTION runtime_method_snapshot_immutable();
CREATE TRIGGER runtime_method_binding_immutable BEFORE UPDATE OR DELETE ON runtime_method_run_bindings FOR EACH ROW EXECUTE FUNCTION runtime_method_snapshot_immutable();
