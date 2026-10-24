-- Server-established episode identity and exact original-asset grants. Neither
-- table is imported, cloned or writable through entity properties/provenance.
CREATE TABLE novel_episode_links (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 parent_project_id uuid NOT NULL REFERENCES projects,
 parent_branch_id uuid NOT NULL REFERENCES branches,
 parent_script_id uuid NOT NULL,
 child_script_id uuid NOT NULL,
 document_id uuid NOT NULL,
 handoff_note_id uuid NOT NULL,
 handoff_note_revision bigint NOT NULL CHECK(handoff_note_revision>0),
 episode_number integer NOT NULL CHECK(episode_number BETWEEN 1 AND 100),
 source_hash text NOT NULL CHECK(source_hash ~ '^[a-f0-9]{64}$'),
 outline_hash text NOT NULL CHECK(outline_hash ~ '^[a-f0-9]{64}$'),
 body_hash text NOT NULL CHECK(body_hash ~ '^[a-f0-9]{64}$'),
 creation_command_id uuid NOT NULL REFERENCES commands,
 initialize_command_id uuid NOT NULL REFERENCES commands,
 command_id uuid NOT NULL REFERENCES commands DEFERRABLE INITIALLY DEFERRED,
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(project_id<>parent_project_id),
 UNIQUE(project_id,branch_id),
 UNIQUE(parent_project_id,parent_branch_id,parent_script_id,handoff_note_id)
);
CREATE TABLE project_asset_references (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 entity_id uuid NOT NULL,
 take_id uuid NOT NULL UNIQUE REFERENCES takes,
 asset_id uuid NOT NULL REFERENCES assets,
 link_id uuid NOT NULL REFERENCES novel_episode_links,
 link_revision bigint NOT NULL CHECK(link_revision>0),
 source_project_id uuid NOT NULL REFERENCES projects,
 source_branch_id uuid NOT NULL REFERENCES branches,
 source_script_id uuid NOT NULL,
 source_entity_id uuid NOT NULL,
 source_entity_revision bigint NOT NULL CHECK(source_entity_revision>0),
 source_take_id uuid NOT NULL,
 source_take_revision bigint NOT NULL CHECK(source_take_revision>0),
 source_take_status text NOT NULL CHECK(source_take_status IN ('candidate','accepted')),
 sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'),
 source_digest text NOT NULL CHECK(source_digest ~ '^[a-f0-9]{64}$'),
 basis_revisions jsonb NOT NULL CHECK(jsonb_typeof(basis_revisions)='object'),
 command_id uuid NOT NULL REFERENCES commands DEFERRABLE INITIALLY DEFERRED,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision=1),
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(project_id<>source_project_id)
);
CREATE INDEX project_asset_references_source ON project_asset_references(source_project_id,asset_id);
CREATE INDEX project_asset_references_target ON project_asset_references(project_id,branch_id,entity_id);

ALTER TABLE commands DROP CONSTRAINT commands_complete_request;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (
  (type IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply','take.clear','reference.bind','reference.update','reference.delete','board.item.delete','take.reuse','novel.episode.link','novel.episode.prop.reuse') OR
   (type='entity.create' AND payload->>'type'='product' AND
    COALESCE(payload->>'id','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    command_request_json::jsonb->>'type'='entity.create' AND command_request_json::jsonb#>>'{payload,type}'='product' AND command_request_json::jsonb#>>'{payload,id}'=payload->>'id') IS TRUE OR
   (prop_receipt AND type IN ('entity.create','entity.update') AND COALESCE(payload->>'id','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND (type='entity.update' OR payload->>'type'='prop')) IS TRUE)
  AND jsonb_typeof(command_request_json::jsonb)='object' AND NOT(command_request_json::jsonb ? 'editLeases')
 )
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT admissions_complete_request;
ALTER TABLE text_revision_admissions ADD CONSTRAINT admissions_complete_request CHECK (
 request_json IS NULL OR (
  (request->>'type' IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply','take.clear','reference.bind','reference.update','reference.delete','board.item.delete','take.reuse','novel.episode.link','novel.episode.prop.reuse') OR
   (request->>'type'='entity.create' AND request#>>'{payload,type}'='product' AND COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND request_json::jsonb->>'type'='entity.create' AND request_json::jsonb#>>'{payload,type}'='product' AND request_json::jsonb#>>'{payload,id}'=request#>>'{payload,id}') IS TRUE OR
   (prop_receipt AND request->>'type' IN ('entity.create','entity.update') AND COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND (request->>'type'='entity.update' OR request#>>'{payload,type}'='prop')) IS TRUE)
  AND jsonb_typeof(request_json::jsonb)='object' AND NOT(request_json::jsonb ? 'editLeases')
 )
);
