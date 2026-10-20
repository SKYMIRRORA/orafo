-- A durable negative admission result shares the audio request identity lock.
-- It prevents an earlier in-flight POST from committing after a definitive
-- rejection has allowed the client to prepare a new request.
CREATE TABLE audio_delivery_admissions (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    actor_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    request jsonb NOT NULL CHECK (jsonb_typeof(request) = 'object'),
    state text NOT NULL DEFAULT 'rejected' CHECK (state = 'rejected'),
    code text NOT NULL CHECK (code IN ('audio_render_changed','audio_render_unsupported','invalid_argument')),
    message text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
