-- Null retains the historical rendering path. No existing caption is restyled.
ALTER TABLE captions ADD COLUMN style jsonb;
ALTER TABLE captions ADD CONSTRAINT captions_style_object CHECK (style IS NULL OR jsonb_typeof(style)='object');
