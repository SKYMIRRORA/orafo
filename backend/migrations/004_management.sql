ALTER TABLE projects ADD COLUMN tags text[] NOT NULL DEFAULT '{}';
ALTER TABLE projects ADD CONSTRAINT projects_status CHECK(status IN ('active','archived'));
ALTER TABLE review_decisions ADD COLUMN branch_id uuid;
UPDATE review_decisions d SET branch_id=r.branch_id FROM review_rounds r WHERE r.id=d.round_id;
ALTER TABLE review_decisions ALTER COLUMN branch_id SET NOT NULL;
ALTER TABLE review_decisions ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE review_decisions ADD COLUMN reviewed_revision bigint NOT NULL DEFAULT 1;
CREATE TABLE reviewer_requirements(id uuid PRIMARY KEY,workspace_id uuid NOT NULL,project_id uuid NOT NULL REFERENCES projects,branch_id uuid NOT NULL,round_id uuid NOT NULL REFERENCES review_rounds,reviewer_id uuid NOT NULL REFERENCES users,required boolean NOT NULL DEFAULT true,revision bigint NOT NULL DEFAULT 1,UNIQUE(round_id,reviewer_id));
CREATE INDEX review_requirements_round ON reviewer_requirements(round_id);
