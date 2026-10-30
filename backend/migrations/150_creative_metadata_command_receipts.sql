-- New metadata commands keep the exact typed original request in the original
-- CommandLog. Historical NULLs remain NULL; lease proofs are transport only.
ALTER TABLE commands DROP CONSTRAINT commands_semantic_request_text;
ALTER TABLE commands ADD CONSTRAINT commands_semantic_request_text CHECK (
 semantic_request IS NULL OR (
  type IN ('content.revision.apply','content.revision.undo','project.recipe.instantiate','paperEdit.existing.apply','paperEdit.existing.undo','script.outline.apply','script.outline.undo','film.step.apply','story.series.save','media.candidate.review.save')
  AND jsonb_typeof(semantic_request)='object' AND NOT semantic_request ? 'editLeases'
 )
);
