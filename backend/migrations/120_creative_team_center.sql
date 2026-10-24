-- Professional configuration is independent of the immutable drama role/schema
-- revision and of Gateway route configuration. GET never seeds these tables.
CREATE TABLE creative_team_documents (
 workspace_id uuid NOT NULL REFERENCES workspaces,
 kind text NOT NULL CHECK(kind IN ('definition','recipe')),
 key text NOT NULL,
 head_revision bigint NOT NULL DEFAULT 0 CHECK(head_revision>=0),
 activation_revision bigint NOT NULL DEFAULT 0 CHECK(activation_revision>=0),
 active_revision bigint,
 enabled boolean NOT NULL DEFAULT false,
 PRIMARY KEY(workspace_id,kind,key),
 CHECK(active_revision IS NULL OR active_revision>0),
 CHECK(NOT enabled OR active_revision IS NOT NULL)
);
CREATE TABLE creative_team_revisions (
 workspace_id uuid NOT NULL,
 kind text NOT NULL,
 key text NOT NULL,
 revision bigint NOT NULL CHECK(revision>0),
 digest text NOT NULL CHECK(digest ~ '^[a-f0-9]{64}$'),
 document jsonb NOT NULL CHECK(jsonb_typeof(document)='object'),
 state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','validated','staged','retired')),
 created_by uuid NOT NULL REFERENCES users,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,kind,key,revision),
 FOREIGN KEY(workspace_id,kind,key) REFERENCES creative_team_documents,
 UNIQUE(workspace_id,kind,key,revision,digest)
);
ALTER TABLE creative_team_documents ADD CONSTRAINT creative_team_active_revision
 FOREIGN KEY(workspace_id,kind,key,active_revision) REFERENCES creative_team_revisions(workspace_id,kind,key,revision) DEFERRABLE INITIALLY DEFERRED;
CREATE FUNCTION creative_team_immutable_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR NEW.workspace_id<>OLD.workspace_id OR NEW.kind<>OLD.kind OR NEW.key<>OLD.key OR NEW.revision<>OLD.revision OR NEW.digest<>OLD.digest OR NEW.document<>OLD.document OR NEW.created_by<>OLD.created_by OR NEW.created_at<>OLD.created_at THEN
  RAISE EXCEPTION 'creative team revision body is immutable';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER creative_team_immutable_revision BEFORE UPDATE OR DELETE ON creative_team_revisions FOR EACH ROW EXECUTE FUNCTION creative_team_immutable_revision();

-- One original command identity across configuration and human evaluations.
CREATE TABLE creative_team_commands (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 user_id uuid NOT NULL REFERENCES users,
 kind text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 request jsonb NOT NULL CHECK(jsonb_typeof(request)='object'),
 receipt jsonb NOT NULL CHECK(jsonb_typeof(receipt)='object'),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX creative_team_commands_actor ON creative_team_commands(workspace_id,user_id,created_at,id);
CREATE TABLE creative_team_evaluations (
 id uuid PRIMARY KEY REFERENCES creative_team_commands DEFERRABLE INITIALLY DEFERRED,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 user_id uuid NOT NULL REFERENCES users,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 task_id uuid NOT NULL,
 generation integer NOT NULL CHECK(generation>0),
 definition_ref jsonb NOT NULL CHECK(jsonb_typeof(definition_ref)='object'),
 artifact_id uuid,
 run_id uuid,
 source_digest text NOT NULL,
 input_digest text NOT NULL,
 score integer NOT NULL CHECK(score BETWEEN 0 AND 5),
 verdict text NOT NULL CHECK(verdict IN ('pass','needs_revision','reject')),
 comment text NOT NULL,
 original_refs jsonb NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(original_refs)='object'),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX creative_team_evaluations_scope ON creative_team_evaluations(workspace_id,user_id,project_id,branch_id,created_at,id);
CREATE INDEX creative_team_evaluations_definition ON creative_team_evaluations(workspace_id,user_id,(definition_ref->>'id'),(definition_ref->>'revision'));
