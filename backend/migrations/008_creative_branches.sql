ALTER TABLE branches ADD COLUMN board_id uuid;
ALTER TABLE branches ADD COLUMN timeline_id uuid;
ALTER TABLE branches ADD COLUMN base_branch_id uuid REFERENCES branches;
ALTER TABLE branches ADD COLUMN base_head_revision bigint;
ALTER TABLE branches ADD COLUMN base_snapshot jsonb NOT NULL DEFAULT '{}';
UPDATE branches b SET board_id=p.board_id,timeline_id=p.timeline_id,revision=p.revision FROM projects p WHERE b.project_id=p.id;
ALTER TABLE branches ALTER COLUMN board_id SET NOT NULL;
ALTER TABLE branches ALTER COLUMN timeline_id SET NOT NULL;
CREATE TABLE branch_identities (
 branch_id uuid NOT NULL REFERENCES branches,
 project_id uuid NOT NULL REFERENCES projects,
 resource_type text NOT NULL,
 logical_id uuid NOT NULL,
 resource_id uuid NOT NULL,
 PRIMARY KEY(branch_id,resource_type,logical_id),
 UNIQUE(resource_id)
);
INSERT INTO branch_identities(branch_id,project_id,resource_type,logical_id,resource_id)
 SELECT branch_id,project_id,'entity',id,id FROM creative_entities UNION ALL
 SELECT branch_id,project_id,'board',id,id FROM boards UNION ALL
 SELECT branch_id,project_id,'boardItem',id,id FROM board_items UNION ALL
 SELECT branch_id,project_id,'relation',id,id FROM relations UNION ALL
 SELECT branch_id,project_id,'brief',id,id FROM briefs UNION ALL
 SELECT branch_id,project_id,'take',id,id FROM takes UNION ALL
 SELECT branch_id,project_id,'timeline',id,id FROM timelines UNION ALL
 SELECT branch_id,project_id,'track',id,id FROM tracks UNION ALL
 SELECT branch_id,project_id,'clip',id,id FROM clips UNION ALL
 SELECT branch_id,project_id,'caption',id,id FROM captions UNION ALL
 SELECT branch_id,project_id,'constraint',id,id FROM constraints;
