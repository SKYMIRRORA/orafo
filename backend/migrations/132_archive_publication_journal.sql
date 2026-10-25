-- Object publication and graph commit are separate effects. Never expire a hold
-- merely because a process, HTTP request, or object-store acknowledgement died.
CREATE TABLE archive_import_operations (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 operation_key text NOT NULL CHECK(length(operation_key) BETWEEN 1 AND 300),
 request_hash text NOT NULL,
 manifest_hash text NOT NULL,
 archive_sha256 text NOT NULL,
 name text NOT NULL,
 project_id uuid NOT NULL,
 state text NOT NULL CHECK(state IN ('reserved','publishing','awaiting_reconciliation','not_published','committed')),
 reserved_bytes bigint NOT NULL CHECK(reserved_bytes>=0),
 last_error text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(workspace_id,actor_id,operation_key)
);
CREATE INDEX archive_import_pending ON archive_import_operations(workspace_id,updated_at) WHERE reserved_bytes>0;
CREATE TABLE archive_import_objects (
 operation_id uuid NOT NULL REFERENCES archive_import_operations(id),
 source_asset_id uuid NOT NULL,
 sha256 text NOT NULL,
 storage_key text NOT NULL,
 size bigint NOT NULL CHECK(size>0),
 state text NOT NULL DEFAULT 'planned' CHECK(state IN ('planned','publishing','published')),
 observed_existing boolean NOT NULL DEFAULT false,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(operation_id,source_asset_id)
);
