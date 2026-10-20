-- Unknown duration is 0, matching the structured Brief contract. Existing
-- projects may contain explicit values, so this migration never rewrites rows.
ALTER TABLE briefs ALTER COLUMN duration_seconds SET DEFAULT 0;
ALTER TABLE briefs DROP CONSTRAINT briefs_duration_seconds_check;
ALTER TABLE briefs ADD CONSTRAINT briefs_duration_seconds_check
    CHECK (duration_seconds >= 0);
