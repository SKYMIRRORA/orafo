CREATE TABLE upload_sessions (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 user_id uuid NOT NULL REFERENCES users,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 entity_id uuid,
 name text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('image','audio','video','text')),
 mime_type text NOT NULL,
 size bigint NOT NULL CHECK(size > 0),
 sha256 text NOT NULL CHECK(length(sha256)=64),
 chunk_size bigint NOT NULL CHECK(chunk_size > 0),
 state text NOT NULL DEFAULT 'uploading' CHECK(state IN ('uploading','checking','completed','failed','cancelled','expired')),
 error_code text NOT NULL DEFAULT '',
 error_message text NOT NULL DEFAULT '',
 result jsonb,
 expires_at timestamptz NOT NULL,
 cleaned_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX upload_sessions_owner ON upload_sessions(workspace_id,user_id,project_id,branch_id,created_at DESC);
CREATE INDEX upload_sessions_cleanup ON upload_sessions(expires_at) WHERE cleaned_at IS NULL;
CREATE TABLE upload_chunks (
 upload_id uuid NOT NULL REFERENCES upload_sessions ON DELETE CASCADE,
 part integer NOT NULL CHECK(part>=0),
 sha256 text NOT NULL CHECK(length(sha256)=64),
 size bigint NOT NULL CHECK(size>0),
 storage_key text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(upload_id,part)
);
