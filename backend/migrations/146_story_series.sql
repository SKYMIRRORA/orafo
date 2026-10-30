-- Private editorial relationships only. Canonical prose and execution remain in
-- their original ScriptDocument / Run systems.
CREATE TABLE story_series (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 owner_actor_id uuid NOT NULL REFERENCES users,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 document jsonb NOT NULL CHECK(jsonb_typeof(document)='object'),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX story_series_owner_scope ON story_series(workspace_id,project_id,branch_id,owner_actor_id,id);
