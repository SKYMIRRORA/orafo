package data

import (
	"context"
	"time"

	"orafo/internal/community"
	"orafo/internal/domain"
)

func popularityDetail(value community.Popularity) domain.Row {
	return domain.Row{
		"likes": value.Likes, "reads": value.Reads, "starts": value.Starts,
		"recentLikes": value.RecentLikes, "recentReads": value.RecentReads, "recentStarts": value.RecentStarts,
		"likeWeight": community.PopularityLikeWeight, "readWeight": community.PopularityReadWeight, "startWeight": community.PopularityStartWeight,
	}
}

func communityPopularity(ctx context.Context, q querier, postID string) (community.Popularity, error) {
	found, err := communityPopularityMap(ctx, q, []string{postID}, time.Now().UTC().Add(-community.QualityWindow))
	if err != nil {
		return community.Popularity{}, err
	}
	return found[postID], nil
}

// communityPopularityMap counts public evidence already stored for these works.
// A start counts only after the adopting account writes its own non-empty text
// or adopts its own selected take. Creating the private copy is not enough.
func communityPopularityMap(ctx context.Context, q querier, ids []string, since time.Time) (map[string]community.Popularity, error) {
	out := map[string]community.Popularity{}
	if len(ids) == 0 {
		return out, nil
	}
	query := `SELECT p.id,
 (SELECT count(*) FROM community_post_likes l WHERE l.post_id=p.id AND l.active AND l.user_id<>p.author_id),
 (SELECT count(*) FROM community_post_likes l WHERE l.post_id=p.id AND l.active AND l.user_id<>p.author_id AND l.created_at>=$2),
 (SELECT count(DISTINCT e.actor_id) FROM community_feed_exposures e WHERE e.post_id=p.id AND e.read_at IS NOT NULL AND e.actor_id IS NOT NULL AND e.actor_id<>p.author_id),
 (SELECT count(DISTINCT e.actor_id) FROM community_feed_exposures e WHERE e.post_id=p.id AND e.read_at IS NOT NULL AND e.actor_id IS NOT NULL AND e.actor_id<>p.author_id AND e.read_at>=$2),
 (SELECT count(DISTINCT a.user_id) FROM community_source_adoptions a JOIN commands cmd ON ` + communitySubstantiveCommand + ` WHERE a.post_id=p.id AND a.user_id<>p.author_id),
 (SELECT count(DISTINCT a.user_id) FROM community_source_adoptions a JOIN commands cmd ON ` + communitySubstantiveCommand + ` WHERE a.post_id=p.id AND a.user_id<>p.author_id AND cmd.created_at>=$2)
 FROM community_posts p WHERE p.id=ANY($1::uuid[])`
	rows, err := q.Query(ctx, query, ids, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var lifetime, recent community.PopularityEvidence
		if err = rows.Scan(&id, &lifetime.Likes, &recent.Likes, &lifetime.Reads, &recent.Reads, &lifetime.Starts, &recent.Starts); err != nil {
			return nil, err
		}
		out[id] = community.PopularityOf(lifetime, recent)
	}
	return out, rows.Err()
}

func communityAuthorPopularity(ctx context.Context, q querier, userID string) (community.Popularity, error) {
	since := time.Now().UTC().Add(-community.QualityWindow)
	query := `SELECT
 (SELECT count(*) FROM community_post_likes l JOIN community_posts p ON p.id=l.post_id WHERE p.author_id=$1 AND p.public_state='published' AND l.active AND l.user_id<>p.author_id),
 (SELECT count(*) FROM community_post_likes l JOIN community_posts p ON p.id=l.post_id WHERE p.author_id=$1 AND p.public_state='published' AND l.active AND l.user_id<>p.author_id AND l.created_at>=$2),
 (SELECT count(*) FROM (SELECT DISTINCT e.actor_id,e.post_id FROM community_feed_exposures e JOIN community_posts p ON p.id=e.post_id WHERE p.author_id=$1 AND p.public_state='published' AND e.read_at IS NOT NULL AND e.actor_id IS NOT NULL AND e.actor_id<>p.author_id) reads),
 (SELECT count(*) FROM (SELECT DISTINCT e.actor_id,e.post_id FROM community_feed_exposures e JOIN community_posts p ON p.id=e.post_id WHERE p.author_id=$1 AND p.public_state='published' AND e.read_at IS NOT NULL AND e.actor_id IS NOT NULL AND e.actor_id<>p.author_id AND e.read_at>=$2) reads),
 (SELECT count(*) FROM (SELECT DISTINCT a.user_id,a.post_id FROM community_source_adoptions a JOIN community_posts p ON p.id=a.post_id JOIN commands cmd ON ` + communitySubstantiveCommand + ` WHERE p.author_id=$1 AND p.public_state='published' AND a.user_id<>p.author_id) starts),
 (SELECT count(*) FROM (SELECT DISTINCT a.user_id,a.post_id FROM community_source_adoptions a JOIN community_posts p ON p.id=a.post_id JOIN commands cmd ON ` + communitySubstantiveCommand + ` WHERE p.author_id=$1 AND p.public_state='published' AND a.user_id<>p.author_id AND cmd.created_at>=$2) starts)`
	var lifetime, recent community.PopularityEvidence
	err := q.QueryRow(ctx, query, userID, since).Scan(&lifetime.Likes, &recent.Likes, &lifetime.Reads, &recent.Reads, &lifetime.Starts, &recent.Starts)
	if err != nil {
		return community.Popularity{}, err
	}
	return community.PopularityOf(lifetime, recent), nil
}
