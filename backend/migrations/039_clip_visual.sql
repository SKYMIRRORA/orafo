-- NULL preserves the existing opaque contain/pad behavior. Explicit visual
-- objects belong to one usage and never alter immutable source media.
ALTER TABLE clips ADD COLUMN visual jsonb;
ALTER TABLE clips ADD CONSTRAINT clips_visual_object CHECK (visual IS NULL OR jsonb_typeof(visual) = 'object');
