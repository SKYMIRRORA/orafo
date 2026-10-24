-- Private node transcripts are independent of the bounded project projection.
-- In particular target deletion must not cascade into an accepted transcript.
CREATE TABLE node_conversations (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, actor_id uuid NOT NULL,
 project_id uuid NOT NULL, branch_id uuid NOT NULL, target_object_id uuid NOT NULL,
 target_title text NOT NULL, target_kind text NOT NULL, title text NOT NULL DEFAULT '',
 coverage text NOT NULL DEFAULT 'complete' CHECK(coverage IN ('complete','legacy_partial')),
 head_order bigint NOT NULL DEFAULT 0 CHECK(head_order>=0), revision bigint NOT NULL DEFAULT 1,
 import_key text, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(workspace_id,actor_id,import_key)
);
CREATE INDEX node_conversations_scope ON node_conversations(workspace_id,actor_id,project_id,branch_id,updated_at DESC,id);
CREATE TABLE node_conversation_turns (
 id uuid PRIMARY KEY, conversation_id uuid NOT NULL REFERENCES node_conversations(id),
 history_order bigint NOT NULL CHECK(history_order>0), kind text NOT NULL CHECK(kind IN ('run','client_notice','legacy')),
 instruction text NOT NULL, instruction_source text NOT NULL DEFAULT 'submitted' CHECK(instruction_source IN ('submitted','run_prompt','legacy')),
 creative_mode text NOT NULL DEFAULT '', section text NOT NULL DEFAULT '', task text NOT NULL DEFAULT '',
 run_id text UNIQUE REFERENCES runtime_runs(id), notice jsonb, legacy jsonb, finished boolean NOT NULL DEFAULT false,
 request_digest text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(conversation_id,history_order)
);
CREATE INDEX node_conversation_turns_order ON node_conversation_turns(conversation_id,history_order DESC) INCLUDE(id);
CREATE INDEX node_conversation_unfinished ON node_conversation_turns(conversation_id,history_order) WHERE NOT finished;
CREATE FUNCTION node_conversation_finish_run() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Interrupted work can resume under the SAME Run and stays unfinished.
 IF NEW.state IN ('succeeded','failed','cancelled') THEN
  UPDATE node_conversation_turns SET finished=true WHERE run_id=NEW.id AND NOT finished;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER node_conversation_finish_run AFTER UPDATE OF state ON runtime_runs FOR EACH ROW EXECUTE FUNCTION node_conversation_finish_run();
CREATE FUNCTION node_conversation_turn_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (to_jsonb(NEW)-'finished') IS DISTINCT FROM (to_jsonb(OLD)-'finished') OR (OLD.finished AND NOT NEW.finished) THEN
  RAISE EXCEPTION 'node conversation accepted content and order are immutable';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER node_conversation_turn_immutable BEFORE UPDATE ON node_conversation_turns FOR EACH ROW EXECUTE FUNCTION node_conversation_turn_immutable();
CREATE TABLE node_conversation_scope_versions (
 workspace_id uuid NOT NULL, actor_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1, PRIMARY KEY(workspace_id,actor_id,project_id,branch_id)
);
CREATE FUNCTION node_conversation_bump_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO node_conversation_scope_versions(workspace_id,actor_id,project_id,branch_id)
 VALUES(NEW.workspace_id,NEW.actor_id,NEW.project_id,NEW.branch_id)
 ON CONFLICT(workspace_id,actor_id,project_id,branch_id) DO UPDATE SET revision=node_conversation_scope_versions.revision+1;
 RETURN NEW;
END $$;
CREATE TRIGGER node_conversation_version AFTER INSERT OR UPDATE ON node_conversations FOR EACH ROW EXECUTE FUNCTION node_conversation_bump_version();
CREATE TABLE node_conversation_snapshots (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, actor_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
 target_id text NOT NULL DEFAULT '', kind text NOT NULL CHECK(kind IN ('list','turns')), conversation_id text NOT NULL DEFAULT '',
 owner_version bigint NOT NULL DEFAULT 0, head_order bigint NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL DEFAULT now()+interval '15 minutes'
);
CREATE INDEX node_conversation_snapshots_reuse ON node_conversation_snapshots(workspace_id,actor_id,project_id,branch_id,kind,conversation_id,target_id,created_at DESC);
CREATE TABLE node_conversation_snapshot_items (
 snapshot_id uuid NOT NULL REFERENCES node_conversation_snapshots(id) ON DELETE CASCADE,
 ordinal bigint NOT NULL, source_id uuid NOT NULL, source_revision bigint NOT NULL,
 PRIMARY KEY(snapshot_id,ordinal)
);
CREATE TABLE node_conversation_cursors (
 token uuid PRIMARY KEY, snapshot_id uuid NOT NULL REFERENCES node_conversation_snapshots(id) ON DELETE CASCADE,
 position bigint NOT NULL, UNIQUE(snapshot_id,position)
);
