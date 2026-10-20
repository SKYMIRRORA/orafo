-- SUPERSEDED 2026-09-16: approved aggregate JSON implementation is backend/migrations/023_script_coverage.sql.
-- This original normalized-table proposal is retained for design history only.
-- REVIEW DRAFT ONLY. Not loaded by the migration runner; no application mutation.
-- Intended successor: 023_structured_scripts.sql, after independent design approval.
-- Preserve legacy creative_entities.content/properties; no backfill or auto parsing here.

CREATE TABLE script_documents (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  project_id uuid NOT NULL REFERENCES projects,
  branch_id uuid NOT NULL REFERENCES branches,
  entity_id uuid NOT NULL REFERENCES creative_entities,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (branch_id, entity_id)
);

CREATE TABLE script_sources (
  id uuid PRIMARY KEY,
  document_id uuid NOT NULL REFERENCES script_documents,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  source_entity_revision bigint,
  format text NOT NULL CHECK (format IN ('legacy','text','fountain')),
  original_text text NOT NULL,
  original_rich_text jsonb,
  original_bytes bytea,
  sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE script_scenes (
  id uuid PRIMARY KEY,
  document_id uuid NOT NULL REFERENCES script_documents,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  heading_block_id uuid NOT NULL,
  label text NOT NULL DEFAULT '',
  location_entity_id uuid,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  deleted boolean NOT NULL DEFAULT false
);

CREATE TABLE script_blocks (
  id uuid PRIMARY KEY,
  document_id uuid NOT NULL REFERENCES script_documents,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  scene_id uuid REFERENCES script_scenes DEFERRABLE INITIALLY DEFERRED,
  kind text NOT NULL CHECK (kind IN ('scene','action','character','dialogue','parenthetical','transition','raw')),
  text text NOT NULL,
  ordinal bigint NOT NULL,
  speaker_entity_id uuid,
  cue_block_id uuid REFERENCES script_blocks DEFERRABLE INITIALLY DEFERRED,
  source_anchor jsonb NOT NULL DEFAULT '{}',
  lineage jsonb NOT NULL DEFAULT '[]',
  content_revision bigint NOT NULL DEFAULT 1 CHECK (content_revision > 0),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  deleted boolean NOT NULL DEFAULT false
);
ALTER TABLE script_scenes ADD CONSTRAINT script_scene_heading
  FOREIGN KEY (heading_block_id) REFERENCES script_blocks DEFERRABLE INITIALLY DEFERRED;
CREATE UNIQUE INDEX script_block_order ON script_blocks(document_id, ordinal) WHERE NOT deleted;

CREATE TABLE script_revisions (
  id uuid PRIMARY KEY,
  document_id uuid NOT NULL REFERENCES script_documents,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  script_revision bigint NOT NULL CHECK (script_revision > 0),
  snapshot jsonb NOT NULL,
  source text NOT NULL,
  command_id uuid NOT NULL REFERENCES commands DEFERRABLE INITIALLY DEFERRED,
  actor_id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (document_id, script_revision)
);

CREATE TABLE coverage_requirements (
  id uuid PRIMARY KEY,
  document_id uuid NOT NULL REFERENCES script_documents,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  scene_id uuid REFERENCES script_scenes,
  kind text NOT NULL CHECK (kind IN ('action','information','emotion','dialogue','turn','space','sound')),
  text text NOT NULL,
  source_anchors jsonb NOT NULL,
  origin text NOT NULL CHECK (origin IN ('manual','proposed')),
  disposition text NOT NULL DEFAULT 'active' CHECK (disposition IN ('active','intentionally_omitted','retired')),
  reason text NOT NULL DEFAULT '',
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0)
);

CREATE TABLE coverage_links (
  id uuid PRIMARY KEY,
  requirement_id uuid NOT NULL REFERENCES coverage_requirements,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  -- Evidence identity intentionally survives target deletion. Resolve auth/scope on every write/read.
  target_entity_id uuid NOT NULL,
  target_snapshot jsonb NOT NULL,
  take_id uuid,
  asset_sha256 text,
  usage_id uuid,
  source_range jsonb,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  removed boolean NOT NULL DEFAULT false
);

CREATE TABLE coverage_confirmations (
  id uuid PRIMARY KEY,
  requirement_id uuid NOT NULL REFERENCES coverage_requirements,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  requirement_revision bigint NOT NULL,
  evidence_snapshot jsonb NOT NULL,
  confirmed_by uuid NOT NULL,
  reason text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE script_proposals (
  id uuid PRIMARY KEY,
  document_id uuid NOT NULL REFERENCES script_documents,
  workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('import','shots')),
  base_script_revision bigint NOT NULL,
  source_snapshot jsonb NOT NULL,
  operations jsonb NOT NULL,
  decisions jsonb NOT NULL DEFAULT '{}',
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','applied','dismissed')),
  applied_command_id uuid REFERENCES commands DEFERRABLE INITIALLY DEFERRED,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX script_document_scope ON script_documents(project_id,branch_id);
CREATE INDEX script_source_document ON script_sources(document_id);
CREATE INDEX script_scene_document ON script_scenes(document_id) WHERE NOT deleted;
CREATE INDEX script_block_scene ON script_blocks(document_id,scene_id) WHERE NOT deleted;
CREATE INDEX coverage_requirement_scope ON coverage_requirements(document_id,scene_id);
CREATE INDEX coverage_target ON coverage_links(branch_id,target_entity_id) WHERE NOT removed;
CREATE INDEX coverage_confirmation_requirement ON coverage_confirmations(requirement_id,created_at DESC);

-- Before implementation: validate all referenced scopes; immutable source/revision/confirmation writes;
-- enforce draft size/depth limits in Go; check same-doc cue/scene links; reconcile ordinal reorder atomically;
-- append semantic history and guarded undo; add fork/archive/import/merge remapping before full acceptance.
