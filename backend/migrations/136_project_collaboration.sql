-- R-1025-03 follows the upstream 135 runtime image-batch migration.
-- Existing rounds retain their original whole-project meaning. Assignment
-- reviews reuse the same decisions but are excluded from project/delivery facts.
ALTER TABLE review_rounds ADD COLUMN purpose text NOT NULL DEFAULT 'project'
 CHECK (purpose IN ('project','assignment'));
ALTER TABLE review_rounds ADD COLUMN scope jsonb NOT NULL DEFAULT '{}';
CREATE INDEX review_project_purpose ON review_rounds(project_id,branch_id,purpose,reviewed_revision DESC);
CREATE TABLE project_team_items (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 cycle bigint NOT NULL CHECK(cycle>0), revision bigint NOT NULL DEFAULT 1, allocation_revision bigint NOT NULL DEFAULT 1,
 title text NOT NULL, goal text NOT NULL DEFAULT '', created_by uuid NOT NULL REFERENCES users,
 assignee_id uuid NOT NULL REFERENCES users, reviewer_ids jsonb NOT NULL,
 targets jsonb NOT NULL, protected jsonb NOT NULL DEFAULT '[]', depends_on jsonb NOT NULL DEFAULT '[]',
 due_date text NOT NULL DEFAULT '', completion text NOT NULL CHECK(completion IN ('reviewed','used')),
 acceptance text NOT NULL DEFAULT 'pending' CHECK(acceptance IN ('pending','accepted','declined')),
 cancelled boolean NOT NULL DEFAULT false, latest_submission_id uuid,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX project_team_scope ON project_team_items(project_id,branch_id,created_at DESC,id);
CREATE TABLE project_team_submissions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 item_id uuid NOT NULL REFERENCES project_team_items, assignment_revision bigint NOT NULL,
 submitted_by uuid NOT NULL REFERENCES users, refs jsonb NOT NULL, use_basis jsonb NOT NULL DEFAULT '{}', note text NOT NULL DEFAULT '',
 round_id uuid NOT NULL UNIQUE REFERENCES review_rounds, revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE project_team_execution_bindings (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 item_id uuid NOT NULL REFERENCES project_team_items, assignment_revision bigint NOT NULL,
 actor_id uuid NOT NULL REFERENCES users, plan_id text NOT NULL, task_id text NOT NULL,
 generation integer NOT NULL CHECK(generation>0), revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(item_id,task_id,generation)
);
