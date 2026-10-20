CREATE TABLE personal_agent_conversations (
 id text PRIMARY KEY, workspace_id text NOT NULL, actor_id text NOT NULL,
 title text NOT NULL, revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX personal_agent_conversations_owner ON personal_agent_conversations(workspace_id,actor_id,updated_at DESC);
CREATE TABLE personal_agent_turns (
 id text PRIMARY KEY, conversation_id text NOT NULL REFERENCES personal_agent_conversations(id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), request jsonb NOT NULL,
 text text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX personal_agent_turns_conversation ON personal_agent_turns(conversation_id,created_at,id);
CREATE TABLE personal_agent_proposals (
 id text PRIMARY KEY, conversation_id text NOT NULL REFERENCES personal_agent_conversations(id),
 run_id text NOT NULL REFERENCES runtime_runs(id), tool_call_id text NOT NULL,
 revision bigint NOT NULL DEFAULT 1, state text NOT NULL DEFAULT 'pending' CHECK(state IN('pending','confirmed','rejected')),
 data jsonb NOT NULL, child_run_id text NOT NULL UNIQUE,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(run_id,tool_call_id)
);
CREATE TABLE personal_agent_proposal_inputs (
 message_id text PRIMARY KEY, proposal_id text NOT NULL REFERENCES personal_agent_proposals(id),
 kind text NOT NULL CHECK(kind IN('confirm','reject')), expected_revision bigint NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
-- Exposed child ids are reservations, not authorization to submit an ordinary
-- Run before review or to replace its frozen request through another route.
CREATE FUNCTION personal_runtime_child_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE proposal personal_agent_proposals%ROWTYPE;
BEGIN
 SELECT * INTO proposal FROM personal_agent_proposals WHERE child_run_id=NEW.id FOR UPDATE;
 IF FOUND AND (proposal.state<>'confirmed' OR NEW.data->>'personalImageProposalId' IS DISTINCT FROM proposal.id) THEN
  RAISE EXCEPTION 'personal child id is reserved for the confirmed proposal' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER personal_runtime_child_guard BEFORE INSERT ON runtime_runs FOR EACH ROW EXECUTE FUNCTION personal_runtime_child_guard();
