package knowledge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func retrieveFixtureMeme(allowed bool) data.KnowledgeMeme {
	now, until := time.Now().UTC(), time.Now().UTC().Add(time.Hour)
	m := data.KnowledgeMeme{
		KnowledgeMemeInput: data.KnowledgeMemeInput{
			ID:         domain.ID(),
			Title:      "misunderstanding reversal fixture",
			Summary:    "information gap makes a careful lead misjudge a coworker",
			ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano),
			ExpiresAt:  now.Add(23 * time.Hour).Format(time.RFC3339Nano),
			Tags:       []string{"test", "reversal"},
			Mechanism:  "show evidence to the audience before the lead misreads it",
			Characters: []string{"careful lead", "coworker"},
			Uses:       []string{"plant evidence early"},
			Pitfalls:   []string{"do not rely on buzzwords alone"},
			Sources:    []data.MemeSource{{Title: "fixture", URL: "https://example.com/knowledge-retrieve-fixture"}},
		},
		Status:     "verified",
		VerifiedAt: now.Format(time.RFC3339Nano),
		Revision:   3,
	}
	if allowed {
		m.ModelInputPermission = &data.KnowledgeModelInputPermission{
			Status: "allowed", Revision: 1, Basis: "original test material explicitly allows model input",
			ValidUntil: &until, GrantedBy: domain.ID(), GrantedAt: &now, SourceDigest: data.KnowledgeMemeSourceDigest(m),
		}
	}
	return m
}

func retrieveErrorCode(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := err.(*domain.Error); ok {
		return e.Code
	}
	return err.Error()
}

func TestRetrieveEmptyQueryRejected(t *testing.T) {
	_, err := RetrieveFromCorpus(nil, RetrieveRequest{Query: "  ", Purpose: RetrievePurposeModelInput}, time.Now().UTC())
	if retrieveErrorCode(err) != "invalid_argument" {
		t.Fatalf("empty query: %v", err)
	}
}

func TestRetrieveNoHitHonestEmpty(t *testing.T) {
	m := retrieveFixtureMeme(true)
	out, err := RetrieveFromCorpus([]data.KnowledgeMeme{m}, RetrieveRequest{Query: "totally-unrelated-token-xyz", Purpose: RetrievePurposeModelInput}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "no_hit" || len(out.Hits) != 0 || out.Engine != RetrieveEngine || out.MatchedDocuments != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestRetrievePermissionDeniedNeverReturnsBody(t *testing.T) {
	m := retrieveFixtureMeme(false)
	out, err := RetrieveFromCorpus([]data.KnowledgeMeme{m}, RetrieveRequest{Query: "misunderstanding coworker", Purpose: RetrievePurposeModelInput}, time.Now().UTC())
	if retrieveErrorCode(err) != "knowledge_permission_unavailable" {
		t.Fatalf("want permission error, got %v", err)
	}
	if len(out.Hits) != 0 {
		t.Fatalf("denied body leaked: %+v", out.Hits)
	}
	if out.DeniedOrUnknownMatched != 1 || out.MatchedDocuments != 1 {
		t.Fatalf("%+v", out)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), m.Summary) || strings.Contains(string(raw), m.Mechanism) {
		t.Fatal("response carried denied prose")
	}
}

func TestRetrieveAllowedKeywordHits(t *testing.T) {
	allowed := retrieveFixtureMeme(true)
	denied := retrieveFixtureMeme(false)
	denied.Title = "unrelated denied title"
	denied.Summary = "no overlapping tokens for the query path"
	denied.Mechanism = "none"
	denied.Tags = []string{"other"}
	denied.Characters = nil
	denied.Uses = nil
	denied.Pitfalls = nil
	out, err := RetrieveFromCorpus([]data.KnowledgeMeme{allowed, denied}, RetrieveRequest{Query: "information gap coworker", Purpose: RetrievePurposeModelInput, Limit: 5}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "ok" || len(out.Hits) == 0 || out.Engine != RetrieveEngine {
		t.Fatalf("%+v", out)
	}
	for _, hit := range out.Hits {
		if hit.Reference.KnowledgeID != allowed.ID {
			t.Fatalf("unexpected hit %+v", hit)
		}
		if hit.Text == "" || hit.ChunkID == "" || hit.Reference.PermissionRevision < 1 {
			t.Fatalf("incomplete hit %+v", hit)
		}
	}
}

func TestIndexModelInputChunksRequiresPermission(t *testing.T) {
	if _, _, err := IndexModelInputChunks(retrieveFixtureMeme(false), time.Now().UTC()); err == nil {
		t.Fatal("indexed without model_input permission")
	}
	chunks, ref, err := IndexModelInputChunks(retrieveFixtureMeme(true), time.Now().UTC())
	if err != nil || len(chunks) == 0 || ref.KnowledgeID == "" {
		t.Fatal(chunks, ref, err)
	}
}

func TestRetrieveUnsupportedPurposeNotFaked(t *testing.T) {
	_, err := RetrieveFromCorpus(nil, RetrieveRequest{Query: "x", Purpose: "adapt"}, time.Now().UTC())
	if retrieveErrorCode(err) != "invalid_argument" {
		t.Fatalf("%v", err)
	}
}