package data

import (
	"context"
	"testing"
	"time"

	"orafo/internal/community"
	"orafo/internal/domain"
)

type recommendationPGFixture struct {
	s                     *Store
	p                     Principal
	project               domain.Project
	post, author, session string
	now                   time.Time
}

func recommendationFixture(t *testing.T) recommendationPGFixture {
	t.Helper()
	s, p, project := fixture(t)
	f := recommendationPGFixture{s: s, p: p, project: project, post: domain.ID(), author: domain.ID(), session: domain.ID(), now: time.Now().UTC()}
	ctx := context.Background()
	queries := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users(id,name,password_hash)VALUES($1,'public-author','unused')`, []any{f.author}},
		{`INSERT INTO community_profiles(user_id,handle,display_name)VALUES($1,'public-author','公开作者')`, []any{f.author}},
		{`INSERT INTO community_posts(id,author_id,revision,published_revision,state,public_state,document,public_document,content_digest,first_published_at)
 VALUES($1,$2,2,2,'published','published',$3,$3,'fixed-body',$4)`, []any{f.post, f.author, communityJSON(domain.Row{"title": "公开作品", "format": "text", "tags": []string{"film"}, "body": "固定内容"}), f.now.Add(-3 * time.Hour)}},
		{`INSERT INTO community_publication_grants(post_id)VALUES($1)`, []any{f.post}},
		{`INSERT INTO community_preferences(user_id,personalization_revision,reset_at,document)VALUES($1,1,$2,'{"personalized":true,"topics":[]}')`, []any{p.UserID, f.now.Add(-4 * time.Hour)}},
		{`INSERT INTO community_feed_sessions(id,user_id,query_hash,personalization_revision,items,expires_at,created_at)VALUES($1,$2,'test',1,'[]',$3,$4)`, []any{f.session, p.UserID, f.now.Add(time.Hour), f.now.Add(-3 * time.Hour)}},
	}
	for _, query := range queries {
		if _, err := s.Pool.Exec(ctx, query.query, query.args...); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f recommendationPGFixture) exposure(t *testing.T, actor, scene string, revision int64, exposed, read time.Time) string {
	t.Helper()
	token, session := domain.ID(), domain.ID()
	ctx := context.Background()
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO community_feed_sessions(id,user_id,query_hash,personalization_revision,items,expires_at,created_at)VALUES($1,$2,'test',1,'[]',$3,$4)`, session, actor, f.now.Add(time.Hour), exposed.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	var readAt any
	if !read.IsZero() {
		readAt = read
	}
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO community_feed_exposures(token,session_id,post_id,post_revision,actor_id,scene,exposed_at,read_at,created_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, token, session, f.post, revision, actor, scene, exposed, readAt, exposed.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	return token
}

func (f recommendationPGFixture) signals(t *testing.T, viewer *community.Viewer, scene string) community.Candidate {
	t.Helper()
	candidates, err := f.s.communityRecommendationSignals(context.Background(), f.p, viewer, []community.Candidate{{ID: f.post, AuthorID: f.author, PublishedAt: f.now.Add(-3 * time.Hour), ContentGeneration: 1}}, scene)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("got %d candidates", len(candidates))
	}
	return candidates[0]
}

func (f recommendationPGFixture) relation(t *testing.T, operation, token string, revision int64) {
	t.Helper()
	_, err := f.s.CommunityMutation(context.Background(), f.p, operation, f.post, CommunityRequest{
		ClientMutationID: domain.ID(), ExpectedStateRevision: revision, ExposureToken: token,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCommunityRecommendationPGQualityUsesSameSceneWindowAndFixedContent(t *testing.T) {
	f := recommendationFixture(t)
	ctx := context.Background()
	f.exposure(t, f.p.UserID, "explore", 1, f.now.Add(-2*time.Hour), f.now.Add(-time.Hour))
	token := f.exposure(t, f.p.UserID, "explore", 2, f.now.Add(-90*time.Minute), f.now.Add(-time.Hour))
	// The same actor is one denominator vote even across approved description revisions.
	f.exposure(t, f.author, "explore", 2, f.now.Add(-time.Hour), f.now.Add(-time.Minute))
	other := domain.ID()
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash)VALUES($1,'other-viewer','unused')`, other); err != nil {
		t.Fatal(err)
	}
	f.exposure(t, other, "home", 2, f.now.Add(-time.Hour), f.now.Add(-time.Minute))
	f.exposure(t, other, "explore", 1, f.now.Add(-8*24*time.Hour), f.now.Add(-7*24*time.Hour))
	f.relation(t, "like.put", token, 0)
	f.relation(t, "bookmark.put", token, 0)
	got := f.signals(t, &community.Viewer{}, "explore")
	if got.Exposures != 1 || got.Reads != 1 || got.Likes != 1 || got.Bookmarks != 1 || got.Reuses != 0 {
		t.Fatalf("wrong cohort: %#v", got)
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE community_posts SET revision=3,published_revision=3,public_document=jsonb_set(public_document,'{title}','"纠正标题"') WHERE id=$1`, f.post); err != nil {
		t.Fatal(err)
	}
	again := f.signals(t, &community.Viewer{}, "explore")
	if again.Exposures != got.Exposures || again.Likes != got.Likes || again.Bookmarks != got.Bookmarks {
		t.Fatalf("description revision reset quality: before=%#v after=%#v", got, again)
	}
	f.relation(t, "bookmark.delete", "", 1)
	if cancelled := f.signals(t, &community.Viewer{}, "explore"); cancelled.Bookmarks != 0 {
		t.Fatal("cancelled bookmark remained in numerator")
	}
	if otherScene := f.signals(t, &community.Viewer{}, "detail"); otherScene.Exposures != 0 || otherScene.Likes != 0 {
		t.Fatalf("other scene numerator mixed in: %#v", otherScene)
	}
}

func TestCommunityRecommendationPGReuseRequiresSubstantiveSavedCommand(t *testing.T) {
	f := recommendationFixture(t)
	ctx := context.Background()
	token := f.exposure(t, f.p.UserID, "explore", 1, f.now.Add(-2*time.Hour), time.Time{})
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO community_source_adoptions(user_id,operation_id,post_id,post_revision,project_id,description_hash,created_at,exposure_token)VALUES($1,$2,$3,1,$4,'source-description',$5,$6)`, f.p.UserID, domain.ID(), f.post, f.project.ID, f.now.Add(-time.Hour), token); err != nil {
		t.Fatal(err)
	}
	entity := domain.ID()
	create := envelope(f.p, f.project, "entity.create", domain.Row{"id": entity, "type": "note", "title": "空副本", "content": ""}, nil, nil)
	if _, err := f.s.Execute(ctx, f.p, create); err != nil {
		t.Fatal(err)
	}
	rename := envelope(f.p, f.project, "entity.update", domain.Row{"id": entity, "title": "只是改名"}, []string{entity}, map[string]int64{entity: 1})
	if _, err := f.s.Execute(ctx, f.p, rename); err != nil {
		t.Fatal(err)
	}
	if got := f.signals(t, &community.Viewer{}, "explore"); got.Reuses != 0 {
		t.Fatal("empty copy or title edit counted as reuse")
	}
	edit := envelope(f.p, f.project, "entity.update", domain.Row{"id": entity, "content": "用户实际写下自己的创作内容"}, []string{entity}, map[string]int64{entity: 2})
	if _, err := f.s.Execute(ctx, f.p, edit); err != nil {
		t.Fatal(err)
	}
	if got := f.signals(t, &community.Viewer{}, "explore"); got.Reuses != 1 {
		t.Fatal("substantive saved content was not counted")
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1`, edit.CommandID, rename.CommandID); err != nil {
		t.Fatal(err)
	}
	if got := f.signals(t, &community.Viewer{}, "explore"); got.Reuses != 0 {
		t.Fatal("undone substantive change remained qualified")
	}
}

func TestCommunityRecommendationPGResetCannotRebuildHistoryFromLateReceipt(t *testing.T) {
	f := recommendationFixture(t)
	ctx := context.Background()
	token := f.exposure(t, f.p.UserID, "explore", 1, f.now.Add(-2*time.Hour), f.now.Add(-time.Hour))
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO community_bookmarks(user_id,post_id,active,created_at)VALUES($1,$2,true,$3)`, f.p.UserID, f.post, f.now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	viewer := community.Viewer{Personalized: true}
	f.signals(t, &viewer, "explore")
	if viewer.Topics["film"] <= 0 || viewer.AuthorExposures[f.author] != 1 {
		t.Fatalf("live community evidence missing: %#v", viewer)
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE community_preferences SET personalization_revision=2,reset_at=clock_timestamp() WHERE user_id=$1`, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	// Receiving an old session's reading after reset must not make it new evidence.
	if _, err := f.s.Pool.Exec(ctx, `UPDATE community_feed_exposures SET read_at=clock_timestamp() WHERE token=$1`, token); err != nil {
		t.Fatal(err)
	}
	viewer = community.Viewer{Personalized: true}
	f.signals(t, &viewer, "explore")
	if len(viewer.Topics) != 0 || len(viewer.AuthorExposures) != 0 {
		t.Fatalf("reset resurrected old personal evidence: %#v", viewer)
	}
	// Public anonymous quality remains useful and does not restore the private profile.
	if got := f.signals(t, &community.Viewer{}, "explore"); got.Exposures != 1 {
		t.Fatal("profile clearing accidentally erased anonymous quality cohort")
	}
}

func TestCommunityRecommendationPGActionCannotCreditTwoScenes(t *testing.T) {
	f := recommendationFixture(t)
	token := f.exposure(t, f.p.UserID, "explore", 1, f.now.Add(-2*time.Hour), time.Time{})
	f.exposure(t, f.p.UserID, "home", 2, f.now.Add(-time.Hour), time.Time{})
	// An explicit earlier receipt wins over a newer exposure in another scene.
	// A nearest-time heuristic would incorrectly credit home here.
	f.relation(t, "like.put", token, 0)
	f.relation(t, "bookmark.put", token, 0)
	exact := f.signals(t, &community.Viewer{}, "explore")
	other := f.signals(t, &community.Viewer{}, "home")
	if other.Exposures != 1 || other.Likes != 0 || other.Bookmarks != 0 {
		t.Fatalf("other scene stole the same action: %#v", other)
	}
	if exact.Exposures != 1 || exact.Likes != 1 || exact.Bookmarks != 1 {
		t.Fatalf("explicit receipt lost its attributed action: %#v", exact)
	}
}
