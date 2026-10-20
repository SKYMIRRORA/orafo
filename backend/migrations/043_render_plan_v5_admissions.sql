-- A V5 rejection shares the canonical request-ID transaction lock with acceptance.
CREATE TABLE render_plan_v5_admissions (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    actor_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    request jsonb NOT NULL CHECK (jsonb_typeof(request) = 'object'),
    state text NOT NULL DEFAULT 'rejected' CHECK (state = 'rejected'),
    code text NOT NULL CHECK (code IN ('render_plan_changed','render_plan_unsupported','render_plan_limit','source_changed','picture_motion_invalid','picture_motion_visual_required','picture_motion_source_unsupported','picture_motion_window_invalid','picture_motion_budget_exceeded','invalid_clip_visual','invalid_audio_fades','audio_fades_unsupported','unsupported_timebase')),
    message text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
