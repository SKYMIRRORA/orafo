-- Only permanent text-command rejections live here. Accepted results remain commands.
CREATE TABLE text_revision_admissions (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
 branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
 actor_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
 request jsonb NOT NULL CHECK (jsonb_typeof(request) = 'object'),
 state text NOT NULL DEFAULT 'rejected' CHECK (state='rejected'),
 code text NOT NULL CHECK (code IN ('text_revision_changed','text_revision_blocked','revision_conflict','undo_conflict','constraint_violation','not_found','not_undoable','invalid_argument','no_change','text_revision_speech_link_missing','structured_script_required')),
 message text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX text_revision_admissions_scope ON text_revision_admissions(workspace_id,project_id,branch_id,actor_id);

-- Original semantic envelope belongs to the existing CommandLog truth. Old
-- commands keep NULL; only text apply/undo write the complete envelope minus leases.
ALTER TABLE commands ADD COLUMN semantic_request jsonb;
ALTER TABLE commands ADD CONSTRAINT commands_semantic_request_text CHECK (
 semantic_request IS NULL OR (
  type IN ('content.revision.apply','content.revision.undo') AND
  jsonb_typeof(semantic_request)='object' AND NOT semantic_request ? 'editLeases'
 )
);
