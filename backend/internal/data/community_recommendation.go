package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/community"
	"orafo/internal/domain"
)

// Only successful, non-undone content changes made by the adopting account
// qualify. The source-copy command has no changes and never qualifies by itself.
// The query projects a boolean/timestamp, never private project contents.
const communitySubstantiveCommand = `
 cmd.actor_id=a.user_id AND cmd.project_id=a.project_id
 AND cmd.created_at>=a.created_at AND cmd.undone_by IS NULL
 AND EXISTS(SELECT 1 FROM jsonb_array_elements(cmd.changes) change WHERE
   (change->>'resourceType'='entity'
    AND btrim(COALESCE(change->'after'->>'content',''))<>''
    AND btrim(COALESCE(change->'after'->>'content','')) IS DISTINCT FROM btrim(COALESCE(change->'before'->>'content','')))
   OR (change->>'resourceType'='take' AND change->'after'->>'selected'='true'
       AND COALESCE(change->'before'->>'selected','false')<>'true'))`

// communityRecommendationSignals groups quality by the fixed main-content
// identity. Migration 089 fixes the main content for a post for its whole life;
// contentGeneration is therefore always 1, while approved description revisions
// share the same exposure cohort. It must not use visibility_generation, which
// changes during withdrawal and is an access-control fence rather than identity.
func (s *Store) communityRecommendationSignals(ctx context.Context, p Principal, viewer *community.Viewer, candidates []community.Candidate, scene string) ([]community.Candidate, error) {
	if len(candidates) == 0 {
		return candidates, nil
	}
	now := time.Now().UTC()
	ids := make([]string, 0, len(candidates))
	for i := range candidates {
		ids = append(ids, candidates[i].ID)
		candidates[i].ContentGeneration = 1
		candidates[i].Exposures, candidates[i].Reads, candidates[i].Likes, candidates[i].Bookmarks, candidates[i].Reuses = 0, 0, 0, 0, 0
	}
	query := `WITH cohort AS (
 SELECT e.token,e.post_id,e.actor_id,e.exposed_at,e.read_at
 FROM community_feed_exposures e JOIN community_posts post ON post.id=e.post_id
 WHERE e.post_id=ANY($1::uuid[]) AND e.scene=$2 AND e.actor_id IS NOT NULL
 AND e.actor_id<>post.author_id AND e.exposed_at>=$3 AND e.exposed_at<=$4
 )
 SELECT e.post_id,count(DISTINCT e.actor_id),
 count(DISTINCT e.actor_id) FILTER(WHERE e.read_at>=e.exposed_at AND e.read_at<=e.exposed_at+interval '24 hours' AND e.read_at<=$4),
 count(DISTINCT e.actor_id) FILTER(WHERE EXISTS(SELECT 1 FROM community_quality_actions action
  JOIN community_post_likes edge ON edge.user_id=action.user_id AND edge.post_id=action.post_id AND edge.active
  WHERE action.exposure_token=e.token AND action.user_id=e.actor_id AND action.post_id=e.post_id
  AND action.kind='like' AND action.active AND action.qualified
  AND action.occurred_at>=e.exposed_at AND action.occurred_at<=e.exposed_at+interval '24 hours' AND action.occurred_at<=$4
  AND action.state_at>=action.occurred_at AND action.state_at<=$4)),
 count(DISTINCT e.actor_id) FILTER(WHERE EXISTS(SELECT 1 FROM community_quality_actions action
  JOIN community_bookmarks edge ON edge.user_id=action.user_id AND edge.post_id=action.post_id AND edge.active
  WHERE action.exposure_token=e.token AND action.user_id=e.actor_id AND action.post_id=e.post_id
  AND action.kind='bookmark' AND action.active AND action.qualified
  AND action.occurred_at>=e.exposed_at AND action.occurred_at<=e.exposed_at+interval '24 hours' AND action.occurred_at<=$4
  AND action.state_at>=action.occurred_at AND action.state_at<=$4)),
 count(DISTINCT e.actor_id) FILTER(WHERE EXISTS(SELECT 1 FROM community_quality_actions action
  JOIN community_source_adoptions a ON a.user_id=action.user_id AND a.post_id=action.post_id AND a.exposure_token=action.exposure_token
  JOIN commands cmd ON ` + communitySubstantiveCommand + `
  WHERE action.exposure_token=e.token AND action.user_id=e.actor_id AND action.post_id=e.post_id
  AND action.kind='reuse' AND action.active AND action.qualified
  AND action.occurred_at>=e.exposed_at AND action.occurred_at<=e.exposed_at+interval '24 hours'
  AND action.state_at>=action.occurred_at AND action.state_at<=e.exposed_at+interval '24 hours' AND action.state_at<=$4
  AND cmd.created_at<=e.exposed_at+interval '24 hours' AND cmd.created_at<=$4))
 FROM cohort e GROUP BY e.post_id`
	rows, err := s.Pool.Query(ctx, query, ids, scene, now.Add(-community.QualityWindow), now)
	if err != nil {
		return nil, err
	}
	counts := map[string]community.QualityCounts{}
	for rows.Next() {
		var id string
		var value community.QualityCounts
		if err = rows.Scan(&id, &value.Exposures, &value.Reads, &value.Likes, &value.Bookmarks, &value.Reuses); err != nil {
			rows.Close()
			return nil, err
		}
		counts[id] = value
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range candidates {
		value := counts[candidates[i].ID]
		candidates[i].Exposures, candidates[i].Reads, candidates[i].Likes = value.Exposures, value.Reads, value.Likes
		candidates[i].Bookmarks, candidates[i].Reuses = value.Bookmarks, value.Reuses
	}
	if viewer == nil || p.UserID == "" || !viewer.Personalized {
		return candidates, nil
	}
	if err = s.communityRecommendationInterest(ctx, p, viewer, now); err != nil {
		return nil, err
	}
	return candidates, nil
}

func (s *Store) communityRecommendationInterest(ctx context.Context, p Principal, viewer *community.Viewer, now time.Time) error {
	var reset time.Time
	var revision int64
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT reset_at,personalization_revision,document FROM community_preferences WHERE user_id=$1`, p.UserID).Scan(&reset, &revision, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	prefs := domain.DecodeRow(raw)
	if enabled, ok := prefs["personalized"].(bool); ok && !enabled {
		viewer.Personalized, viewer.Topics, viewer.Styles = false, map[string]float64{}, map[string]float64{}
		viewer.AuthorExposures = map[string]int{}
		return nil
	}
	start := now.Add(-community.InterestWindow)
	if reset.After(start) {
		start = reset
	}
	// Current edge rows carry the original activation time. A reset is a durable
	// lower bound: a replayed old edge cannot become a new personal preference.
	query := `WITH evidence AS (
 SELECT post_id,NULL::timestamptz read_at,created_at like_at,NULL::timestamptz bookmark_at,NULL::timestamptz reuse_at
 FROM community_post_likes WHERE user_id=$1 AND active AND created_at>=$2 AND created_at<=$3
 UNION ALL SELECT post_id,NULL,NULL,created_at,NULL FROM community_bookmarks
 WHERE user_id=$1 AND active AND created_at>=$2 AND created_at<=$3
 UNION ALL SELECT e.post_id,e.read_at,NULL,NULL,NULL FROM community_feed_exposures e
 JOIN community_feed_sessions session ON session.id=e.session_id
 WHERE e.actor_id=$1 AND e.exposed_at IS NOT NULL AND e.read_at>=$2 AND e.read_at<=$3
 AND e.read_at>=e.exposed_at AND e.read_at<=e.exposed_at+interval '24 hours'
 AND session.personalization_revision=$4 AND session.created_at>=$2
 UNION ALL SELECT a.post_id,NULL,NULL,NULL,min(cmd.created_at) FROM community_source_adoptions a
 JOIN commands cmd ON ` + communitySubstantiveCommand + `
 WHERE a.user_id=$1 AND a.created_at>=$2 AND cmd.created_at<=$3 GROUP BY a.post_id,a.operation_id
 )
 SELECT post.id,COALESCE(post.public_document->'tags','[]'::jsonb),max(e.read_at),max(e.like_at),max(e.bookmark_at),max(e.reuse_at)
 FROM evidence e JOIN community_posts post ON post.id=e.post_id
 WHERE post.public_state='published' AND post.author_id<>$1
 AND NOT EXISTS(SELECT 1 FROM community_blocks b WHERE b.active AND
 ((b.user_id=$1 AND b.target_id=post.author_id) OR(b.target_id=$1 AND b.user_id=post.author_id)))
 GROUP BY post.id`
	rows, err := s.Pool.Query(ctx, query, p.UserID, start, now, revision)
	if err != nil {
		return err
	}
	evidence := []community.InterestEvidence{}
	for rows.Next() {
		entry := community.InterestEvidence{PersonalizationRevision: revision}
		var tags []byte
		if err = rows.Scan(&entry.PostID, &tags, &entry.ReadAt, &entry.LikedAt, &entry.BookmarkedAt, &entry.ReusedAt); err != nil {
			rows.Close()
			return err
		}
		if err = json.Unmarshal(tags, &entry.Topics); err != nil {
			rows.Close()
			return err
		}
		evidence = append(evidence, entry)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	viewer.Topics, viewer.Styles = community.BuildInterest(evidence, communityStrings(prefs["topics"]), nil, now, revision)
	viewer.AuthorExposures = map[string]int{}
	noveltyStart := now.Add(-community.QualityWindow)
	if reset.After(noveltyStart) {
		noveltyStart = reset
	}
	rows, err = s.Pool.Query(ctx, `SELECT post.author_id,count(DISTINCT e.post_id)
 FROM community_feed_exposures e JOIN community_feed_sessions session ON session.id=e.session_id
 JOIN community_posts post ON post.id=e.post_id
 WHERE e.actor_id=$1 AND e.exposed_at>=$2 AND e.exposed_at<=$3
 AND session.personalization_revision=$4 AND session.created_at>=$2
 GROUP BY post.author_id`, p.UserID, noveltyStart, now, revision)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var author string
		var count int
		if err = rows.Scan(&author, &count); err != nil {
			return err
		}
		viewer.AuthorExposures[author] = count
	}
	return rows.Err()
}
