-- Extend the original Series Production generation ledger for deterministic
-- assembly; this creates no scheduler and changes no existing generation.
ALTER TABLE series_adaptation_generations DROP CONSTRAINT series_adaptation_generations_kind_check;
ALTER TABLE series_adaptation_generations ADD CONSTRAINT series_adaptation_generations_kind_check CHECK(kind IN('translation','tts','asr','clean-program','video','board','package','assembly'));
