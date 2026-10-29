-- Human declarations about fixed media bytes and one exact Timeline usage.
-- No media, generated prose, Run or automatic adoption is stored here.
CREATE TABLE media_candidate_reviews (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 reviewer_id uuid NOT NULL REFERENCES users,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 document jsonb NOT NULL CHECK(jsonb_typeof(document)='object'),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX media_candidate_reviews_scope ON media_candidate_reviews(workspace_id,project_id,branch_id,id);
