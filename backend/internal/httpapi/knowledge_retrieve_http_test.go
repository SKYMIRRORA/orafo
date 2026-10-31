package httpapi

import (
	"context"
	"net/http"
	"testing"

	"orafo/internal/domain"
)

// Boundary honesty for POST /knowledge/retrieve: empty/auth vs no_hit vs error codes.
// Requires ORAFO_TEST_DATABASE_URL (testAPI). Soft-archive list coverage lives in knowledge_memes_test.go.
func TestKnowledgeRetrieveHTTPBoundaryEmptyAuthNoHit(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "knowledge-retrieve-boundary-owner", "knowledge-retrieve-boundary-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/knowledge/retrieve"

	// Unauthenticated → 401 (middleware), not a fake empty retrieve.
	asRow(t, request(api, "POST", base, domain.Row{"query": "anything"}, nil, ""), 401)

	// Empty query → 400 invalid_argument (never 200 no_hit).
	row := asRow(t, request(api, "POST", base, domain.Row{"query": "  "}, cookie, ss.CSRFToken), 400)
	if row["code"] != "invalid_argument" {
		t.Fatalf("empty query code=%v", row["code"])
	}

	// Unsupported purpose → 400 invalid_argument.
	row = asRow(t, request(api, "POST", base, domain.Row{"query": "x", "purpose": "export"}, cookie, ss.CSRFToken), 400)
	if row["code"] != "invalid_argument" {
		t.Fatalf("bad purpose code=%v", row["code"])
	}

	// Bad limit → 400 invalid_argument.
	row = asRow(t, request(api, "POST", base, domain.Row{"query": "x", "limit": 99}, cookie, ss.CSRFToken), 400)
	if row["code"] != "invalid_argument" {
		t.Fatalf("bad limit code=%v", row["code"])
	}

	// Fresh workspace empty corpus → 200 status=no_hit (not an error).
	ok := asRow(t, request(api, "POST", base, domain.Row{"query": "anything-token"}, cookie, ss.CSRFToken), 200)
	if ok["status"] != "no_hit" {
		t.Fatalf("empty corpus status=%v body=%v", ok["status"], ok)
	}
	if ok["engine"] != "local_keyword_standin" || ok["matchStrategy"] != "strpos_and_tsvector_simple" {
		t.Fatalf("engine/strategy %+v", ok)
	}
	hits, _ := ok["hits"].([]any)
	if len(hits) != 0 {
		t.Fatalf("invented hits: %v", hits)
	}
}
