-- Cache identity and private unsent inputs are independent from project JSON,
-- Runtime dispatch and model context. Restores must rotate data_epoch before
-- opening restored data; clones must also rotate authority_id.
CREATE TABLE cache_authority (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 authority_id uuid NOT NULL DEFAULT gen_random_uuid(),
 data_epoch bigint NOT NULL DEFAULT 1 CHECK(data_epoch > 0)
);
INSERT INTO cache_authority(singleton) VALUES(true);

CREATE TABLE user_drafts (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 data_epoch bigint NOT NULL CHECK(data_epoch > 0),
 scope_key text NOT NULL,
 scope jsonb NOT NULL,
 text text NOT NULL,
 classification text NOT NULL CHECK(classification IN ('user_input','mixed','unknown')),
 source_refs jsonb NOT NULL DEFAULT '[]'::jsonb,
 device_id uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision > 0),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(workspace_id,actor_id,data_epoch,scope_key)
);
CREATE TABLE user_draft_requests (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 request_id uuid NOT NULL,
 data_epoch bigint NOT NULL,
 digest text NOT NULL,
 response jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,actor_id,request_id)
);
