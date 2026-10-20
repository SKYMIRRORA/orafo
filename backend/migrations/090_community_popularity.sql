CREATE INDEX community_likes_active_post ON community_post_likes (post_id, created_at) WHERE active;
CREATE INDEX community_exposures_read_post ON community_feed_exposures (post_id, read_at) WHERE read_at IS NOT NULL AND actor_id IS NOT NULL;
CREATE INDEX community_adoptions_post ON community_source_adoptions (post_id, user_id);
