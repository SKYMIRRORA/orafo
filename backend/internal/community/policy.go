// Package community contains the deterministic policy shared by community feeds.
// Database visibility checks and authentication stay with the calling service.
package community

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	MaxRecallCandidates = 900
	MaxFeedItems        = 400
	FeedPageSize        = 20
	MaxPageScan         = 100
	MaxAuthorPerPage    = 2
	QualityWindow       = 7 * 24 * time.Hour
	AttributionWindow   = 24 * time.Hour
	InterestWindow      = 30 * 24 * time.Hour
	InterestHalfLife    = 14 * 24 * time.Hour
	NewWorkWindow       = 72 * time.Hour
	DiscoveryWindow     = 7 * 24 * time.Hour
	DiscoveryMaturity   = 8 * 24 * time.Hour
)

type RecallSource string

const (
	RecallInterest  RecallSource = "interest"
	RecallFollowing RecallSource = "following"
	RecallQuality   RecallSource = "quality"
	RecallNew       RecallSource = "new"
	RecallEditorial RecallSource = "editorial"
	RecallExplore   RecallSource = "explore"
)

// RecallLimit is the per-route admission limit before the route union is formed.
func RecallLimit(source RecallSource) int {
	switch source {
	case RecallInterest:
		return 300
	case RecallFollowing, RecallNew:
		return 200
	case RecallQuality:
		return 150
	case RecallEditorial:
		return 50
	default:
		return MaxRecallCandidates
	}
}

// Candidate must already have passed current public visibility, moderation,
// grants, blocks, hidden-post and exposure/reservation filters. Its main content
// and content generation are immutable; a description revision is not a new work.
type Candidate struct {
	ID, AuthorID, ContentHash                  string
	Topics, StyleTags                          []string
	PublishedAt                                time.Time
	ContentGeneration                          int64
	Likes, Bookmarks, Exposures, Reads, Reuses int64
	Followed                                   bool
	RecallSource                               RecallSource
	RecallSources                              []RecallSource
}

type Viewer struct {
	Personalized    bool
	Topics, Styles  map[string]float64
	FollowedAuthors map[string]bool
	AuthorExposures map[string]int
}

type QualityPriors struct {
	Read, Like, Bookmark, Reuse float64
}

// DefaultQualityPriors are uncalibrated launch assumptions, not measured rates.
var DefaultQualityPriors = QualityPriors{Read: .20, Like: .08, Bookmark: .04, Reuse: .01}

type QualityCounts struct {
	Exposures, Reads, Likes, Bookmarks, Reuses int64
}

type ScoreBreakdown struct {
	Total, Relevance, Quality, Freshness, Follow, Novelty float64
}

func bounded(value float64) float64 {
	if math.IsNaN(value) || value <= 0 {
		return 0
	}
	if value >= 1 {
		return 1
	}
	return value
}

func cosine(preferences map[string]float64, tags []string) (float64, bool) {
	var norm, dot float64
	keys := make([]string, 0, len(preferences))
	for key := range preferences {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := preferences[key]
		if value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0) {
			norm += value * value
		}
	}
	if norm == 0 {
		return 0, false
	}
	unique := map[string]bool{}
	for _, tag := range tags {
		if tag == "" || unique[tag] {
			continue
		}
		unique[tag] = true
		if value := preferences[tag]; value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0) {
			dot += value
		}
	}
	if len(unique) == 0 {
		return 0, true
	}
	return bounded(dot / math.Sqrt(norm*float64(len(unique)))), true
}

func InterestAffinity(viewer Viewer, candidate Candidate) float64 {
	topic, hasTopic := cosine(viewer.Topics, candidate.Topics)
	style, hasStyle := cosine(viewer.Styles, candidate.StyleTags)
	switch {
	case hasTopic && hasStyle:
		return .65*topic + .35*style
	case hasTopic:
		return topic
	case hasStyle:
		return style
	default:
		return .5
	}
}

func normalizedRate(k, n int64, prior float64) float64 {
	if n < 0 {
		n = 0
	}
	if k < 0 {
		k = 0
	}
	if k > n {
		k = n
	}
	prior = bounded(prior)
	posterior := (float64(k) + 50*prior) / (float64(n) + 50)
	return bounded(posterior / math.Max(3*prior, .015))
}

func QualityScore(counts QualityCounts, priors QualityPriors) float64 {
	return .45*normalizedRate(counts.Bookmarks, counts.Exposures, priors.Bookmark) +
		.30*normalizedRate(counts.Reuses, counts.Exposures, priors.Reuse) +
		.15*normalizedRate(counts.Likes, counts.Exposures, priors.Like) +
		.10*normalizedRate(counts.Reads, counts.Exposures, priors.Read)
}

func RankScore(candidate Candidate, viewer Viewer, now time.Time) ScoreBreakdown {
	return RankScoreWithPriors(candidate, viewer, now, DefaultQualityPriors)
}

func RankScoreWithPriors(candidate Candidate, viewer Viewer, now time.Time, priors QualityPriors) ScoreBreakdown {
	score := ScoreBreakdown{
		Quality: QualityScore(QualityCounts{Exposures: candidate.Exposures, Reads: candidate.Reads,
			Likes: candidate.Likes, Bookmarks: candidate.Bookmarks, Reuses: candidate.Reuses}, priors),
	}
	age := now.Sub(candidate.PublishedAt)
	if age < 0 {
		age = 0
	}
	score.Freshness = math.Exp2(-float64(age) / float64(NewWorkWindow))
	if viewer.Personalized {
		score.Relevance = InterestAffinity(viewer, candidate)
		if candidate.Followed || viewer.FollowedAuthors[candidate.AuthorID] {
			score.Follow = 1
		}
		seen := max(0, viewer.AuthorExposures[candidate.AuthorID])
		score.Novelty = 1 / float64(1+seen)
		score.Total = .45*score.Relevance + .25*score.Quality + .15*score.Freshness + .10*score.Follow + .05*score.Novelty
	} else {
		// History must not affect a disabled/anonymous personalized feed. Session
		// author coverage is added by SelectFeedCandidates as it builds the order.
		score.Novelty = 1
		score.Total = (.25*score.Quality + .15*score.Freshness + .05*score.Novelty) / .45
	}
	score.Total = bounded(score.Total)
	return score
}

// InterestEvidence is a current server-side snapshot of one user's evidence for
// one work. A nil liked/bookmarked timestamp means the relationship was removed.
// Preserve the original action time when a relation is replayed or updated.
type InterestEvidence struct {
	PostID                  string
	Topics, StyleTags       []string
	ReadAt, LikedAt         *time.Time
	BookmarkedAt, ReusedAt  *time.Time
	PersonalizationRevision int64
}

func BuildInterest(evidence []InterestEvidence, selectedTopics, selectedStyles []string, now time.Time, revision int64) (map[string]float64, map[string]float64) {
	topics, styles := map[string]float64{}, map[string]float64{}
	addTags(topics, selectedTopics, 1)
	addTags(styles, selectedStyles, 1)
	type weightedEvidence struct {
		entry  InterestEvidence
		weight float64
	}
	perPost := map[string]weightedEvidence{}
	for _, entry := range evidence {
		if entry.PostID == "" || entry.PersonalizationRevision != revision {
			continue
		}
		weight := 0.0
		for _, action := range []struct {
			at     *time.Time
			weight float64
		}{{entry.ReadAt, .5}, {entry.LikedAt, 1}, {entry.BookmarkedAt, 3}, {entry.ReusedAt, 4}} {
			if action.at == nil || action.at.After(now) || now.Sub(*action.at) > InterestWindow {
				continue
			}
			decayed := action.weight * math.Exp2(-float64(now.Sub(*action.at))/float64(InterestHalfLife))
			weight = math.Max(weight, decayed)
		}
		if weight > perPost[entry.PostID].weight {
			perPost[entry.PostID] = weightedEvidence{entry, weight}
		}
	}
	postIDs := make([]string, 0, len(perPost))
	for postID := range perPost {
		postIDs = append(postIDs, postID)
	}
	sort.Strings(postIDs)
	for _, postID := range postIDs {
		value := perPost[postID]
		addTags(topics, value.entry.Topics, value.weight)
		addTags(styles, value.entry.StyleTags, value.weight)
	}
	return topics, styles
}

func addTags(target map[string]float64, tags []string, weight float64) {
	unique := map[string]bool{}
	for _, tag := range tags {
		if tag != "" && !unique[tag] {
			target[tag] += weight
			unique[tag] = true
		}
	}
}

type RankedCandidate struct {
	Candidate
	Score  float64
	Reason string
}

type FeedOptions struct {
	Now    time.Time
	Seed   string
	Limit  int
	Priors QualityPriors
}

func sources(candidate Candidate) []RecallSource {
	unique := map[RecallSource]bool{}
	for _, source := range append(append([]RecallSource{}, candidate.RecallSources...), candidate.RecallSource) {
		if source != "" {
			unique[source] = true
		}
	}
	if len(unique) == 0 {
		unique[RecallQuality] = true
	}
	result := make([]RecallSource, 0, len(unique))
	for source := range unique {
		result = append(result, source)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func hasSource(candidate Candidate, source RecallSource) bool {
	for _, got := range sources(candidate) {
		if source == got {
			return true
		}
	}
	return false
}

func rankedLess(a, b RankedCandidate) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if !a.PublishedAt.Equal(b.PublishedAt) {
		return a.PublishedAt.After(b.PublishedAt)
	}
	return a.ID < b.ID
}

func seededOrder(seed, page, author, post string) uint64 {
	digest := sha256.Sum256([]byte(strings.Join([]string{seed, page, author, post}, "\x00")))
	return binary.BigEndian.Uint64(digest[:8])
}

// SelectFeedCandidates creates a deterministic, immutable order. Its caller must
// persist the order and recheck current rights with FillFeedPage before delivery.
func SelectFeedCandidates(candidates []Candidate, viewer Viewer, options FeedOptions) []RankedCandidate {
	limit := options.Limit
	if limit <= 0 || limit > MaxFeedItems {
		limit = MaxFeedItems
	}
	priors := options.Priors
	if priors == (QualityPriors{}) {
		priors = DefaultQualityPriors
	}
	byID := map[string]Candidate{}
	for _, candidate := range candidates {
		if candidate.ID == "" || candidate.AuthorID == "" || candidate.PublishedAt.IsZero() || candidate.PublishedAt.After(options.Now) {
			continue
		}
		allowedSources := []RecallSource{}
		for _, source := range sources(candidate) {
			if !viewer.Personalized && (source == RecallInterest || source == RecallFollowing) {
				continue
			}
			allowedSources = append(allowedSources, source)
		}
		if len(allowedSources) == 0 {
			continue
		}
		candidate.RecallSource = ""
		candidate.RecallSources = allowedSources
		if old, ok := byID[candidate.ID]; ok {
			old.RecallSources = append(old.RecallSources, allowedSources...)
			old.RecallSources = sources(old)
			byID[candidate.ID] = old
		} else {
			byID[candidate.ID] = candidate
		}
	}
	pool := make([]RankedCandidate, 0, len(byID))
	for _, candidate := range byID {
		score := RankScoreWithPriors(candidate, viewer, options.Now, priors)
		pool = append(pool, RankedCandidate{Candidate: candidate, Score: score.Total, Reason: "quality"})
	}
	sort.Slice(pool, func(i, j int) bool { return rankedLess(pool[i], pool[j]) })
	admitted := make([]RankedCandidate, 0, min(len(pool), MaxRecallCandidates))
	routeCounts := map[RecallSource]int{}
	for _, item := range pool {
		allowed := []RecallSource{}
		for _, source := range item.RecallSources {
			if routeCounts[source] < RecallLimit(source) {
				routeCounts[source]++
				allowed = append(allowed, source)
			}
		}
		if len(allowed) != 0 {
			item.RecallSources = allowed
			admitted = append(admitted, item)
			if len(admitted) == MaxRecallCandidates {
				break
			}
		}
	}
	result := make([]RankedCandidate, 0, min(limit, len(admitted)))
	used, hashes := map[string]bool{}, map[string]bool{}
	authors, themes := map[string]int{}, map[string]bool{}
	sessionAuthors := map[string]int{}
	previous := ""
	for len(result) < limit {
		slot := len(result) % FeedPageSize
		if slot == 0 {
			authors, themes = map[string]int{}, map[string]bool{}
		}
		kind := "regular"
		if slot == 16 || slot == 17 {
			kind = "new"
		} else if slot == 18 || slot == 19 {
			kind = "explore"
		}
		eligible := func(item RankedCandidate) bool {
			return !used[item.ID] && authors[item.AuthorID] < MaxAuthorPerPage && item.AuthorID != previous &&
				(item.ContentHash == "" || !hashes[item.ContentHash])
		}
		// Early topic diversity avoids leaving all four distinct themes to the
		// final slots, where author limits may make them impossible to insert.
		wantsTheme := len(themes) < 4 && slot < 4
		pick := func(mode string, requireTheme bool) int {
			best := -1
			var bestAuthor, bestPost uint64
			var bestScore float64
			for i, item := range admitted {
				if !eligible(item) {
					continue
				}
				if requireTheme && !addsTheme(item.Topics, themes) {
					continue
				}
				if mode == "new" && (!hasSource(item.Candidate, RecallNew) || options.Now.Sub(item.PublishedAt) > NewWorkWindow ||
					(viewer.Personalized && (len(viewer.Topics) > 0 || len(viewer.Styles) > 0) && InterestAffinity(viewer, item.Candidate) == 0)) {
					continue
				}
				if mode == "explore" && viewer.Personalized && (len(viewer.Topics) > 0 || len(viewer.Styles) > 0) && InterestAffinity(viewer, item.Candidate) >= .5 {
					continue
				}
				if mode == "regular" {
					score := item.Score
					if !viewer.Personalized {
						// Replace the initial novelty 1 with current-session coverage.
						score += (.05/float64(1+sessionAuthors[item.AuthorID]) - .05) / .45
					}
					if best == -1 || score > bestScore || (score == bestScore && rankedLess(item, admitted[best])) {
						best, bestScore = i, score
					}
					continue
				}
				page := string(binary.BigEndian.AppendUint64(nil, uint64(len(result)/FeedPageSize)))
				authorOrder := seededOrder(options.Seed, page, item.AuthorID, "")
				postOrder := seededOrder(options.Seed, page, item.AuthorID, item.ID)
				if best == -1 || authorOrder < bestAuthor || (authorOrder == bestAuthor && postOrder < bestPost) {
					best, bestAuthor, bestPost = i, authorOrder, postOrder
				}
			}
			return best
		}
		index := pick(kind, wantsTheme)
		if index == -1 && wantsTheme {
			index = pick(kind, false)
		}
		if index == -1 && kind == "new" {
			index = pick("explore", false)
			if index != -1 {
				kind = "explore"
			}
		}
		if index == -1 {
			index = pick("regular", false)
			kind = "regular"
		}
		if index == -1 {
			break
		}
		item := admitted[index]
		item.Reason = kind
		if !viewer.Personalized {
			item.Score += (.05/float64(1+sessionAuthors[item.AuthorID]) - .05) / .45
		}
		result = append(result, item)
		used[item.ID], authors[item.AuthorID], previous = true, authors[item.AuthorID]+1, item.AuthorID
		sessionAuthors[item.AuthorID]++
		if item.ContentHash != "" {
			hashes[item.ContentHash] = true
		}
		for _, topic := range item.Topics {
			if topic != "" {
				themes[topic] = true
			}
		}
	}
	return result
}

func addsTheme(topics []string, present map[string]bool) bool {
	for _, topic := range topics {
		if topic != "" && !present[topic] {
			return true
		}
	}
	return false
}

type PageOptions struct {
	Limit, MaxScan int
	PreviousAuthor string
	// PreserveOrder keeps an explicit ranking, such as popularity. It still
	// drops works the visibility check rejects and does not repeat an id.
	PreserveOrder bool
}

type FeedPage struct {
	Items              []RankedCandidate
	NextIndex, Scanned int
	Exhausted          bool
	LastAuthor         string
}

// FillFeedPage consumes frozen positions, including skipped entries. Returning a
// short page with a cursor is intentional when the scan budget is exhausted.
func FillFeedPage(frozen []RankedCandidate, start int, options PageOptions, visible func(Candidate) bool) FeedPage {
	limit, scan := options.Limit, options.MaxScan
	if limit <= 0 || limit > FeedPageSize {
		limit = FeedPageSize
	}
	if scan <= 0 || scan > MaxPageScan {
		scan = MaxPageScan
	}
	start = max(0, min(start, len(frozen)))
	page := FeedPage{Items: []RankedCandidate{}, NextIndex: start, LastAuthor: options.PreviousAuthor}
	authors, ids, hashes := map[string]int{}, map[string]bool{}, map[string]bool{}
	for page.NextIndex < len(frozen) && page.Scanned < scan && len(page.Items) < limit {
		item := frozen[page.NextIndex]
		page.NextIndex++
		page.Scanned++
		sameAuthor := authors[item.AuthorID] >= MaxAuthorPerPage || item.AuthorID == page.LastAuthor
		sameWork := item.ContentHash != "" && hashes[item.ContentHash]
		if visible == nil || !visible(item.Candidate) || ids[item.ID] || !options.PreserveOrder && (sameAuthor || sameWork) {
			continue
		}
		page.Items = append(page.Items, item)
		ids[item.ID], authors[item.AuthorID], page.LastAuthor = true, authors[item.AuthorID]+1, item.AuthorID
		if item.ContentHash != "" {
			hashes[item.ContentHash] = true
		}
	}
	page.Exhausted = page.NextIndex >= len(frozen)
	return page
}

func ExposureEligible(visibleFraction float64, continuous time.Duration, foreground bool) bool {
	return foreground && !math.IsNaN(visibleFraction) && visibleFraction >= .5 && visibleFraction <= 1 && continuous >= time.Second
}

type ActionKind string

const (
	ActionRead     ActionKind = "read"
	ActionLike     ActionKind = "like"
	ActionBookmark ActionKind = "bookmark"
	ActionReuse    ActionKind = "reuse"
)

// Exposure times, user identity and Signed are verified by the service, never
// accepted as authority from a JSON body. OccurredAt is its accepted server time.
type Exposure struct {
	ID, UserID, PostID, AuthorID, Scene, FeedSessionID       string
	PostRevision, ContentGeneration, PersonalizationRevision int64
	IssuedAt, OccurredAt                                     time.Time
	VisibleFraction                                          float64
	VisibleFor                                               time.Duration
	Foreground, Signed                                       bool
}

// StateAt and Active project the current relationship truth onto its original
// attributed action. Undoing a bookmark later removes its numerator even after
// the original attribution window closes; it does not become a new action.
type AttributedAction struct {
	ExposureID, UserID, PostID, Scene string
	PostRevision, ContentGeneration   int64
	Kind                              ActionKind
	OccurredAt, StateAt               time.Time
	Active, Qualified                 bool
}

type AttributionScope struct {
	UserID, PostID, Scene string
	ContentGeneration     int64
	Now, WindowStart      time.Time
}

var ErrInvalidAttribution = errors.New("invalid community event attribution")

func ValidateAttribution(exposure Exposure, action AttributedAction, scope AttributionScope) error {
	if !exposure.Signed || !ExposureEligible(exposure.VisibleFraction, exposure.VisibleFor, exposure.Foreground) ||
		exposure.ID == "" || exposure.UserID == "" || exposure.PostID == "" || exposure.AuthorID == "" || exposure.Scene == "" ||
		exposure.FeedSessionID == "" || exposure.PostRevision <= 0 || exposure.ContentGeneration <= 0 || exposure.UserID == exposure.AuthorID ||
		action.ExposureID != exposure.ID || action.UserID != exposure.UserID || action.PostID != exposure.PostID || action.Scene != exposure.Scene ||
		action.PostRevision != exposure.PostRevision || action.ContentGeneration != exposure.ContentGeneration ||
		(scope.UserID != "" && scope.UserID != exposure.UserID) || (scope.PostID != "" && scope.PostID != exposure.PostID) ||
		(scope.Scene != "" && scope.Scene != exposure.Scene) || (scope.ContentGeneration != 0 && scope.ContentGeneration != exposure.ContentGeneration) ||
		exposure.IssuedAt.IsZero() || exposure.OccurredAt.Before(exposure.IssuedAt) || exposure.OccurredAt.Sub(exposure.IssuedAt) > AttributionWindow ||
		exposure.OccurredAt.After(scope.Now) || (!scope.WindowStart.IsZero() && exposure.OccurredAt.Before(scope.WindowStart)) ||
		action.OccurredAt.Before(exposure.OccurredAt) || action.OccurredAt.After(scope.Now) || action.OccurredAt.Sub(exposure.OccurredAt) > AttributionWindow ||
		(!action.StateAt.IsZero() && (action.StateAt.Before(action.OccurredAt) || action.StateAt.After(scope.Now))) {
		return ErrInvalidAttribution
	}
	switch action.Kind {
	case ActionRead, ActionReuse:
		if !action.Qualified {
			return ErrInvalidAttribution
		}
	case ActionLike, ActionBookmark:
	default:
		return ErrInvalidAttribution
	}
	return nil
}

// AggregateQuality joins every numerator to the very same seven-day exposure
// cohort. Description revisions may differ across receipts, never within a
// receipt/action pair; only contentGeneration is the quality grouping key.
func AggregateQuality(exposures []Exposure, actions []AttributedAction, scope AttributionScope) QualityCounts {
	if scope.PostID == "" || scope.Scene == "" || scope.ContentGeneration <= 0 || scope.Now.IsZero() {
		return QualityCounts{}
	}
	if scope.WindowStart.IsZero() {
		scope.WindowStart = scope.Now.Add(-QualityWindow)
	}
	byID, viewers := map[string]Exposure{}, map[string]bool{}
	for _, exposure := range exposures {
		probe := AttributedAction{ExposureID: exposure.ID, UserID: exposure.UserID, PostID: exposure.PostID, Scene: exposure.Scene,
			PostRevision: exposure.PostRevision, ContentGeneration: exposure.ContentGeneration, Kind: ActionLike, OccurredAt: exposure.OccurredAt}
		if ValidateAttribution(exposure, probe, scope) == nil {
			byID[exposure.ID], viewers[exposure.UserID] = exposure, true
		}
	}
	type userAction struct {
		user string
		kind ActionKind
	}
	latest := map[userAction]AttributedAction{}
	for _, action := range actions {
		exposure, found := byID[action.ExposureID]
		if !found || ValidateAttribution(exposure, action, scope) != nil {
			continue
		}
		key := userAction{action.UserID, action.Kind}
		stateAt := action.StateAt
		if stateAt.IsZero() {
			stateAt = action.OccurredAt
		}
		previous, found := latest[key]
		previousAt := previous.StateAt
		if previousAt.IsZero() {
			previousAt = previous.OccurredAt
		}
		// A cancellation wins exact ties; event replay order cannot resurrect it.
		if !found || stateAt.After(previousAt) || (stateAt.Equal(previousAt) && !action.Active) {
			latest[key] = action
		}
	}
	counts := QualityCounts{Exposures: int64(len(viewers))}
	for key, action := range latest {
		if !action.Active {
			continue
		}
		switch key.kind {
		case ActionRead:
			counts.Reads++
		case ActionLike:
			counts.Likes++
		case ActionBookmark:
			counts.Bookmarks++
		case ActionReuse:
			counts.Reuses++
		}
	}
	return counts
}

type DiscoveryAction struct {
	DiscoveredAt, ActionAt      time.Time
	RemovedAt                   *time.Time
	Kind                        ActionKind
	FirstDiscovery, Substantive bool
}

type CohortOutcome struct{ Mature, Discovered bool }

func MatureDiscoveryCohort(entered, now time.Time, actions []DiscoveryAction) CohortOutcome {
	result := CohortOutcome{Mature: !entered.IsZero() && !now.Before(entered.Add(DiscoveryMaturity))}
	if !result.Mature {
		return result
	}
	end := entered.Add(DiscoveryWindow)
	for _, action := range actions {
		if !action.FirstDiscovery || action.DiscoveredAt.Before(entered) || !action.DiscoveredAt.Before(end) ||
			action.ActionAt.Before(action.DiscoveredAt) || !action.ActionAt.Before(end) {
			continue
		}
		switch action.Kind {
		case ActionBookmark:
			deadline := action.ActionAt.Add(24 * time.Hour)
			if !now.Before(deadline) && (action.RemovedAt == nil || !action.RemovedAt.Before(deadline)) {
				result.Discovered = true
			}
		case ActionReuse:
			if action.Substantive {
				result.Discovered = true
			}
		}
	}
	return result
}
