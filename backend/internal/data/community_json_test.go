package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestCommunityJSONSourceNumbersKeepTheirOriginalIntegerValue(t *testing.T) {
	// A private source projection must preserve PostgreSQL bigint values rather
	// than round them while preparing its independent public-distribution gate.
	raw := []byte(`{"id":"source-id","size":9007199254740993,"generation":9007199254740995,"recordRevision":9223372036854775807,"conditions":{"public":false}}`)
	row := communityDecodeJSON(raw)
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	for _, integer := range []string{"9007199254740993", "9007199254740995", "9223372036854775807"} {
		if !strings.Contains(string(b), integer) {
			t.Fatal("raw source JSON integer changed", integer, string(b))
		}
	}
	if domain.String(row, "id") != "source-id" || domain.DecodeRow(row["conditions"])["public"] != false {
		t.Fatal("source object shape was lost", row)
	}
}

func TestCommunityPGOriginalReceiptDoesNotRoundLargeRevisionAfterLaterChanges(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	initial := CommunityRequest{ClientMutationID: domain.ID(), Handle: "large-receipt", DisplayName: "大版本原回执"}
	if _, err := s.CommunityMutation(ctx, p, "profile", "", initial, false); err != nil {
		t.Fatal(err)
	}
	const before int64 = 9007199254740992
	if _, err := s.Pool.Exec(ctx, `UPDATE community_profiles SET revision=$2 WHERE user_id=$1`, p.UserID, before); err != nil {
		t.Fatal(err)
	}
	in := initial
	in.ClientMutationID, in.ExpectedRevision, in.DisplayName = domain.ID(), before, "原命令更新"
	first, err := s.CommunityMutation(ctx, p, "profile", "", in, false)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal := func(receipt domain.Row) {
		t.Helper()
		b, err := json.Marshal(receipt)
		if err != nil || !strings.Contains(string(b), `"revision":9007199254740993`) || domain.String(receipt, "mutationId") != in.ClientMutationID {
			t.Fatal("original command receipt changed its exact identity or revision", string(b), err)
		}
	}
	assertOriginal(first)
	later := in
	later.ClientMutationID, later.ExpectedRevision, later.DisplayName = domain.ID(), before+1, "后续新资料"
	if _, err = s.CommunityMutation(ctx, p, "profile", "", later, false); err != nil {
		t.Fatal(err)
	}
	replayed, err := s.CommunityMutation(ctx, p, "profile", "", in, false)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal(replayed)
	found, err := s.CommunityReceipt(ctx, p, in.ClientMutationID)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginal(found)
}

func TestCommunityPGFeedKeepsExactPostAndPreferenceRevisions(t *testing.T) {
	f := recommendationFixture(t)
	ctx := context.Background()
	const revision int64 = 9007199254740993
	if _, err := f.s.Pool.Exec(ctx, `UPDATE community_posts SET revision=$2,published_revision=$2 WHERE id=$1`, f.post, revision); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE community_preferences SET personalization_revision=$2 WHERE user_id=$1`, f.p.UserID, revision); err != nil {
		t.Fatal(err)
	}
	second := domain.ID()
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO community_posts(id,author_id,revision,published_revision,state,public_state,document,public_document,content_digest,first_published_at)
 SELECT $2,author_id,revision,published_revision,state,public_state,document,public_document,'second-distinct-content',first_published_at FROM community_posts WHERE id=$1`, f.post, second); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO community_publication_grants(post_id) VALUES($1)`, second); err != nil {
		t.Fatal(err)
	}
	query := CommunityQuery{Tab: "popular", Scene: "explore", Limit: 1}
	page, err := f.s.CommunityFeed(ctx, f.p, query)
	if err != nil {
		t.Fatal(err)
	}
	var frozenPreference, exposedPost int64
	if err = f.s.Pool.QueryRow(ctx, `SELECT s.personalization_revision,e.post_revision FROM community_feed_sessions s JOIN community_feed_exposures e ON e.session_id=s.id WHERE s.id=$1`, domain.String(page, "sessionId")).Scan(&frozenPreference, &exposedPost); err != nil {
		t.Fatal(err)
	}
	if frozenPreference != revision || exposedPost != revision {
		t.Fatalf("feed identities rounded: preference=%d post=%d expected=%d", frozenPreference, exposedPost, revision)
	}
	query.Cursor = domain.String(page, "nextCursor")
	if query.Cursor == "" {
		t.Fatal("fixture must leave a real second page")
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE community_preferences SET personalization_revision=personalization_revision+1 WHERE user_id=$1`, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.CommunityFeed(ctx, f.p, query); err == nil {
		t.Fatal("a different exact preference revision reused the old feed cursor")
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE community_preferences SET personalization_revision=$2 WHERE user_id=$1`, f.p.UserID, revision); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.CommunityFeed(ctx, f.p, query); err != nil {
		t.Fatal("the exact original preference revision must reopen the original cursor", err)
	}
}
