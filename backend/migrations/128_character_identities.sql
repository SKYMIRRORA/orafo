-- Workspace personas reference reviewed immutable image originals; versions and
-- bindings are append-only. Existing assets, reuse quota and Runtime remain authoritative.
CREATE TABLE character_identities (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 name text NOT NULL, revision bigint NOT NULL CHECK(revision>0), latest_version_id uuid NOT NULL,
 created_by uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_identity_versions (
 id uuid PRIMARY KEY, identity_id uuid NOT NULL REFERENCES character_identities DEFERRABLE INITIALLY DEFERRED,
 workspace_id uuid NOT NULL REFERENCES workspaces, version_number bigint NOT NULL CHECK(version_number>0),
 source_project_id uuid NOT NULL REFERENCES projects, source_branch_id uuid NOT NULL REFERENCES branches,
 source_entity_id uuid NOT NULL, source_take_id uuid NOT NULL, source_asset_id uuid NOT NULL REFERENCES assets,
 source_sha256 text NOT NULL CHECK(length(source_sha256)=64), source_size bigint NOT NULL CHECK(source_size>0),
 body jsonb NOT NULL, created_by uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(identity_id,version_number)
);
CREATE TABLE character_identity_save_requests (
 request_id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces, actor_id uuid NOT NULL,
 identity_id uuid NOT NULL REFERENCES character_identities, request_hash text NOT NULL, receipt jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_identity_bindings (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces, actor_id uuid NOT NULL,
 identity_id uuid NOT NULL REFERENCES character_identities, version_id uuid NOT NULL REFERENCES character_identity_versions,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches, target_entity_id uuid NOT NULL,
 binding_number bigint NOT NULL CHECK(binding_number>0), reference_asset_id uuid NOT NULL REFERENCES assets,
 request_hash text NOT NULL, body jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(project_id,branch_id,target_entity_id,binding_number)
);
CREATE INDEX character_identities_workspace ON character_identities(workspace_id,updated_at DESC);
CREATE INDEX character_identity_binding_target ON character_identity_bindings(workspace_id,project_id,branch_id,target_entity_id,binding_number DESC);
CREATE FUNCTION character_identity_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'character identity versions and bindings are immutable'; END $$;
CREATE TRIGGER character_identity_version_immutable BEFORE UPDATE OR DELETE ON character_identity_versions FOR EACH ROW EXECUTE FUNCTION character_identity_immutable();
CREATE TRIGGER character_identity_binding_immutable BEFORE UPDATE OR DELETE ON character_identity_bindings FOR EACH ROW EXECUTE FUNCTION character_identity_immutable();
CREATE TRIGGER character_identity_request_immutable BEFORE UPDATE OR DELETE ON character_identity_save_requests FOR EACH ROW EXECUTE FUNCTION character_identity_immutable();
