-- A message names what it is about. A later message about the same model or membership takes the earlier one out of the inbox.
ALTER TABLE platform_messages
  ADD COLUMN replacement_model_id text NOT NULL DEFAULT '' CHECK (replacement_model_id = '' OR replacement_model_id ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
  ADD COLUMN subject text NOT NULL DEFAULT 'studio' CHECK (subject IN ('studio', 'model', 'membership')),
  ADD COLUMN superseded_by uuid REFERENCES platform_messages(id);

UPDATE platform_messages SET subject = 'model' WHERE kind IN ('model_update', 'model_retire');
UPDATE platform_messages SET subject = CASE WHEN model_id <> '' THEN 'model' ELSE 'membership' END WHERE kind = 'discount';

ALTER TABLE platform_messages ADD CONSTRAINT platform_messages_subject_kind CHECK (
  status = 'draft'
  OR (kind IN ('model_update', 'model_retire') AND subject = 'model')
  OR (kind = 'discount' AND subject IN ('model', 'membership'))
  OR (kind IN ('campaign', 'notice') AND subject = 'studio')
);

ALTER TABLE platform_messages ADD CONSTRAINT platform_messages_retire_replacement CHECK (
  status <> 'published' OR kind <> 'model_retire' OR (replacement_model_id <> '' AND replacement_model_id <> model_id)
);

ALTER TABLE platform_messages ADD CONSTRAINT platform_messages_campaign_destination CHECK (
  status <> 'published' OR kind <> 'campaign' OR action <> 'none'
);

CREATE INDEX platform_messages_current ON platform_messages (workspace_id, kind, model_id) WHERE status = 'published' AND superseded_by IS NULL;
