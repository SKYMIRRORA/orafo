CREATE TABLE asset_metadata (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 asset_id uuid NOT NULL UNIQUE REFERENCES assets, display_name text NOT NULL, tags jsonb NOT NULL DEFAULT '[]', purpose text NOT NULL DEFAULT '',
 field_writes jsonb NOT NULL DEFAULT '{}', revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK(jsonb_typeof(tags)='array'), CHECK(jsonb_typeof(field_writes)='object')
);
CREATE INDEX asset_metadata_project ON asset_metadata(project_id,id);
INSERT INTO asset_metadata(workspace_id,project_id,asset_id,display_name) SELECT workspace_id,project_id,id,name FROM assets;
CREATE TABLE asset_organization_batches (
 command_id uuid PRIMARY KEY REFERENCES commands(id) DEFERRABLE INITIALLY DEFERRED,
 workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 actor_id uuid NOT NULL REFERENCES users, asset_ids jsonb NOT NULL, preview jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX asset_organization_history ON asset_organization_batches(project_id,created_at DESC,command_id DESC);
CREATE TABLE collection_asset_member_versions (
 collection_id uuid NOT NULL REFERENCES creative_collections ON DELETE CASCADE, asset_id uuid NOT NULL,
 generation bigint NOT NULL DEFAULT 1, command_id uuid NOT NULL, present boolean NOT NULL,
 PRIMARY KEY(collection_id,asset_id)
);
CREATE TABLE import_batches (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, user_id uuid NOT NULL REFERENCES users,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches, name text NOT NULL DEFAULT '', manifest_hash text NOT NULL DEFAULT '',
 revision bigint NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX import_batches_owner ON import_batches(workspace_id,user_id,project_id,created_at DESC,id);
CREATE TABLE import_batch_items (
 id uuid PRIMARY KEY, batch_id uuid NOT NULL REFERENCES import_batches, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 ordinal integer NOT NULL DEFAULT 0, relative_path text NOT NULL, name text NOT NULL, size bigint NOT NULL CHECK(size>=0), mime_type text NOT NULL DEFAULT '', kind text NOT NULL DEFAULT '',
 sha256 text NOT NULL DEFAULT '', upload_id uuid, state text NOT NULL DEFAULT 'pending', decision text NOT NULL DEFAULT '', duplicate_asset_id uuid, duplicate_item_id uuid REFERENCES import_batch_items,
 error_code text NOT NULL DEFAULT '', error_message text NOT NULL DEFAULT '', result jsonb,
 revision bigint NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX import_batch_items_batch ON import_batch_items(batch_id,created_at,id);
CREATE INDEX import_batch_items_path ON import_batch_items(batch_id,relative_path);
CREATE INDEX import_batch_items_order ON import_batch_items(batch_id,ordinal,id);
ALTER TABLE upload_sessions ADD COLUMN relative_path text NOT NULL DEFAULT '';
ALTER TABLE upload_sessions ADD COLUMN import_batch_id uuid REFERENCES import_batches;
ALTER TABLE upload_sessions ADD COLUMN import_batch_item_id uuid REFERENCES import_batch_items;
