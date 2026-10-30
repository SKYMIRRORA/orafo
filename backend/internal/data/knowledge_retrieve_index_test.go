package data

import (
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func retrieveIndexFixture(allowed bool) KnowledgeMeme {
	now, until := time.Now().UTC(), time.Now().UTC().Add(time.Hour)
	m := KnowledgeMeme{
		KnowledgeMemeInput: KnowledgeMemeInput{
			ID: domain.ID(), Title: "misunderstanding reversal fixture",
			Summary: "information gap makes a careful lead misjudge a coworker",
			ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano),
			ExpiresAt:  now.Add(23 * time.Hour).Format(time.RFC3339Nano),
			Tags:       []string{"test", "reversal"},
			Mechanism:  "show evidence to the audience before the lead misreads it",
			Characters: []string{"careful lead", "coworker"},
			Uses:       []string{"plant evidence early"},
			Pitfalls:   []string{"do not rely on buzzwords alone"},
			Sources:    []MemeSource{{Title: "fixture", URL: "https://example.com/knowledge-retrieve-index"}},
		},
		Status: "verified", VerifiedAt: now.Format(time.RFC3339Nano), Revision: 3,
	}
	if allowed {
		m.ModelInputPermission = &KnowledgeModelInputPermission{
			Status: "allowed", Revision: 1, Basis: "original test material explicitly allows model input",
			ValidUntil: &until, GrantedBy: domain.ID(), GrantedAt: &now, SourceDigest: KnowledgeMemeSourceDigest(m),
		}
	}
	return m
}

func TestBuildKnowledgeRetrieveChunksRequiresPermission(t *testing.T) {
	if _, _, err := BuildKnowledgeRetrieveChunks(retrieveIndexFixture(false), time.Now().UTC()); err == nil {
		t.Fatal("built chunks without model_input")
	} else if e, ok := err.(*domain.Error); !ok || e.Code != "knowledge_permission_unavailable" {
		t.Fatalf("%v", err)
	}
	chunks, ref, err := BuildKnowledgeRetrieveChunks(retrieveIndexFixture(true), time.Now().UTC())
	if err != nil || len(chunks) == 0 || ref.KnowledgeID == "" {
		t.Fatal(chunks, ref, err)
	}
	for _, c := range chunks {
		if c.Purpose != "model_input" || c.Body == "" || !strings.Contains(c.ChunkID, c.Field) {
			t.Fatalf("%+v", c)
		}
	}
}

func TestNormalizeKnowledgeRetrieveTerms(t *testing.T) {
	terms, err := NormalizeKnowledgeRetrieveTerms("  Information, gap; coworker|lead  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 4 || terms[0] != "information" {
		t.Fatalf("%v", terms)
	}
	if _, err := NormalizeKnowledgeRetrieveTerms("   "); err == nil {
		t.Fatal("empty accepted")
	}
}