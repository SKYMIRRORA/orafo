ALTER TABLE clips ADD COLUMN audio_fades jsonb;
ALTER TABLE clips ADD CONSTRAINT clips_audio_fades_object CHECK (audio_fades IS NULL OR jsonb_typeof(audio_fades) = 'object');
