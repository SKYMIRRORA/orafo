-- Explicit whole-invocation stop. Accepted ending receipts are immutable;
-- lifecycle becomes ended only after the original coordinator settles work.
ALTER TABLE story_method_invocations ADD COLUMN lifecycle text NOT NULL DEFAULT 'open' CHECK(lifecycle IN ('open','ending','ended'));
ALTER TABLE story_method_invocations ADD COLUMN records_revision bigint NOT NULL DEFAULT 1 CHECK(records_revision>0);
CREATE TABLE story_method_endings (
 message_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
 actor_id uuid NOT NULL REFERENCES users(id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 state text NOT NULL CHECK(state IN ('accepted','rejected')),
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL,
 CHECK(receipt->>'kind'='story-method-ending-receipt'),
 CHECK(receipt->>'state'=state)
);
CREATE UNIQUE INDEX story_method_one_ending ON story_method_endings(invocation_id) WHERE state='accepted';
CREATE INDEX story_method_history_order ON story_method_invocations(created_at DESC,invocation_id DESC);
CREATE FUNCTION story_method_records_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE story_method_invocations SET records_revision=records_revision+1 WHERE invocation_id=NEW.invocation_id;
 RETURN NEW;
END $$;
CREATE TRIGGER story_method_action_record_revision AFTER INSERT OR UPDATE ON story_method_actions FOR EACH ROW EXECUTE FUNCTION story_method_records_changed();
CREATE TRIGGER story_method_ending_record_revision AFTER INSERT ON story_method_endings FOR EACH ROW EXECUTE FUNCTION story_method_records_changed();
