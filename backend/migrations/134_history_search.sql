ALTER TABLE node_conversation_snapshots ADD COLUMN search_query text NOT NULL DEFAULT '';
ALTER TABLE personal_history_snapshots ADD COLUMN search_query text NOT NULL DEFAULT '';

-- Match the ordinary node history UI: succeeded JSON.reply only. Raw JSON
-- keys, tool arguments, private prompt material and malformed replies are not
-- visible assistant prose. json avoids imposing jsonb's numeric range on text.
CREATE FUNCTION history_visible_node_reply(body text) RETURNS text
LANGUAGE plpgsql IMMUTABLE PARALLEL SAFE AS $$
DECLARE value json;
BEGIN
 value:=body::json;
 IF json_typeof(value)='object' AND json_typeof(value->'reply')='string' THEN RETURN value->>'reply'; END IF;
 RETURN '';
EXCEPTION WHEN data_exception THEN RETURN '';
END $$;
