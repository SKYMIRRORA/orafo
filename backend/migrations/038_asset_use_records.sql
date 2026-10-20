CREATE TABLE asset_use_records (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), asset_id uuid NOT NULL UNIQUE REFERENCES assets(id),
 sha256 text NOT NULL, size bigint NOT NULL CHECK(size>0), revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 body jsonb NOT NULL DEFAULT '{"schemaVersion":1,"sourceName":"","sourceUrl":"","creator":"","sourceNotes":"","proofs":[],"purposes":{"mode":"unspecified","values":[]},"commercialUse":"unspecified","originalDistribution":"unspecified","validFrom":"","expiry":{"mode":"unspecified","at":""},"timeZone":"","restrictionsText":""}',
 values_digest text NOT NULL DEFAULT '', registered_by uuid REFERENCES users(id), registered_at timestamptz,
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(), valid_from_utc text NOT NULL DEFAULT '', expires_at_utc text NOT NULL DEFAULT '',
 source_audit jsonb NOT NULL DEFAULT '[]', imported_pending boolean NOT NULL DEFAULT false,
 CHECK(jsonb_typeof(body)='object'), CHECK(jsonb_typeof(source_audit)='array'),
 CHECK((registered_by IS NULL)=(registered_at IS NULL))
);
CREATE INDEX asset_use_records_project ON asset_use_records(project_id,asset_id);
INSERT INTO asset_use_records(workspace_id,project_id,asset_id,sha256,size) SELECT workspace_id,project_id,id,sha256,size FROM assets;
CREATE FUNCTION initialize_asset_use_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM projects p WHERE p.id=NEW.project_id AND p.workspace_id=NEW.workspace_id) THEN
  RAISE EXCEPTION 'asset scope does not match project' USING ERRCODE='23514';
 END IF;
 INSERT INTO asset_use_records(workspace_id,project_id,asset_id,sha256,size)
 VALUES(NEW.workspace_id,NEW.project_id,NEW.id,NEW.sha256,NEW.size);
 RETURN NEW;
END;
$$;
CREATE TRIGGER assets_initialize_use_record AFTER INSERT ON assets FOR EACH ROW EXECUTE FUNCTION initialize_asset_use_record();
CREATE TABLE asset_use_record_events (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects(id),
 record_id uuid NOT NULL REFERENCES asset_use_records(id), revision bigint NOT NULL,
 command_id uuid NOT NULL REFERENCES commands(id) DEFERRABLE INITIALLY DEFERRED,
 actor_id uuid NOT NULL REFERENCES users(id), reason text NOT NULL, record jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), UNIQUE(record_id,revision)
);
CREATE INDEX asset_use_record_events_history ON asset_use_record_events(record_id,revision DESC);
ALTER TABLE delivery_drafts ADD COLUMN use_context jsonb NOT NULL DEFAULT '{"purpose":"unspecified","commercial":"unspecified"}';
ALTER TABLE delivery_revisions ADD COLUMN use_context jsonb NOT NULL DEFAULT '{"purpose":"unspecified","commercial":"unspecified"}';
ALTER TABLE delivery_revisions ADD COLUMN use_dependencies jsonb;
ALTER TABLE delivery_revisions ADD COLUMN use_check jsonb;
CREATE TABLE delivery_use_decisions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL REFERENCES branches(id),
 delivery_revision_id uuid NOT NULL REFERENCES delivery_revisions(id), kind text NOT NULL CHECK(kind IN ('manual_review','exception','revoke')),
 actor_id uuid NOT NULL REFERENCES users(id), command_id uuid NOT NULL, previous_id uuid REFERENCES delivery_use_decisions(id),
 decision jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(), revision bigint NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX delivery_use_decision_revoke ON delivery_use_decisions(previous_id) WHERE kind='revoke';
CREATE INDEX delivery_use_decision_history ON delivery_use_decisions(delivery_revision_id,created_at,id);
