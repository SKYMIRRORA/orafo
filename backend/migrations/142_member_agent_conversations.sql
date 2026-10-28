-- Member chats retain the existing actor-private aggregate and Run state
-- machine. Empty persona_id denotes the original personal assistant.
ALTER TABLE personal_agent_conversations ADD COLUMN persona_id text NOT NULL DEFAULT '';
ALTER TABLE personal_agent_conversations ADD CONSTRAINT personal_conversation_persona_format CHECK (persona_id = '' OR persona_id ~ '^[a-z][a-z0-9_]{0,63}$');
CREATE INDEX personal_conversations_member_order ON personal_agent_conversations(workspace_id,actor_id,persona_id,updated_at DESC,id);
ALTER TABLE personal_history_snapshots ADD COLUMN persona_id text NOT NULL DEFAULT '';

CREATE FUNCTION preserve_member_conversation_persona() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.persona_id IS DISTINCT FROM OLD.persona_id THEN
    RAISE EXCEPTION 'conversation persona is immutable';
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER personal_conversation_persona_immutable BEFORE UPDATE OF persona_id ON personal_agent_conversations
FOR EACH ROW EXECUTE FUNCTION preserve_member_conversation_persona();
