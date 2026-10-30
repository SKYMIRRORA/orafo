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

// RetrieveEngine labels the keyword stand-in. Chunks persist in PG with
// tsvector('simple') ranking scaffolding + strpos match; still not cloud vector RAG.
// MatchStrategy documents the CJK-honest matcher (no Chinese tokenizer/segmenter).
const RetrieveEngine = "local_keyword_standin"

// MatchStrategyStrposTsvectorSimple is the durable keyword matcher label for rag-2.
// Matcher = strpos on lowercased search_text (all terms AND); ranking = ts_rank on
// to_tsvector('simple', ...). Never claim a real Chinese tokenizer/segmenter.
const MatchStrategyStrposTsvectorSimple = "strpos_and_tsvector_simple"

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
	MatchStrategy          string        `json:"matchStrategy"`
	Query                  string        `json:"query"`
	Purpose                string        `json:"purpose"`
	Hits                   []RetrieveHit `json:"hits"`
	MatchedDocuments       int           `json:"matchedDocuments"`
	DeniedOrUnknownMatched int           `json:"deniedOrUnknownMatched"`
	// IndexFailedMatched counts lexical matches that are currently allowed but
	// failed chunk/index build (e.g. empty searchable body → knowledge_unavailable).
	// Additive honesty field for rag-2; does not change existing field names.
	IndexFailedMatched int `json:"indexFailedMatched"`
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

// classifyChunkBuildError splits permission denials from ingest/index failures
// so retrieve never maps empty-body index failure onto knowledge_permission_unavailable.
func classifyChunkBuildError(err error) (denied, indexFailed bool) {
	if err == nil {
		return false, false
	}
	e, ok := err.(*domain.Error)
	if !ok {
		return false, true
	}
	switch e.Code {
	case "knowledge_permission_unavailable":
		return true, false
	case "knowledge_unavailable":
		return false, true
	default:
		return false, true
	}
}

func emptyRetrieveResponse(req RetrieveRequest) RetrieveResponse {
	return RetrieveResponse{
		Engine:        RetrieveEngine,
		MatchStrategy: MatchStrategyStrposTsvectorSimple,
		Query:         req.Query,
		Purpose:       req.Purpose,
		Hits:          []RetrieveHit{},
		Status:        "no_hit",
	}
}

func finalizeRetrieve(out RetrieveResponse, hits []RetrieveHit, limit int) (RetrieveResponse, error) {
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		if hits[i].Reference.KnowledgeID != hits[j].Reference.KnowledgeID {
			return hits[i].Reference.KnowledgeID < hits[j].Reference.KnowledgeID
		}
		return hits[i].Field < hits[j].Field
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out.Hits = hits
	if len(hits) > 0 {
		out.Status = "ok"
		return out, nil
	}
	// Honest empty shapes — never fake hits.
	if out.DeniedOrUnknownMatched > 0 {
		return out, domain.E("knowledge_permission_unavailable", "matched entries lack current model_input permission; body not returned and not fake-sent")
	}
	if out.IndexFailedMatched > 0 {
		return out, domain.E("knowledge_unavailable", "matched allowed entries failed chunk/index build (empty searchable body or ingest failure); no fake hits")
	}
	out.Status = "no_hit"
	return out, nil
}

// RetrieveFromCorpus is the pure in-memory loop (unit-testable without PG).
// Empty corpus → honest no_hit (matchedDocuments=0); never invents hits.

// liveRetrieveCorpusDoc mirrors ListKnowledgeRetrieveCorpus: verified + unexpired only.
// Archived/candidate/expired must never become live retrieve hits even if a caller
// passes them into the in-memory helper (defense-in-depth vs list/SQL corpus).
func liveRetrieveCorpusDoc(m data.KnowledgeMeme, now time.Time) bool {
	if m.Status != "verified" {
		return false
	}
	expires, err := time.Parse(time.RFC3339Nano, m.ExpiresAt)
	if err != nil || !now.Before(expires) {
		return false
	}
	return true
}

func RetrieveFromCorpus(docs []data.KnowledgeMeme, in RetrieveRequest, now time.Time) (RetrieveResponse, error) {
	req, terms, err := validateRetrieveRequest(in)
	if err != nil {
		return RetrieveResponse{}, err
	}
	out := emptyRetrieveResponse(req)
	if len(docs) == 0 {
		return out, nil
	}
	hits := []RetrieveHit{}
	for _, m := range docs {
		if !liveRetrieveCorpusDoc(m, now) {
			continue
		}
		blob := documentSearchBlob(m)
		if !documentMatches(blob, terms) {
			continue
		}
		out.MatchedDocuments++
		chunks, _, err := IndexModelInputChunks(m, now)
		if err != nil {
			denied, indexFailed := classifyChunkBuildError(err)
			if denied {
				out.DeniedOrUnknownMatched++
			}
			if indexFailed {
				out.IndexFailedMatched++
			}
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
	return finalizeRetrieve(out, hits, req.Limit)
}

func matchStats(docs []data.KnowledgeMeme, terms []string, now time.Time) (matched, denied, indexFailed int) {
	for _, m := range docs {
		if !liveRetrieveCorpusDoc(m, now) {
			continue
		}
		if !documentMatches(documentSearchBlob(m), terms) {
			continue
		}
		matched++
		_, _, err := data.BuildKnowledgeRetrieveChunks(m, now)
		d, f := classifyChunkBuildError(err)
		if d {
			denied++
		}
		if f {
			indexFailed++
		}
	}
	return matched, denied, indexFailed
}

// Retrieve syncs the durable PG keyword/tsvector chunk index, searches it, and
// keeps honest empty/no-hit/permission/index-failure errors. Field names stay
// Batch1-stable; matchStrategy + indexFailedMatched are additive honesty fields.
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
	out := emptyRetrieveResponse(req)
	out.MatchedDocuments, out.DeniedOrUnknownMatched, out.IndexFailedMatched = matchStats(docs, terms, now)
	// Empty corpus: skip sync/search path noise; honest no_hit matching unit behavior.
	if len(docs) == 0 {
		return out, nil
	}
	pgHits, err := s.Store.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, terms, req.Limit, now)
	if err != nil {
		// Index/sync failure must not fake success or invent hits.
		return RetrieveResponse{}, err
	}
	hits := make([]RetrieveHit, 0, len(pgHits))
	for _, h := range pgHits {
		hits = append(hits, RetrieveHit{
			ChunkID: h.ChunkID, Field: h.Field, Text: h.Body, Score: h.Score, Reference: h.Reference,
		})
	}
	return finalizeRetrieve(out, hits, req.Limit)
}
