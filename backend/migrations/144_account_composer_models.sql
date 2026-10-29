ALTER TABLE account_preferences ADD COLUMN composer_models jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE account_preferences ADD CONSTRAINT account_composer_models_object CHECK (jsonb_typeof(composer_models) = 'object');
