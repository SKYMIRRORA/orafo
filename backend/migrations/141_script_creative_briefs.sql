-- One immutable version log for formal script briefs and actor-private setter
-- drafts. No Run or fee state is duplicated here. Formal owner_key is zero.
CREATE TABLE script_setter_records (
 resource_id uuid NOT NULL,
 revision bigint NOT NULL CHECK (revision BETWEEN 1 AND 9007199254740991),
 kind text NOT NULL CHECK (kind IN ('brief','draft','apply')),
 workspace_id uuid NOT NULL,
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 script_entity_id uuid NOT NULL REFERENCES creative_entities(id) ON DELETE CASCADE,
 owner_key uuid NOT NULL,
 namespace text NOT NULL DEFAULT '',
 actor_id uuid NOT NULL,
 command_id uuid NOT NULL UNIQUE,
 request_digest text NOT NULL CHECK (length(request_digest)=64),
 body jsonb NOT NULL CHECK (jsonb_typeof(body)='object'),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(resource_id, revision),
 UNIQUE(workspace_id,project_id,branch_id,script_entity_id,kind,owner_key,namespace,revision),
 CHECK (kind<>'draft' OR owner_key=actor_id),
 CHECK (kind<>'apply' OR owner_key=actor_id),
 CHECK (kind<>'brief' OR owner_key='00000000-0000-0000-0000-000000000000')
);
CREATE INDEX script_setter_scope ON script_setter_records(workspace_id,project_id,branch_id,script_entity_id,kind,owner_key,revision DESC);
