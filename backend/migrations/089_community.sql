-- Public community aggregates never project editable projects or their event stream.
CREATE TABLE community_profiles(user_id uuid PRIMARY KEY REFERENCES users,handle text NOT NULL UNIQUE CHECK(handle ~ '^[a-z0-9][a-z0-9_-]{2,39}$'),display_name text NOT NULL,bio text NOT NULL DEFAULT '',revision bigint NOT NULL DEFAULT 1,disabled boolean NOT NULL DEFAULT false);
CREATE TABLE community_posts(id uuid PRIMARY KEY,author_id uuid NOT NULL REFERENCES users,workspace_id uuid REFERENCES workspaces,revision bigint NOT NULL DEFAULT 1,published_revision bigint,state text NOT NULL DEFAULT 'draft' CHECK(state IN('draft','reviewing','published','rejected','withdrawn','hidden')),public_state text NOT NULL DEFAULT 'unpublished',document jsonb NOT NULL,public_document jsonb,content_digest text NOT NULL,first_published_at timestamptz,created_at timestamptz NOT NULL DEFAULT now(),visibility_generation bigint NOT NULL DEFAULT 1,settings_revision bigint NOT NULL DEFAULT 1,comment_policy text NOT NULL DEFAULT 'open',pinned_root_id uuid,moderation_reason text NOT NULL DEFAULT '');
CREATE INDEX community_posts_public ON community_posts(public_state,first_published_at DESC,id DESC);
CREATE INDEX community_posts_author ON community_posts(author_id,created_at DESC,id DESC);
CREATE TABLE community_post_revisions(post_id uuid NOT NULL REFERENCES community_posts,revision bigint NOT NULL,document jsonb NOT NULL,digest text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(post_id,revision));
CREATE TABLE source_publication_generations(asset_id uuid PRIMARY KEY REFERENCES assets ON DELETE CASCADE,generation bigint NOT NULL DEFAULT 1);
CREATE TABLE community_publication_grants(post_id uuid PRIMARY KEY REFERENCES community_posts,active boolean NOT NULL DEFAULT true,generation bigint NOT NULL DEFAULT 1,expires_at timestamptz,granted_by uuid REFERENCES users);
CREATE TABLE community_grant_dependencies(post_id uuid NOT NULL REFERENCES community_publication_grants,asset_id uuid NOT NULL REFERENCES assets ON DELETE CASCADE,generation bigint NOT NULL,sha256 text NOT NULL,size bigint NOT NULL,record_revision bigint NOT NULL,PRIMARY KEY(post_id,asset_id));
CREATE TABLE community_media(id uuid PRIMARY KEY,owner_id uuid NOT NULL REFERENCES users,workspace_id uuid REFERENCES workspaces,source_asset_id uuid REFERENCES assets ON DELETE SET NULL,original_source_asset_id uuid,source_generation bigint,mime_type text NOT NULL,sha256 text NOT NULL,size bigint NOT NULL,width integer NOT NULL DEFAULT 0,height integer NOT NULL DEFAULT 0,duration_ms bigint NOT NULL DEFAULT 0,payload bytea NOT NULL CHECK(octet_length(payload)<=67108864),created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE community_comments(id uuid PRIMARY KEY,post_id uuid NOT NULL REFERENCES community_posts,author_id uuid NOT NULL REFERENCES users,post_revision bigint NOT NULL,root_id uuid,reply_to_id uuid,body text NOT NULL,state text NOT NULL DEFAULT 'visible' CHECK(state IN('visible','removed','hidden')),revision bigint NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(post_id,id),FOREIGN KEY(post_id,root_id) REFERENCES community_comments(post_id,id),FOREIGN KEY(post_id,reply_to_id) REFERENCES community_comments(post_id,id));
CREATE INDEX community_comments_roots ON community_comments(post_id,root_id,created_at,id);
CREATE TABLE community_post_likes(user_id uuid NOT NULL REFERENCES users,post_id uuid NOT NULL REFERENCES community_posts,active boolean NOT NULL DEFAULT false,state_revision bigint NOT NULL DEFAULT 0,post_revision bigint NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(user_id,post_id));
CREATE TABLE community_bookmarks(user_id uuid NOT NULL REFERENCES users,post_id uuid NOT NULL REFERENCES community_posts,active boolean NOT NULL DEFAULT false,state_revision bigint NOT NULL DEFAULT 0,assignment_revision bigint NOT NULL DEFAULT 0,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(user_id,post_id));
CREATE INDEX community_bookmarks_personal ON community_bookmarks(user_id,created_at DESC,post_id);
CREATE TABLE community_follows(user_id uuid NOT NULL REFERENCES users,target_id uuid NOT NULL REFERENCES users,active boolean NOT NULL DEFAULT false,state_revision bigint NOT NULL DEFAULT 0,PRIMARY KEY(user_id,target_id),CHECK(user_id<>target_id));
CREATE TABLE community_blocks(LIKE community_follows INCLUDING ALL);
ALTER TABLE community_blocks ADD FOREIGN KEY(user_id) REFERENCES users;
ALTER TABLE community_blocks ADD FOREIGN KEY(target_id) REFERENCES users;
CREATE TABLE community_bookmark_folders(id uuid PRIMARY KEY,user_id uuid NOT NULL REFERENCES users,name text NOT NULL,revision bigint NOT NULL DEFAULT 1,active boolean NOT NULL DEFAULT true,UNIQUE(user_id,id));
CREATE TABLE community_bookmark_members(user_id uuid NOT NULL,post_id uuid NOT NULL,folder_id uuid NOT NULL,PRIMARY KEY(user_id,post_id,folder_id),FOREIGN KEY(user_id,post_id) REFERENCES community_bookmarks(user_id,post_id),FOREIGN KEY(user_id,folder_id) REFERENCES community_bookmark_folders(user_id,id));
CREATE TABLE community_mutations(user_id uuid NOT NULL REFERENCES users,id uuid NOT NULL,request_hash text NOT NULL,receipt jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(user_id,id));
CREATE TABLE community_outbox(id uuid PRIMARY KEY,actor_id uuid NOT NULL REFERENCES users,recipient_id uuid REFERENCES users,post_id uuid REFERENCES community_posts,comment_id uuid REFERENCES community_comments,kind text NOT NULL,delivered_at timestamptz,created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX community_outbox_pending ON community_outbox(created_at) WHERE delivered_at IS NULL;
CREATE TABLE community_notifications(id uuid PRIMARY KEY,recipient_id uuid NOT NULL REFERENCES users,actor_id uuid NOT NULL REFERENCES users,post_id uuid REFERENCES community_posts,comment_id uuid REFERENCES community_comments,kind text NOT NULL,read_at timestamptz,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(recipient_id,id));
CREATE TABLE community_reports(id uuid PRIMARY KEY,actor_id uuid NOT NULL REFERENCES users,post_id uuid REFERENCES community_posts,comment_id uuid REFERENCES community_comments,reason text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),CHECK(post_id IS NOT NULL OR comment_id IS NOT NULL));
CREATE TABLE community_moderation_actions(id uuid PRIMARY KEY,actor_id uuid NOT NULL REFERENCES users,post_id uuid NOT NULL REFERENCES community_posts,revision bigint NOT NULL,action text NOT NULL,reason text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE community_preferences(user_id uuid PRIMARY KEY REFERENCES users,revision bigint NOT NULL DEFAULT 1,personalization_revision bigint NOT NULL DEFAULT 1,reset_at timestamptz NOT NULL DEFAULT now(),document jsonb NOT NULL DEFAULT '{"personalized":true,"topics":[],"excludedTopics":[]}');
CREATE TABLE community_hidden_posts(user_id uuid NOT NULL REFERENCES users,post_id uuid NOT NULL REFERENCES community_posts,PRIMARY KEY(user_id,post_id));
CREATE TABLE community_feed_sessions(id uuid PRIMARY KEY,user_id uuid REFERENCES users,query_hash text NOT NULL,personalization_revision bigint NOT NULL,items jsonb NOT NULL,cursor_secret uuid NOT NULL DEFAULT gen_random_uuid(),expires_at timestamptz NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE community_feed_exposures(token uuid PRIMARY KEY,session_id uuid NOT NULL REFERENCES community_feed_sessions,post_id uuid NOT NULL REFERENCES community_posts,post_revision bigint NOT NULL,actor_id uuid REFERENCES users,scene text NOT NULL,exposed_at timestamptz,read_at timestamptz,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(session_id,post_id));
CREATE TABLE community_interaction_events(id uuid PRIMARY KEY,user_id uuid REFERENCES users,post_id uuid NOT NULL REFERENCES community_posts,kind text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE community_source_adoptions(user_id uuid NOT NULL REFERENCES users,operation_id uuid NOT NULL,post_id uuid NOT NULL REFERENCES community_posts,post_revision bigint NOT NULL,project_id uuid NOT NULL REFERENCES projects,description_hash text NOT NULL,exposure_token uuid REFERENCES community_feed_exposures,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(user_id,operation_id));
CREATE TABLE community_quality_actions(id uuid PRIMARY KEY,user_id uuid NOT NULL REFERENCES users,post_id uuid NOT NULL REFERENCES community_posts,kind text NOT NULL,exposure_token uuid NOT NULL REFERENCES community_feed_exposures,occurred_at timestamptz NOT NULL DEFAULT now(),state_at timestamptz NOT NULL DEFAULT now(),active boolean NOT NULL DEFAULT true,qualified boolean NOT NULL DEFAULT false);
CREATE INDEX community_quality_actions_cohort ON community_quality_actions(post_id,kind,occurred_at);
CREATE FUNCTION community_qualify_reuse() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.undone_by IS NULL AND ((NEW.type='entity.update' AND length(COALESCE(NEW.payload->>'content',''))>0) OR NEW.type IN('take.select','script.apply','content.revision.adopt')) THEN
  INSERT INTO community_quality_actions(id,user_id,post_id,kind,exposure_token,occurred_at,state_at,qualified)
  SELECT md5(a.user_id::text||a.operation_id::text)::uuid,a.user_id,a.post_id,'reuse',a.exposure_token,a.created_at,now(),true FROM community_source_adoptions a
  WHERE a.project_id=NEW.project_id AND a.user_id=NEW.actor_id AND a.exposure_token IS NOT NULL
  ON CONFLICT(id) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER community_reuse_command AFTER INSERT ON commands FOR EACH ROW EXECUTE FUNCTION community_qualify_reuse();
CREATE FUNCTION community_revoke_source() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE aid uuid;
BEGIN
  IF TG_TABLE_NAME='assets' THEN aid := OLD.id; ELSE aid := OLD.asset_id; END IF;
  IF TG_TABLE_NAME='asset_use_records' AND TG_OP='UPDATE' THEN
    IF NEW.values_digest=OLD.values_digest THEN RETURN NEW; END IF;
  END IF;
  UPDATE source_publication_generations SET generation=generation+1 WHERE asset_id=aid;
  UPDATE community_publication_grants SET active=false,generation=generation+1 WHERE post_id IN(SELECT post_id FROM community_grant_dependencies WHERE asset_id=aid);
  UPDATE community_posts SET public_state='unpublished',state='withdrawn',visibility_generation=visibility_generation+1 WHERE id IN(SELECT post_id FROM community_grant_dependencies WHERE asset_id=aid);
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER community_source_use_change BEFORE UPDATE OR DELETE ON asset_use_records FOR EACH ROW EXECUTE FUNCTION community_revoke_source();
CREATE TRIGGER community_source_asset_delete BEFORE DELETE ON assets FOR EACH ROW EXECUTE FUNCTION community_revoke_source();
