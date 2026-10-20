package community

import (
	"math"
	"testing"
	"time"
)

func TestPopularityUsesOnlyOtherPeoplesActions(t *testing.T) {
	got := PopularityOf(PopularityEvidence{Likes: 2, Reads: 3, Starts: 1}, PopularityEvidence{Likes: 1, Reads: 1, Starts: 0})
	if got.Value != 2*PopularityLikeWeight+3*PopularityReadWeight+PopularityStartWeight {
		t.Fatalf("lifetime = %d", got.Value)
	}
	if got.Recent != PopularityLikeWeight+PopularityReadWeight {
		t.Fatalf("recent = %d", got.Recent)
	}
	if got.Value != 17 || got.Recent != 4 {
		t.Fatalf("weights drifted: %+v", got)
	}
}

func TestPopularityRejectsNegativeAndInflatedRecentCounts(t *testing.T) {
	got := PopularityOf(PopularityEvidence{Likes: -4, Reads: 1}, PopularityEvidence{Likes: 9, Reads: 4, Starts: 2})
	if got.Value != 1 || got.Recent != 1 || got.Likes != 0 || got.Reads != 1 || got.RecentLikes != 0 || got.RecentReads != 1 || got.RecentStarts != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestPopularitySaturatesInsteadOfWrapping(t *testing.T) {
	got := PopularityOf(PopularityEvidence{Likes: math.MaxInt64}, PopularityEvidence{})
	if got.Value != math.MaxInt64 {
		t.Fatalf("wrapped: %d", got.Value)
	}
}

func TestOrderByPopularityPrefersRecentThenLifetimeThenNewer(t *testing.T) {
	now := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	candidates := []Candidate{
		{ID: "b", PublishedAt: now},
		{ID: "a", PublishedAt: now.Add(-time.Hour)},
		{ID: "c", PublishedAt: now.Add(-2 * time.Hour)},
		{ID: "d", PublishedAt: now},
	}
	scores := map[string]Popularity{
		"a": {Value: 30, Recent: 1},
		"b": {Value: 3, Recent: 3},
		"c": {Value: 100, Recent: 1},
		"d": {Value: 3, Recent: 3},
	}
	ordered := OrderByPopularity(candidates, scores)
	got := make([]string, len(ordered))
	for i, item := range ordered {
		got[i] = item.ID
		if item.Reason != "近7日人气" {
			t.Fatalf("reason %s", item.Reason)
		}
	}
	want := []string{"d", "b", "c", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
}
