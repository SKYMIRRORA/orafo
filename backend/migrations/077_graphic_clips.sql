-- All pre-existing column values remain unchanged; old clips get a NULL column.
-- A graphic owns a typed versioned design reference plus a source-position anchor.
ALTER TABLE clips ADD COLUMN graphic jsonb;
ALTER TABLE clips DROP CONSTRAINT clips_kind_check;
ALTER TABLE clips ADD CONSTRAINT clips_kind_check CHECK(kind IN ('media','placeholder','graphic'));
ALTER TABLE clips ADD CONSTRAINT clips_graphic_object CHECK (
  (kind <> 'graphic' AND graphic IS NULL) OR
  (kind = 'graphic' AND graphic IS NOT NULL AND jsonb_typeof(graphic)='object'
   AND COALESCE(graphic->'version'='1'::jsonb,false) AND take_id IS NULL AND source_in_tick=0
   AND timebase=1000 AND source_timebase=1000
   AND playback_rate='{"numerator":1,"denominator":1}'::jsonb
   AND volume=0 AND visual IS NULL AND picture_motion IS NULL AND audio_fades IS NULL)
);

-- Retain all released complete-request kinds and add the new atomic graphic command.
ALTER TABLE commands DROP CONSTRAINT commands_complete_request;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (
  (type IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply') OR
   (type='entity.create' AND payload->>'type'='product' AND
    COALESCE(payload->>'id','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    command_request_json::jsonb->>'type'='entity.create' AND
    command_request_json::jsonb#>>'{payload,type}'='product' AND
    command_request_json::jsonb#>>'{payload,id}'=payload->>'id') IS TRUE)
  AND jsonb_typeof(command_request_json::jsonb)='object'
  AND NOT(command_request_json::jsonb ? 'editLeases')
 )
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT admissions_complete_request;
ALTER TABLE text_revision_admissions ADD CONSTRAINT admissions_complete_request CHECK (
 request_json IS NULL OR (
  (request->>'type' IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply') OR
   (request->>'type'='entity.create' AND request#>>'{payload,type}'='product' AND
    COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    request_json::jsonb->>'type'='entity.create' AND
    request_json::jsonb#>>'{payload,type}'='product' AND
    request_json::jsonb#>>'{payload,id}'=request#>>'{payload,id}') IS TRUE)
  AND jsonb_typeof(request_json::jsonb)='object'
  AND NOT(request_json::jsonb ? 'editLeases')
 )
);

-- A V6 rejection shares the canonical request-ID transaction lock with acceptance.
CREATE TABLE render_plan_v6_admissions (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    actor_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    request jsonb NOT NULL CHECK (jsonb_typeof(request) = 'object'),
    state text NOT NULL DEFAULT 'rejected' CHECK (state = 'rejected'),
    code text NOT NULL CHECK (code IN ('render_plan_changed','render_plan_unsupported','render_plan_limit','source_changed','picture_motion_invalid','picture_motion_visual_required','picture_motion_source_unsupported','picture_motion_window_invalid','picture_motion_budget_exceeded','invalid_clip_visual','invalid_audio_fades','audio_fades_unsupported','unsupported_timebase','graphic_invalid','graphic_duration_too_short','graphic_anchor_review_required','graphic_source_changed','graphic_target_not_visible')),
    message text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- One request identity cannot be both a V6 rejection and any export (or a V5
-- rejection). The existing V5 lock key is retained, so original in-flight V5
-- callers and the new version serialize on the same identity. Updates to old
-- exports and all previously stored rows are unaffected.
CREATE FUNCTION guard_render_v6_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended('orafo:render-plan-v5:' || NEW.id::text,0));
  IF TG_TABLE_NAME = 'render_plan_v6_admissions' THEN
    IF EXISTS(SELECT 1 FROM media_exports WHERE id=NEW.id)
       OR EXISTS(SELECT 1 FROM render_plan_v5_admissions WHERE id=NEW.id) THEN
      RAISE EXCEPTION 'render identity already occupied' USING ERRCODE='23505', CONSTRAINT='render_v6_identity_exclusive';
    END IF;
  ELSIF EXISTS(SELECT 1 FROM render_plan_v6_admissions WHERE id=NEW.id) THEN
    RAISE EXCEPTION 'render identity already occupied' USING ERRCODE='23505', CONSTRAINT='render_v6_identity_exclusive';
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER media_exports_v6_identity BEFORE INSERT ON media_exports FOR EACH ROW EXECUTE FUNCTION guard_render_v6_identity();
CREATE TRIGGER render_v5_v6_identity BEFORE INSERT ON render_plan_v5_admissions FOR EACH ROW EXECUTE FUNCTION guard_render_v6_identity();
CREATE TRIGGER render_v6_identity BEFORE INSERT ON render_plan_v6_admissions FOR EACH ROW EXECUTE FUNCTION guard_render_v6_identity();
