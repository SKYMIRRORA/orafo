package knowledge

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"orafo/internal/data"
	"orafo/internal/domain"
)

// RetrieveEngine labels the Batch1 stand-in. No durable vector index or cloud
// embedding key is claimed; keyword overlap over permission-filtered chunks.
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
	lower := strings.ToLower(q)
	terms := strings.FieldsFunc(lower, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == ';' || r == '|'
	})
	out := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return "", nil, domain.E("invalid_argument", "retrieve query must not be empty")
	}
	return strings.Join(out, " "), out, nil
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
		m.Title,
		m.Summary,
		m.Mechanism,
		strings.Join(m.Tags, " "),
		strings.Join(m.Characters, " "),
		strings.Join(m.Uses, " "),
		strings.Join(m.Pitfalls, " "),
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

// IndexModelInputChunks builds searchable chunks only when the current meme has
// an explicit, unexpired model_input permission. Denied/unknown never yield body.
func IndexModelInputChunks(m data.KnowledgeMeme, now time.Time) ([]IndexedChunk, data.KnowledgeReference, error) {
	ref, err := data.KnowledgeReferenceForMeme(m, now)
	if err != nil {
		return nil, data.KnowledgeReference{}, err
	}
	type field struct {
		name string
		text string
	}
	fields := []field{{"title", m.Title}, {"summary", m.Summary}, {"mechanism", m.Mechanism}}
	if len(m.Tags) > 0 {
		fields = append(fields, field{"tags", strings.Join(m.Tags, " ")})
	}
	if len(m.Characters) > 0 {
		fields = append(fields, field{"characters", strings.Join(m.Characters, " ")})
	}
	if len(m.Uses) > 0 {
		fields = append(fields, field{"uses", strings.Join(m.Uses, " ")})
	}
	if len(m.Pitfalls) > 0 {
		fields = append(fields, field{"pitfalls", strings.Join(m.Pitfalls, " ")})
	}
	out := make([]IndexedChunk, 0, len(fields))
	for i, f := range fields {
		text := strings.TrimSpace(f.text)
		if text == "" {
			continue
		}
		out = append(out, IndexedChunk{
			ChunkID:   ref.KnowledgeID + ":" + f.name + ":" + itoa(i),
			Field:     f.name,
			Text:      text,
			Reference: ref,
		})
	}
	if len(out) == 0 {
		return nil, ref, domain.E("knowledge_unavailable", "allowed entry has no searchable body chunks")
	}
	return out, ref, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// RetrieveFromCorpus runs the Batch1 loop: match query on curated corpus, keep
// only model_input-allowed chunks, return honest empty/no-hit/no-permission.
func RetrieveFromCorpus(docs []data.KnowledgeMeme, in RetrieveRequest, now time.Time) (RetrieveResponse, error) {
	req, terms, err := validateRetrieveRequest(in)
	if err != nil {
		return RetrieveResponse{}, err
	}
	out := RetrieveResponse{
		Engine:  RetrieveEngine,
		Query:   req.Query,
		Purpose: req.Purpose,
		Hits:    []RetrieveHit{},
		Status:  "no_hit",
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
			hits = append(hits, RetrieveHit{
				ChunkID:   c.ChunkID,
				Field:     c.Field,
				Text:      c.Text,
				Score:     score,
				Reference: c.Reference,
			})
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

// Retrieve loads the workspace curated corpus and runs the permission-filtered
// keyword retrieve stand-in. It never dispatches a model or claims vector search.
func (s *Service) Retrieve(ctx context.Context, p data.Principal, in RetrieveRequest) (RetrieveResponse, error) {
	docs, err := s.Store.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		return RetrieveResponse{}, err
	}
	return RetrieveFromCorpus(docs, in, time.Now().UTC())
}