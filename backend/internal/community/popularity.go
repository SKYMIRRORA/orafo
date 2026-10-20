package community

import "sort"

const (
	// Public weights. They are not the recommendation quality score, and they
	// are not a measured completion rate.
	PopularityLikeWeight  int64 = 3
	PopularityReadWeight  int64 = 1
	PopularityStartWeight int64 = 8
)

// PopularityEvidence counts other people. Each person counts once per work.
// Bookmarks, comments, anonymous views and the author's own actions are absent
// on purpose: bookmarks are private, comments are easy to pile up, and an
// author cannot raise their own public number.
type PopularityEvidence struct {
	Likes, Reads, Starts int64
}

// Popularity is the public integer shown on a work or an author.
// Value is the lifetime total. Recent is the same formula inside the current
// seven-day window. Recent cannot exceed Value.
type Popularity struct {
	Value, Recent            int64
	Likes, Reads, Starts     int64
	RecentLikes, RecentReads int64
	RecentStarts             int64
}

func PopularityOf(lifetime, recent PopularityEvidence) Popularity {
	life := scoreEvidence(lifetime)
	recent.Likes = clampCount(recent.Likes, life.likes)
	recent.Reads = clampCount(recent.Reads, life.reads)
	recent.Starts = clampCount(recent.Starts, life.starts)
	window := scoreEvidence(recent)
	return Popularity{
		Value: life.total, Recent: window.total,
		Likes: life.likes, Reads: life.reads, Starts: life.starts,
		RecentLikes: window.likes, RecentReads: window.reads, RecentStarts: window.starts,
	}
}

type scoredEvidence struct {
	total, likes, reads, starts int64
}

func scoreEvidence(evidence PopularityEvidence) scoredEvidence {
	likes := nonNegative(evidence.Likes)
	reads := nonNegative(evidence.Reads)
	starts := nonNegative(evidence.Starts)
	return scoredEvidence{
		likes: likes, reads: reads, starts: starts,
		total: saturatingAdd(
			saturatingMul(likes, PopularityLikeWeight),
			saturatingMul(reads, PopularityReadWeight),
			saturatingMul(starts, PopularityStartWeight),
		),
	}
}

func nonNegative(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func clampCount(value, ceiling int64) int64 {
	value = nonNegative(value)
	ceiling = nonNegative(ceiling)
	if value > ceiling {
		return ceiling
	}
	return value
}

func saturatingMul(count, weight int64) int64 {
	if count <= 0 || weight <= 0 {
		return 0
	}
	if count > maxInt64/weight {
		return maxInt64
	}
	return count * weight
}

func saturatingAdd(values ...int64) int64 {
	var total int64
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if total > maxInt64-value {
			return maxInt64
		}
		total += value
	}
	return total
}

const maxInt64 = int64(^uint64(0) >> 1)

// OrderByPopularity ranks a public list by the last seven days, then by the
// lifetime total, then by newer publication. It does not apply recommendation
// diversity or the smoothed quality score.
func OrderByPopularity(candidates []Candidate, scores map[string]Popularity) []RankedCandidate {
	ordered := append([]Candidate(nil), candidates...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return popularityBefore(ordered[i], ordered[j], scores)
	})
	if len(ordered) > MaxFeedItems {
		ordered = ordered[:MaxFeedItems]
	}
	out := make([]RankedCandidate, len(ordered))
	for i, candidate := range ordered {
		out[i] = RankedCandidate{Candidate: candidate, Reason: "近7日人气"}
	}
	return out
}

func popularityBefore(left, right Candidate, scores map[string]Popularity) bool {
	a, b := scores[left.ID], scores[right.ID]
	if a.Recent != b.Recent {
		return a.Recent > b.Recent
	}
	if a.Value != b.Value {
		return a.Value > b.Value
	}
	if !left.PublishedAt.Equal(right.PublishedAt) {
		return left.PublishedAt.After(right.PublishedAt)
	}
	return left.ID > right.ID
}
