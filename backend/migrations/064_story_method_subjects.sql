-- Add a real prop type; existing entities and published definitions are unchanged.
ALTER TABLE creative_entities DROP CONSTRAINT creative_entities_type_check;
ALTER TABLE creative_entities ADD CONSTRAINT creative_entities_type_check CHECK(type IN ('note','text','script','character','location','shot','design','audio','video','image','reference','sequence','panel','product','prop'));

-- A local original-structure control is an actual operation with no fabricated
-- business Command or provider Run. All prior operation kinds keep the old rule.
ALTER TABLE story_method_operations DROP CONSTRAINT story_method_operations_check;
ALTER TABLE story_method_operations ADD CONSTRAINT story_method_operations_check CHECK ((kind='reopen-structure' AND command_id IS NULL AND run_id IS NULL) OR (kind<>'reopen-structure' AND ((command_id IS NOT NULL)::integer + (run_id IS NOT NULL)::integer = 1)));
