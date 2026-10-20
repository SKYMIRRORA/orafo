package community

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"
)

func policyNow() time.Time               { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
func timePtr(value time.Time) *time.Time { return &value }
func closeScore(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-10 {
		t.Fatalf("score got %.15f, want %.15f", got, want)
	}
}

func TestBuildInterestUsesCurrentHighestEvidenceAndDeletionGeneration(t *testing.T) {
	now := policyNow()
	evidence := []InterestEvidence{
		{PostID: "one", Topics: []string{"film", "film"}, StyleTags: []string{"noir"}, ReadAt: timePtr(now), LikedAt: timePtr(now), BookmarkedAt: timePtr(now), PersonalizationRevision: 2},
		// A replay of the same work must not add another three votes.
		{PostID: "one", Topics: []string{"film"}, StyleTags: []string{"noir"}, BookmarkedAt: timePtr(now), PersonalizationRevision: 2},
		{PostID: "decayed", Topics: []string{"film"}, ReusedAt: timePtr(now.Add(-InterestHalfLife)), PersonalizationRevision: 2},
		{PostID: "deleted-generation", Topics: []string{"private-old-preference"}, ReusedAt: timePtr(now), PersonalizationRevision: 1},
		{PostID: "future", Topics: []string{"future"}, ReusedAt: timePtr(now.Add(time.Second)), PersonalizationRevision: 2},
		{PostID: "expired", Topics: []string{"expired"}, ReusedAt: timePtr(now.Add(-InterestWindow - time.Second)), PersonalizationRevision: 2},
	}
	topics, styles := BuildInterest(evidence, []string{"chosen", "chosen"}, nil, now, 2)
	closeScore(t, topics["film"], 5)
	closeScore(t, styles["noir"], 3)
	closeScore(t, topics["chosen"], 1)
	if len(topics) != 2 {
		t.Fatalf("stale/future evidence survived: %#v", topics)
	}
	// Removing the bookmark leaves the current lower-weight reading evidence.
	evidence[0].BookmarkedAt, evidence[0].LikedAt = nil, nil
	topics, _ = BuildInterest(evidence[:1], nil, nil, now, 2)
	closeScore(t, topics["film"], .5)
}

func TestInterestAffinityMissingGroupAndInvalidWeights(t *testing.T) {
	candidate := Candidate{Topics: []string{"film", "film"}, StyleTags: []string{"noir"}}
	closeScore(t, InterestAffinity(Viewer{Topics: map[string]float64{"film": 3}}, candidate), 1)
	closeScore(t, InterestAffinity(Viewer{Styles: map[string]float64{"other": 1}}, candidate), 0)
	closeScore(t, InterestAffinity(Viewer{}, candidate), .5)
	closeScore(t, InterestAffinity(Viewer{Topics: map[string]float64{"film": -1, "bad": math.NaN()}}, candidate), .5)
	closeScore(t, InterestAffinity(Viewer{Topics: map[string]float64{"film": 1}, Styles: map[string]float64{"other": 1}}, candidate), .65)
}

func TestQualityScoreUsesSmoothedRatesAndBounds(t *testing.T) {
	closeScore(t, QualityScore(QualityCounts{}, DefaultQualityPriors), 1.0/3)
	counts := QualityCounts{Exposures: 100, Reads: 30, Likes: 10, Bookmarks: 5, Reuses: 2}
	want := .45*((5+50*.04)/150/(3*.04)) + .30*((2+50*.01)/150/(3*.01)) +
		.15*((10+50*.08)/150/(3*.08)) + .10*((30+50*.2)/150/(3*.2))
	closeScore(t, QualityScore(counts, DefaultQualityPriors), want)
	got := QualityScore(QualityCounts{Exposures: 1, Reads: 500, Likes: 500, Bookmarks: 500, Reuses: 500}, DefaultQualityPriors)
	if got < 0 || got > 1 {
		t.Fatalf("unbounded quality %v", got)
	}
	closeScore(t, QualityScore(QualityCounts{Exposures: -10, Likes: -4}, DefaultQualityPriors), 1.0/3)
}

func TestRankScoreAndDisabledPersonalization(t *testing.T) {
	now := policyNow()
	candidate := Candidate{AuthorID: "a", Topics: []string{"film"}, PublishedAt: now.Add(-72 * time.Hour), Followed: true}
	viewer := Viewer{Personalized: true, Topics: map[string]float64{"film": 1}, AuthorExposures: map[string]int{"a": 3}}
	score := RankScore(candidate, viewer, now)
	closeScore(t, score.Relevance, 1)
	closeScore(t, score.Freshness, .5)
	closeScore(t, score.Follow, 1)
	closeScore(t, score.Novelty, .25)
	closeScore(t, score.Total, .45+.25/3+.15*.5+.10+.05*.25)
	viewer.Personalized = false
	disabled := RankScore(candidate, viewer, now)
	viewer.Topics, viewer.Styles = map[string]float64{"different": 1000}, map[string]float64{"different": 1000}
	viewer.FollowedAuthors, viewer.AuthorExposures = map[string]bool{"a": true}, map[string]int{"a": 100000}
	candidate.Followed = false
	if got := RankScore(candidate, viewer, now); got != disabled {
		t.Fatalf("disabled score used history: %#v vs %#v", got, disabled)
	}
	closeScore(t, disabled.Relevance, 0)
	closeScore(t, disabled.Follow, 0)
	closeScore(t, disabled.Total, (.25/3+.15*.5+.05)/.45)
}

func makeCandidate(id, author string, now time.Time, source RecallSource, topics ...string) Candidate {
	return Candidate{ID: id, AuthorID: author, PublishedAt: now, ContentGeneration: 1, RecallSource: source, Topics: topics}
}

func TestSelectFeedCandidatesDeterministicExplorationAndDiversity(t *testing.T) {
	now := policyNow()
	viewer := Viewer{Personalized: true, Topics: map[string]float64{"film": 1}}
	candidates := []Candidate{}
	for i := 0; i < 45; i++ {
		candidates = append(candidates, makeCandidate(fmt.Sprintf("a-%02d", i), fmt.Sprintf("regular-%d", i), now, RecallInterest, "film"))
	}
	for i := 0; i < 12; i++ {
		candidates = append(candidates, makeCandidate(fmt.Sprintf("new-%02d", i), fmt.Sprintf("new-author-%d", i), now, RecallNew, "film"))
	}
	for i := 0; i < 30; i++ {
		candidates = append(candidates, makeCandidate(fmt.Sprintf("cross-%02d", i), fmt.Sprintf("cross-author-%d", i), now, RecallQuality, fmt.Sprintf("theme-%d", i%6)))
	}
	options := FeedOptions{Now: now, Seed: "fixed-seed", Limit: 40}
	got := SelectFeedCandidates(candidates, viewer, options)
	if len(got) != 40 {
		t.Fatalf("got %d items", len(got))
	}
	for _, position := range []int{16, 17, 36, 37} {
		if got[position].Reason != "new" || !hasSource(got[position].Candidate, RecallNew) {
			t.Fatalf("no related new-work slot at %d: %#v", position, got[position])
		}
	}
	for _, position := range []int{18, 19, 38, 39} {
		if got[position].Reason != "explore" || InterestAffinity(viewer, got[position].Candidate) >= .5 {
			t.Fatalf("no cross-interest slot at %d: %#v", position, got[position])
		}
	}
	for start := 0; start < 40; start += 20 {
		themes := map[string]bool{}
		for _, item := range got[start : start+20] {
			for _, topic := range item.Topics {
				themes[topic] = true
			}
		}
		if len(themes) < 4 {
			t.Fatalf("missing available topic diversity: %#v", themes)
		}
	}
	for left, right := 0, len(candidates)-1; left < right; left, right = left+1, right-1 {
		candidates[left], candidates[right] = candidates[right], candidates[left]
	}
	if again := SelectFeedCandidates(candidates, viewer, options); !reflect.DeepEqual(got, again) {
		t.Fatal("same seed and candidates changed frozen order when input ordering changed")
	}
	options.Seed = "another-seed"
	changed := SelectFeedCandidates(candidates, viewer, options)
	if got[18].ID == changed[18].ID && got[19].ID == changed[19].ID {
		t.Fatal("exploration did not use the session seed")
	}
}

func TestSelectFeedCandidatesCannotSpamAuthorOrRefreshDuplicateContent(t *testing.T) {
	now := policyNow()
	candidates := []Candidate{}
	for i := 0; i < 40; i++ {
		candidates = append(candidates, makeCandidate(fmt.Sprintf("spam-%02d", i), "spammer", now, RecallQuality, "film"))
	}
	for i := 0; i < 40; i++ {
		candidates = append(candidates, makeCandidate(fmt.Sprintf("other-%02d", i), fmt.Sprintf("author-%02d", i), now, RecallQuality, "film"))
	}
	candidates[40].ContentHash, candidates[41].ContentHash = "identical-media", "identical-media"
	candidates = append(candidates, candidates[42])
	future := makeCandidate("future", "future-author", now.Add(time.Hour), RecallNew, "film")
	candidates = append(candidates, future)
	got := SelectFeedCandidates(candidates, Viewer{Personalized: true}, FeedOptions{Now: now, Seed: "x", Limit: 40})
	ids, hashes := map[string]bool{}, map[string]bool{}
	previous := ""
	for start := 0; start < len(got); start += 20 {
		authors := map[string]int{}
		for _, item := range got[start:min(start+20, len(got))] {
			authors[item.AuthorID]++
			if ids[item.ID] || item.ID == "future" || item.AuthorID == previous || authors[item.AuthorID] > 2 {
				t.Fatalf("bad output at %s: %#v", item.ID, authors)
			}
			if item.ContentHash != "" && hashes[item.ContentHash] {
				t.Fatal("duplicate main content")
			}
			ids[item.ID], hashes[item.ContentHash], previous = true, true, item.AuthorID
		}
	}
}

func TestSelectFeedCandidatesDisabledRecallAndRouteLimits(t *testing.T) {
	now := policyNow()
	interest := makeCandidate("interest-only", "a", now, RecallInterest)
	following := makeCandidate("following-only", "b", now, RecallFollowing)
	shared := makeCandidate("shared", "c", now, RecallInterest)
	shared.RecallSources = []RecallSource{RecallQuality}
	got := SelectFeedCandidates([]Candidate{interest, following, shared}, Viewer{}, FeedOptions{Now: now})
	if len(got) != 1 || got[0].ID != "shared" {
		t.Fatalf("disabled feed used personal recall: %#v", got)
	}
	candidates := []Candidate{}
	for i := 0; i < 200; i++ {
		candidates = append(candidates, makeCandidate(fmt.Sprintf("quality-%03d", i), fmt.Sprintf("a-%03d", i), now, RecallQuality))
	}
	got = SelectFeedCandidates(candidates, Viewer{}, FeedOptions{Now: now})
	if len(got) != RecallLimit(RecallQuality) {
		t.Fatalf("quality route has %d instead of its 150-item budget", len(got))
	}
}

func rankedFixture(id, author string) RankedCandidate {
	return RankedCandidate{Candidate: Candidate{ID: id, AuthorID: author}}
}

func TestFillFeedPageRechecksPermissionsAndAuthorLimitsWhenRefilling(t *testing.T) {
	frozen := []RankedCandidate{rankedFixture("a1", "a"), rankedFixture("b1", "b"), rankedFixture("a2", "a")}
	for i := 0; i < 17; i++ {
		frozen = append(frozen, rankedFixture(fmt.Sprintf("withdrawn-%d", i), fmt.Sprintf("x-%d", i)))
	}
	frozen = append(frozen, rankedFixture("a3", "a"), rankedFixture("c1", "c"), rankedFixture("a4", "a"), rankedFixture("d1", "d"))
	page := FillFeedPage(frozen, 0, PageOptions{}, func(candidate Candidate) bool { return len(candidate.ID) < 4 })
	if len(page.Items) != 5 || page.NextIndex != len(frozen) || !page.Exhausted {
		t.Fatalf("unexpected page: %#v", page)
	}
	countA := 0
	for _, item := range page.Items {
		if item.AuthorID == "a" {
			countA++
		}
	}
	if countA != 2 {
		t.Fatalf("refilling crossed old page boundary and showed author A %d times", countA)
	}
	page = FillFeedPage(frozen, 0, PageOptions{PreviousAuthor: "a", Limit: 1}, func(Candidate) bool { return true })
	if len(page.Items) != 1 || page.Items[0].ID != "b1" || page.NextIndex != 2 {
		t.Fatalf("cross-page adjacent author not filtered: %#v", page)
	}
}

func TestPopularityPageKeepsSeveralWorksByTheSameAuthor(t *testing.T) {
	frozen := []RankedCandidate{
		{Candidate: Candidate{ID: "1", AuthorID: "a", ContentHash: "same"}},
		{Candidate: Candidate{ID: "2", AuthorID: "a", ContentHash: "same"}},
		{Candidate: Candidate{ID: "3", AuthorID: "a"}},
	}
	page := FillFeedPage(frozen, 0, PageOptions{Limit: 20, PreserveOrder: true}, func(Candidate) bool { return true })
	if len(page.Items) != 3 || page.Items[1].ID != "2" {
		t.Fatalf("popularity order was diversified: %#v", page.Items)
	}
	limited := FillFeedPage(frozen, 0, PageOptions{Limit: 20}, func(Candidate) bool { return true })
	if len(limited.Items) != 1 {
		t.Fatalf("recommendation page stopped applying author limits: %d", len(limited.Items))
	}
}

func TestFillFeedPageScanBudgetDoesNotReportFalseExhaustion(t *testing.T) {
	frozen := []RankedCandidate{}
	for i := 0; i < 101; i++ {
		frozen = append(frozen, rankedFixture(fmt.Sprintf("id-%03d", i), fmt.Sprintf("a-%03d", i)))
	}
	page := FillFeedPage(frozen, 0, PageOptions{}, func(candidate Candidate) bool { return candidate.ID == "id-100" })
	if len(page.Items) != 0 || page.Exhausted || page.NextIndex != 100 || page.Scanned != 100 {
		t.Fatalf("bad bounded-scan page: %#v", page)
	}
	page = FillFeedPage(frozen, page.NextIndex, PageOptions{}, func(Candidate) bool { return true })
	if len(page.Items) != 1 || !page.Exhausted || page.NextIndex != 101 {
		t.Fatalf("did not resume after consumed positions: %#v", page)
	}
	if unsafe := FillFeedPage(frozen, 0, PageOptions{}, nil); len(unsafe.Items) != 0 {
		t.Fatal("missing visibility checker was treated as public")
	}
}

func TestExposureEligibleRequiresContinuousForegroundVisibility(t *testing.T) {
	for _, test := range []struct {
		ratio            float64
		duration         time.Duration
		foreground, want bool
	}{
		{.5, time.Second, true, true}, {.499, time.Second, true, false}, {.9, time.Second - time.Nanosecond, true, false},
		{1, time.Second, false, false}, {math.NaN(), time.Second, true, false}, {1.1, time.Second, true, false},
	} {
		if got := ExposureEligible(test.ratio, test.duration, test.foreground); got != test.want {
			t.Errorf("ExposureEligible(%v,%v,%v)=%v", test.ratio, test.duration, test.foreground, got)
		}
	}
}

func exposureFixture() (Exposure, AttributedAction, AttributionScope) {
	now := policyNow()
	exposure := Exposure{ID: "receipt", UserID: "viewer", PostID: "post", AuthorID: "author", Scene: "square", FeedSessionID: "feed",
		PostRevision: 1, ContentGeneration: 1, PersonalizationRevision: 2, IssuedAt: now.Add(-3 * time.Hour), OccurredAt: now.Add(-2 * time.Hour),
		VisibleFraction: .5, VisibleFor: time.Second, Foreground: true, Signed: true}
	action := AttributedAction{ExposureID: exposure.ID, UserID: exposure.UserID, PostID: exposure.PostID, Scene: exposure.Scene,
		PostRevision: 1, ContentGeneration: 1, Kind: ActionBookmark, OccurredAt: now.Add(-time.Hour), Active: true}
	scope := AttributionScope{PostID: "post", Scene: "square", ContentGeneration: 1, Now: now, WindowStart: now.Add(-QualityWindow)}
	return exposure, action, scope
}

func TestValidateAttributionRejectsWrongIdentitySceneVersionAndWindow(t *testing.T) {
	validExposure, validAction, scope := exposureFixture()
	if err := ValidateAttribution(validExposure, validAction, scope); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		change func(*Exposure, *AttributedAction)
	}{
		{"unsigned", func(e *Exposure, a *AttributedAction) { e.Signed = false }},
		{"self", func(e *Exposure, a *AttributedAction) { e.AuthorID = e.UserID }},
		{"other-user", func(e *Exposure, a *AttributedAction) { a.UserID = "someone-else" }},
		{"other-scene", func(e *Exposure, a *AttributedAction) { a.Scene = "home" }},
		{"other-version", func(e *Exposure, a *AttributedAction) { a.PostRevision = 2 }},
		{"other-generation", func(e *Exposure, a *AttributedAction) { a.ContentGeneration = 2 }},
		{"expired-receipt", func(e *Exposure, a *AttributedAction) { e.IssuedAt = e.OccurredAt.Add(-25 * time.Hour) }},
		{"outside-exposure-cohort", func(e *Exposure, a *AttributedAction) {
			e.IssuedAt = scope.Now.Add(-9 * 24 * time.Hour)
			e.OccurredAt = e.IssuedAt.Add(time.Minute)
			a.OccurredAt = e.OccurredAt.Add(time.Minute)
		}},
		{"outside-attribution", func(e *Exposure, a *AttributedAction) {
			e.IssuedAt = scope.Now.Add(-49 * time.Hour)
			e.OccurredAt = scope.Now.Add(-48 * time.Hour)
			a.OccurredAt = scope.Now.Add(-time.Hour)
		}},
		{"before-exposure", func(e *Exposure, a *AttributedAction) { a.OccurredAt = e.OccurredAt.Add(-time.Second) }},
		{"future-action", func(e *Exposure, a *AttributedAction) { a.OccurredAt = scope.Now.Add(time.Second) }},
		{"future-state", func(e *Exposure, a *AttributedAction) { a.StateAt = scope.Now.Add(time.Second) }},
		{"unqualified-read", func(e *Exposure, a *AttributedAction) { a.Kind = ActionRead }},
		{"empty-copy", func(e *Exposure, a *AttributedAction) { a.Kind = ActionReuse }},
		{"unknown-kind", func(e *Exposure, a *AttributedAction) { a.Kind = "comment-count" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			exposure, action := validExposure, validAction
			test.change(&exposure, &action)
			if err := ValidateAttribution(exposure, action, scope); err == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
}

func TestAggregateQualitySameCohortAcrossApprovedDescriptionRevisions(t *testing.T) {
	exposure, action, scope := exposureFixture()
	second := exposure
	second.ID, second.UserID, second.PostRevision = "second-receipt", "second-user", 2
	secondAction := action
	secondAction.ExposureID, secondAction.UserID, secondAction.PostRevision = second.ID, second.UserID, second.PostRevision
	duplicate := exposure
	duplicate.ID = "repeat-same-user"
	duplicateAction := action
	duplicateAction.ExposureID = duplicate.ID
	foreign := second
	foreign.ID, foreign.ContentGeneration = "foreign-generation", 2
	foreignAction := secondAction
	foreignAction.ExposureID, foreignAction.ContentGeneration = foreign.ID, 2
	old := second
	old.ID, old.UserID, old.IssuedAt, old.OccurredAt = "old", "old-user", scope.Now.Add(-9*24*time.Hour), scope.Now.Add(-8*24*time.Hour)
	oldAction := secondAction
	oldAction.ExposureID, oldAction.UserID = old.ID, old.UserID
	got := AggregateQuality([]Exposure{exposure, second, duplicate, foreign, old}, []AttributedAction{action, secondAction, duplicateAction, foreignAction, oldAction}, scope)
	if got.Exposures != 2 || got.Bookmarks != 2 {
		t.Fatalf("mixed revisions/generations/cohorts: %#v", got)
	}
	// An undo projects current truth onto the original valid action. A delayed
	// consumer replay cannot bring back the old active event.
	undo := action
	undo.Active, undo.StateAt = false, scope.Now
	got = AggregateQuality([]Exposure{exposure, second}, []AttributedAction{undo, secondAction, action}, scope)
	if got.Bookmarks != 1 {
		t.Fatalf("replay resurrected cancelled bookmark: %#v", got)
	}
	if wrong := AggregateQuality([]Exposure{exposure}, []AttributedAction{action}, AttributionScope{Now: scope.Now}); wrong.Exposures != 0 {
		t.Fatal("quality aggregator allowed an unscoped cross-post denominator")
	}
}

func TestMatureDiscoveryCohortWaitsForLastDayBookmarkRetention(t *testing.T) {
	entered := policyNow()
	save := entered.Add(7*24*time.Hour - time.Minute)
	actions := []DiscoveryAction{{DiscoveredAt: save.Add(-time.Second), ActionAt: save, Kind: ActionBookmark, FirstDiscovery: true}}
	if got := MatureDiscoveryCohort(entered, entered.Add(8*24*time.Hour-time.Second), actions); got.Mature || got.Discovered {
		t.Fatalf("unfinished cohort counted: %#v", got)
	}
	if got := MatureDiscoveryCohort(entered, entered.Add(8*24*time.Hour), actions); !got.Mature || !got.Discovered {
		t.Fatalf("mature retained bookmark missing: %#v", got)
	}
	removedEarly := save.Add(23 * time.Hour)
	actions[0].RemovedAt = &removedEarly
	if got := MatureDiscoveryCohort(entered, entered.Add(9*24*time.Hour), actions); got.Discovered {
		t.Fatal("bookmark cancelled before 24 hours counted")
	}
	removedLater := save.Add(25 * time.Hour)
	actions[0].RemovedAt = &removedLater
	if got := MatureDiscoveryCohort(entered, entered.Add(9*24*time.Hour), actions); !got.Discovered {
		t.Fatal("a completed 24-hour retention label was erased by a later cancellation")
	}
}

func TestMatureDiscoveryCohortRejectsEmptyReuseAndOutsideWindow(t *testing.T) {
	entered := policyNow()
	for _, action := range []DiscoveryAction{
		{DiscoveredAt: entered, ActionAt: entered.Add(DiscoveryWindow), Kind: ActionBookmark, FirstDiscovery: true},
		{DiscoveredAt: entered.Add(-time.Second), ActionAt: entered, Kind: ActionBookmark, FirstDiscovery: true},
		{DiscoveredAt: entered, ActionAt: entered.Add(time.Minute), Kind: ActionReuse, FirstDiscovery: true},
		{DiscoveredAt: entered, ActionAt: entered.Add(time.Minute), Kind: ActionReuse, Substantive: true},
	} {
		if got := MatureDiscoveryCohort(entered, entered.Add(DiscoveryMaturity), []DiscoveryAction{action}); got.Discovered {
			t.Fatalf("invalid discovery counted: %#v", action)
		}
	}
	valid := DiscoveryAction{DiscoveredAt: entered, ActionAt: entered.Add(time.Minute), Kind: ActionReuse, FirstDiscovery: true, Substantive: true}
	if got := MatureDiscoveryCohort(entered, entered.Add(DiscoveryMaturity), []DiscoveryAction{valid}); !got.Discovered {
		t.Fatal("actual creation not counted")
	}
}
