-- Fixed, network-free inspection. Reports are Run resources, never Takes.
CREATE TABLE sandbox_source_generations (
 asset_id uuid PRIMARY KEY, generation bigint NOT NULL DEFAULT 1 CHECK(generation>0), deleted boolean NOT NULL DEFAULT false
);
INSERT INTO sandbox_source_generations(asset_id) SELECT id FROM assets;
CREATE FUNCTION sandbox_asset_generation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  INSERT INTO sandbox_source_generations(asset_id,generation,deleted) VALUES(OLD.id,1,true)
   ON CONFLICT(asset_id) DO UPDATE SET generation=sandbox_source_generations.generation+1,deleted=true;
  RETURN OLD;
 END IF;
 INSERT INTO sandbox_source_generations(asset_id) VALUES(NEW.id)
  ON CONFLICT(asset_id) DO UPDATE SET generation=sandbox_source_generations.generation+1,deleted=false;
 RETURN NEW;
END; $$;
CREATE TRIGGER sandbox_assets_generation AFTER INSERT OR UPDATE OR DELETE ON assets FOR EACH ROW EXECUTE FUNCTION sandbox_asset_generation();
CREATE FUNCTION sandbox_use_generation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE sandbox_source_generations SET generation=generation+1 WHERE asset_id=NEW.asset_id;
 RETURN NEW;
END; $$;
CREATE TRIGGER sandbox_use_generation AFTER UPDATE ON asset_use_records FOR EACH ROW EXECUTE FUNCTION sandbox_use_generation();
CREATE TABLE sandbox_inspections (
 run_id text PRIMARY KEY REFERENCES runtime_runs(id), operation_id text NOT NULL UNIQUE,
 request_hash text NOT NULL, exec_hash text NOT NULL DEFAULT '', request jsonb NOT NULL, manifest jsonb NOT NULL,
 state text NOT NULL DEFAULT 'prepared' CHECK(state IN('prepared','committed','running','unknown','stopping','succeeded','failed','cancelled','quarantined')),
 dispatch_count integer NOT NULL DEFAULT 0 CHECK(dispatch_count BETWEEN 0 AND 1),
 profile_digest text NOT NULL DEFAULT '', error_code text NOT NULL DEFAULT '',
 parent_run_id text REFERENCES runtime_runs(id), tool_call_id text,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(parent_run_id,tool_call_id)
);
CREATE TABLE sandbox_source_pins (
 run_id text NOT NULL REFERENCES sandbox_inspections(run_id), asset_id uuid NOT NULL,
 source_generation bigint NOT NULL, sha256 text NOT NULL, size bigint NOT NULL,
 use_revision bigint NOT NULL, PRIMARY KEY(run_id,asset_id)
);
CREATE TABLE sandbox_artifacts (
 run_id text NOT NULL REFERENCES sandbox_inspections(run_id), output_slot text NOT NULL CHECK(output_slot IN('report','contact-sheet')),
 sha256 text NOT NULL, media_type text NOT NULL, size bigint NOT NULL, data bytea NOT NULL,
 verification jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(run_id,output_slot), CHECK(octet_length(data)=size AND size>0 AND size<=16777216)
);
-- Every report is a derived copy. Pins and artifacts are committed together
-- under the same locked source generations; source mutation blocks new reads.
CREATE TABLE sandbox_artifact_sources (
 run_id text NOT NULL, output_slot text NOT NULL, asset_id uuid NOT NULL, source_generation bigint NOT NULL,
 PRIMARY KEY(run_id,output_slot,asset_id),
 FOREIGN KEY(run_id,output_slot) REFERENCES sandbox_artifacts(run_id,output_slot)
);
