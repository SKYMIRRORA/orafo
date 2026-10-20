CREATE TABLE personal_agent_profiles (
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 revision bigint NOT NULL DEFAULT 0 CHECK(revision>=0 AND revision<9007199254740991),
 name text NOT NULL CHECK(char_length(name) BETWEEN 1 AND 40),
 instructions text NOT NULL DEFAULT '' CHECK(char_length(instructions)<=2000),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,user_id)
);

CREATE TABLE personal_agent_memories (
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 id uuid NOT NULL,
 message_id uuid NOT NULL,
 text text NOT NULL CHECK(char_length(text)<=500),
 project_id uuid REFERENCES projects(id) ON DELETE CASCADE,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0 AND revision<9007199254740991),
 status text NOT NULL CHECK(status IN ('active','inactive','deleted')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 supersedes_id uuid,
 PRIMARY KEY(workspace_id,user_id,id),
 FOREIGN KEY(workspace_id,user_id,supersedes_id) REFERENCES personal_agent_memories(workspace_id,user_id,id),
 CHECK((status='deleted' AND text='') OR (status<>'deleted' AND char_length(btrim(text))>0))
);
CREATE INDEX personal_agent_memories_scope ON personal_agent_memories(workspace_id,user_id,project_id,status);

-- Contains no authoring text or cached response. Idempotent retries resolve the
-- current resource, including an erased tombstone after forgetting.
CREATE TABLE personal_agent_mutations (
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 message_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('profile','memory.create','memory.patch','memory.delete')),
 target_id uuid,
 request_digest text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,user_id,message_id)
);

INSERT INTO personal_agent_profiles(workspace_id,user_id,revision,name,instructions,updated_at)
 SELECT workspace_id,user_id,revision,state->'profile'->>'name',COALESCE(state->'profile'->>'instructions',''),updated_at FROM personal_agents;
INSERT INTO personal_agent_memories(workspace_id,user_id,id,message_id,text,revision,status,created_at,updated_at)
 SELECT a.workspace_id,a.user_id,(m->>'id')::uuid,(m->>'id')::uuid,m->>'text',1,'active',(m->>'createdAt')::timestamptz,(m->>'createdAt')::timestamptz
 FROM personal_agents a CROSS JOIN LATERAL jsonb_array_elements(COALESCE(a.state->'memories','[]'::jsonb)) m;
UPDATE personal_agents SET state=jsonb_set(jsonb_set(state,'{memories}','[]'::jsonb),'{profile}','{"name":"小拍","instructions":""}'::jsonb);
