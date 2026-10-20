-- A transcript is a portable work resource. Its originating paid job remains
-- audit evidence and is never recreated or dispatched by copy/import/merge.
ALTER TABLE transcripts DROP CONSTRAINT transcripts_id_fkey;
ALTER TABLE transcripts ADD COLUMN original_document jsonb NOT NULL DEFAULT '{}';
UPDATE transcripts t SET original_document=r.document FROM transcript_revisions r WHERE r.transcript_id=t.id AND r.transcript_revision=1;
