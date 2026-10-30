-- C-02: per-account starred skill IDs on account_preferences (CAS omit-preserve like composer_models).
ALTER TABLE account_preferences ADD COLUMN starred_skill_ids jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE account_preferences ADD CONSTRAINT account_starred_skill_ids_array CHECK (jsonb_typeof(starred_skill_ids) = 'array');
