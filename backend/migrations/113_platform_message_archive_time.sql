-- Archiving an end-only draft preserves its undecided start and original end.
-- Published messages still require an ordered, fully specified interval.
ALTER TABLE platform_messages DROP CONSTRAINT platform_messages_time_range;
ALTER TABLE platform_messages ADD CONSTRAINT platform_messages_time_range CHECK (
  ends_at IS NULL OR (status IN ('draft', 'archived') AND starts_at IS NULL) OR (starts_at IS NOT NULL AND ends_at > starts_at)
);
