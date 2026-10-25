CREATE TABLE asset_reuse_receipts (
 workspace_id uuid NOT NULL REFERENCES workspaces,
 actor_id uuid NOT NULL REFERENCES users,
 request_id uuid NOT NULL,
 source_asset_id uuid NOT NULL REFERENCES assets,
 source_project_id uuid NOT NULL REFERENCES projects,
 target_project_id uuid NOT NULL REFERENCES projects,
 target_branch_id uuid NOT NULL REFERENCES branches,
 asset_id uuid NOT NULL REFERENCES assets,
 take_id uuid NOT NULL REFERENCES takes,
 entity_id uuid NOT NULL REFERENCES creative_entities,
 command_id uuid NOT NULL UNIQUE REFERENCES commands,
 registered_bytes bigint NOT NULL CHECK(registered_bytes>0),
 source_use_record_id uuid NOT NULL REFERENCES asset_use_records(id),
 source_use_revision bigint NOT NULL CHECK(source_use_revision>0),
 source_use_digest text NOT NULL,
 source_use_record jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,actor_id,request_id)
);
CREATE INDEX asset_reuse_source ON asset_reuse_receipts(source_asset_id);
