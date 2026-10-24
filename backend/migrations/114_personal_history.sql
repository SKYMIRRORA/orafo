-- Preserve old ordering once, then allocate an immutable server order. The
-- ordinary CreatePersonalTurn transaction holds its conversation row lock, so
-- same-conversation accepted turns cannot commit across their assigned order.
ALTER TABLE personal_agent_turns ADD COLUMN history_order bigint;
WITH original AS (
 SELECT id,row_number() OVER(PARTITION BY conversation_id ORDER BY created_at,id) AS ordinal
 FROM personal_agent_turns
)
UPDATE personal_agent_turns t SET history_order=original.ordinal FROM original WHERE original.id=t.id;
ALTER TABLE personal_agent_conversations ADD COLUMN history_tail bigint NOT NULL DEFAULT 0 CHECK(history_tail>=0);
UPDATE personal_agent_conversations c SET history_tail=COALESCE((SELECT MAX(t.history_order) FROM personal_agent_turns t WHERE t.conversation_id=c.id),0);
ALTER TABLE personal_agent_turns ALTER COLUMN history_order SET NOT NULL;
CREATE UNIQUE INDEX personal_agent_turns_history_order ON personal_agent_turns(conversation_id,history_order) INCLUDE(id);
CREATE FUNCTION personal_history_order_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  UPDATE personal_agent_conversations SET history_tail=history_tail+1 WHERE id=NEW.conversation_id RETURNING history_tail INTO NEW.history_order;
  IF NOT FOUND THEN
   RAISE EXCEPTION 'personal history conversation does not exist' USING ERRCODE='23503';
  END IF;
 ELSIF NEW.history_order IS DISTINCT FROM OLD.history_order OR NEW.conversation_id IS DISTINCT FROM OLD.conversation_id THEN
  RAISE EXCEPTION 'personal history order is server allocated and immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER personal_history_order_guard BEFORE INSERT OR UPDATE ON personal_agent_turns FOR EACH ROW EXECUTE FUNCTION personal_history_order_guard();

-- A polling list read can reuse a snapshot through one small owner-version
-- lookup rather than hashing/scanning every old conversation on every read.
CREATE TABLE personal_history_owner_versions (
 workspace_id text NOT NULL,
 actor_id text NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>=1),
 PRIMARY KEY(workspace_id,actor_id)
);
INSERT INTO personal_history_owner_versions(workspace_id,actor_id)
SELECT DISTINCT workspace_id,actor_id FROM personal_agent_conversations;
CREATE FUNCTION personal_history_owner_version_touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN
  INSERT INTO personal_history_owner_versions(workspace_id,actor_id) VALUES(OLD.workspace_id,OLD.actor_id)
  ON CONFLICT(workspace_id,actor_id) DO UPDATE SET revision=personal_history_owner_versions.revision+1;
 END IF;
 IF TG_OP='INSERT' OR (TG_OP='UPDATE' AND (NEW.workspace_id,NEW.actor_id) IS DISTINCT FROM (OLD.workspace_id,OLD.actor_id)) THEN
  INSERT INTO personal_history_owner_versions(workspace_id,actor_id) VALUES(NEW.workspace_id,NEW.actor_id)
  ON CONFLICT(workspace_id,actor_id) DO UPDATE SET revision=personal_history_owner_versions.revision+1;
 END IF;
 RETURN NULL;
END;
$$;
CREATE TRIGGER personal_history_owner_version_touch AFTER INSERT OR UPDATE OF workspace_id,actor_id,title,revision,updated_at OR DELETE ON personal_agent_conversations FOR EACH ROW EXECUTE FUNCTION personal_history_owner_version_touch();

-- List snapshots freeze source identities only. Turn snapshots store only an
-- indexed server head order, so 100,000 turns do not create 100,000 copied IDs.
CREATE TABLE personal_history_snapshots (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 actor_id text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('conversations','turns')),
 conversation_id text NOT NULL DEFAULT '',
 owner_version bigint NOT NULL DEFAULT 0 CHECK(owner_version>=0),
 head_order bigint NOT NULL DEFAULT 0 CHECK(head_order>=0),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT (now() + interval '15 minutes'),
 CHECK((kind='conversations' AND conversation_id='') OR (kind='turns' AND conversation_id<>''))
);
CREATE INDEX personal_history_snapshots_owner_expiry ON personal_history_snapshots(workspace_id,actor_id,expires_at);
CREATE INDEX personal_history_snapshots_reuse ON personal_history_snapshots(workspace_id,actor_id,kind,conversation_id,owner_version,head_order,created_at DESC);
CREATE TABLE personal_history_snapshot_items (
 snapshot_id text NOT NULL REFERENCES personal_history_snapshots(id) ON DELETE CASCADE,
 ordinal bigint NOT NULL CHECK(ordinal>=0),
 source_id text NOT NULL,
 source_revision bigint NOT NULL CHECK(source_revision>=1),
 PRIMARY KEY(snapshot_id,ordinal),
 UNIQUE(snapshot_id,source_id)
);
CREATE TABLE personal_history_cursors (
 token text PRIMARY KEY,
 snapshot_id text NOT NULL REFERENCES personal_history_snapshots(id) ON DELETE CASCADE,
 position bigint NOT NULL CHECK(position>=0),
 UNIQUE(snapshot_id,position)
);
