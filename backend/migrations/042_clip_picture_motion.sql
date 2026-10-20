ALTER TABLE clips ADD COLUMN picture_motion jsonb;
ALTER TABLE clips ADD CONSTRAINT clips_picture_motion_object CHECK (picture_motion IS NULL OR jsonb_typeof(picture_motion) = 'object');
