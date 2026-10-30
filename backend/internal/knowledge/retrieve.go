package knowledge

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"orafo/internal/data"
	"orafo/internal/domain"
)

// RetrieveEngine labels the keyword stand-in. Batch2 persists chunks in PG with
// tsvector for durable keyword search; this is still not cloud vector RAG.
const RetrieveEngine = "local_keyword_standin"

const (
	RetrievePurposeModelInput = "model_input"
	maxRetrieveQueryRunes     = 200
	defaultRetrieveLimit      = 8
	maxRetrieveLimit          = 20
)

type RetrieveRequest struct {
	Query   string `json:"query"`
	Purpose string `json:"purpose"`
	Limit   int    `json:"limit,omitempty"`
}

type IndexedChunk struct {
	ChunkID   string                  `json:"chunkId"`
	Field     string                  `json:"field"`
	Text      string                  `json:"text"`
	Reference data.KnowledgeReference `json:"reference"`
}

type RetrieveHit struct {
	ChunkID   string                  `json:"chunkId"`
	Field     string                  `json:"field"`
	Text      string                  `json:"text"`
	Score     int                     `json:"score"`
	Reference data.KnowledgeReference `json:"reference"`
}

type RetrieveResponse struct {
	Status                 string        `json:"status"`
	Engine                 string        `json:"engine"`
	Query                  string        `json:"query"`
	Purpose                string        `json:"purpose"`
	Hits                   []RetrieveHit `json:"hits"`
	MatchedDocuments       int           `json:"matchedDocuments"`
	DeniedOrUnknownMatched int           `json:"deniedOrUnknownMatched"`
}

func normalizeRetrieveQuery(q string) (string, []string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", nil, domain.E("invalid_argument", "retrieve query must not be empty")
	}
	if utf8.RuneCountInString(q) > maxRetrieveQueryRunes {
		return "", nil, domain.E("invalid_argument", "retrieve query must be at most 200 characters")
	}
	terms, err := data.NormalizeKnowledgeRetrieveTerms(q)
	if err != nil {
		return "", nil, err
	}
	return strings.Join(terms, " "), terms, nil
}

func validateRetrieveRequest(in RetrieveRequest) (RetrieveRequest, []string, error) {
	q, terms, err := normalizeRetrieveQuery(in.Query)
	if err != nil {
		return in, nil, err
	}
	in.Query = q
	if in.Purpose == "" {
		in.Purpose = RetrievePurposeModelInput
	}
	if in.Purpose != RetrievePurposeModelInput {
		return in, nil, domain.E("invalid_argument", "Batch1 only supports purpose=model_input; other uses are not faked as allowed")
	}
	if in.Limit == 0 {
		in.Limit = defaultRetrieveLimit
	}
	if in.Limit < 1 || in.Limit > maxRetrieveLimit {
		return in, nil, domain.E("invalid_argument", "retrieve limit must be 1..20")
	}
	return in, terms, nil
}

func documentSearchBlob(m data.KnowledgeMeme) string {
	parts := []string{
		m.Title, m.Summary, m.Mechanism,
		strings.Join(m.Tags, " "), strings.Join(m.Characters, " "),
		strings.Join(m.Uses, " "), strings.Join(m.Pitfalls, " "),
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func documentMatches(blob string, terms []string) bool {
	for _, t := range terms {
		if !strings.Contains(blob, t) {
			return false
		}
	}
	return true
}

func termScore(text string, terms []string) int {
	lower := strings.ToLower(text)
	score := 0
	for _, t := range terms {
		if strings.Contains(lower, t) {
			score++
			score += strings.Count(lower, t)
		}
	}
	return score
}

// IndexModelInputChunks builds searchable chunks only when model_input is allowed.
func IndexModelInputChunks(m data.KnowledgeMeme, now time.Time) ([]IndexedChunk, data.KnowledgeReference, error) {
	rows, ref, err := data.BuildKnowledgeRetrieveChunks(m, now)
	if err != nil {
		return nil, data.KnowledgeReference{}, err
	}
	out := make([]IndexedChunk, 0, len(rows))
	for _, r := range rows {
		out = append(out, IndexedChunk{ChunkID: r.ChunkID, Field: r.Field, Text: r.Body, Reference: r.Reference})
	}
	return out, ref, nil
}

// RetrieveFromCorpus is the pure in-memory loop (unit-testable without PG).
func RetrieveFromCorpus(docs []data.KnowledgeMeme, in RetrieveRequest, now time.Time) (RetrieveResponse, error) {
	req, terms, err := validateRetrieveRequest(in)
	if err != nil {
		return RetrieveResponse{}, err
	}
	out := RetrieveResponse{
		Engine: RetrieveEngine, Query: req.Query, Purpose: req.Purpose, Hits: []RetrieveHit{}, Status: "no_hit",
	}
	hits := []RetrieveHit{}
	for _, m := range docs {
		blob := documentSearchBlob(m)
		if !documentMatches(blob, terms) {
			continue
		}
		out.MatchedDocuments++
		chunks, _, err := IndexModelInputChunks(m, now)
		if err != nil {
			out.DeniedOrUnknownMatched++
			continue
		}
		for _, c := range chunks {
			score := termScore(c.Text, terms)
			if score == 0 {
				score = 1
			}
			hits = append(hits, RetrieveHit{ChunkID: c.ChunkID, Field: c.Field, Text: c.Text, Score: score, Reference: c.Reference})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		if hits[i].Reference.KnowledgeID != hits[j].Reference.KnowledgeID {
			return hits[i].Reference.KnowledgeID < hits[j].Reference.KnowledgeID
		}
		return hits[i].Field < hits[j].Field
	})
	if len(hits) > req.Limit {
		hits = hits[:req.Limit]
	}
	out.Hits = hits
	if len(hits) > 0 {
		out.Status = "ok"
		return out, nil
	}
	if out.DeniedOrUnknownMatched > 0 {
		return out, domain.E("knowledge_permission_unavailable", "matched entries lack current model_input permission; body not returned and not fake-sent")
	}
	out.Status = "no_hit"
	return out, nil
}

func matchStats(docs []data.KnowledgeMeme, terms []string, now time.Time) (matched, denied int) {
	for _, m := range docs {
		if !documentMatches(documentSearchBlob(m), terms) {
			continue
		}
		matched++
		if _, _, err := data.BuildKnowledgeRetrieveChunks(m, now); err != nil {
			denied++
		}
	}
	return matched, denied
}

// Retrieve syncs the durable PG keyword/tsvector chunk index, searches it, and
// keeps honest empty/no-hit/permission errors. Field names stay Batch1-stable.
func (s *Service) Retrieve(ctx context.Context, p data.Principal, in RetrieveRequest) (RetrieveResponse, error) {
	req, terms, err := validateRetrieveRequest(in)
	if err != nil {
		return RetrieveResponse{}, err
	}
	now := time.Now().UTC()
	docs, err := s.Store.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		return RetrieveResponse{}, err
	}
	out := RetrieveResponse{
		Engine: RetrieveEngine, Query: req.Query, Purpose: req.Purpose, Hits: []RetrieveHit{}, Status: "no_hit",
	}
	out.MatchedDocuments, out.DeniedOrUnknownMatched = matchStats(docs, terms, now)
	pgHits, err := s.Store.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, terms, req.Limit, now)
	if err != nil {
		return RetrieveResponse{}, err
	}
	for _, h := range pgHits {
		out.Hits = append(out.Hits, RetrieveHit{
			ChunkID: h.ChunkID, Field: h.Field, Text: h.Body, Score: h.Score, Reference: h.Reference,
		})
	}
	if len(out.Hits) > 0 {
		out.Status = "ok"
		return out, nil
	}
	if out.DeniedOrUnknownMatched > 0 {
		return out, domain.E("knowledge_permission_unavailable", "matched entries lack current model_input permission; body not returned and not fake-sent")
	}
	out.Status = "no_hit"
	return out, nil
}