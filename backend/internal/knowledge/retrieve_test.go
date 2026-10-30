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
	if out.Status != "no_hit" || len(out.Hits) != 0 || out.Engine != RetrieveEngine || out.MatchStrategy != MatchStrategyStrposTsvectorSimple || out.MatchedDocuments != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestRetrieveEmptyCorpusHonestNoHit(t *testing.T) {
	out, err := RetrieveFromCorpus(nil, RetrieveRequest{Query: "anything", Purpose: RetrievePurposeModelInput}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "no_hit" || len(out.Hits) != 0 || out.MatchedDocuments != 0 || out.DeniedOrUnknownMatched != 0 || out.IndexFailedMatched != 0 {
		t.Fatalf("empty corpus must be honest no_hit: %+v", out)
	}
	if out.Engine != RetrieveEngine || out.MatchStrategy != MatchStrategyStrposTsvectorSimple {
		t.Fatalf("engine/strategy %+v", out)
	}
	out2, err := RetrieveFromCorpus([]data.KnowledgeMeme{}, RetrieveRequest{Query: "anything", Purpose: RetrievePurposeModelInput}, time.Now().UTC())
	if err != nil || out2.Status != "no_hit" || len(out2.Hits) != 0 {
		t.Fatalf("empty slice corpus: %+v %v", out2, err)
	}
}

func retrieveEmptyBodyAllowed(t *testing.T) data.KnowledgeMeme {
	t.Helper()
	now, until := time.Now().UTC(), time.Now().UTC().Add(time.Hour)
	m := data.KnowledgeMeme{
		KnowledgeMemeInput: data.KnowledgeMemeInput{
			ID: domain.ID(), Title: "", Summary: "", Mechanism: "",
			ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano),
			ExpiresAt:  now.Add(23 * time.Hour).Format(time.RFC3339Nano),
			Sources:    []data.MemeSource{{Title: "fixture", URL: "https://example.com/empty-body"}},
		},
		Status: "verified", VerifiedAt: now.Format(time.RFC3339Nano), Revision: 2,
	}
	m.ModelInputPermission = &data.KnowledgeModelInputPermission{
		Status: "allowed", Revision: 1, Basis: "original test material explicitly allows model input",
		ValidUntil: &until, GrantedBy: domain.ID(), GrantedAt: &now, SourceDigest: data.KnowledgeMemeSourceDigest(m),
	}
	return m
}

func TestRetrieveIndexFailedEmptyBodyNotPermission(t *testing.T) {
	chunks, _, err := IndexModelInputChunks(retrieveEmptyBodyAllowed(t), time.Now().UTC())
	if retrieveErrorCode(err) != "knowledge_unavailable" {
		t.Fatalf("want knowledge_unavailable, got %v chunks=%v", err, chunks)
	}
	denied, indexFailed := classifyChunkBuildError(err)
	if denied || !indexFailed {
		t.Fatalf("classify: denied=%v indexFailed=%v", denied, indexFailed)
	}
	denied, indexFailed = classifyChunkBuildError(domain.E("knowledge_permission_unavailable", "x"))
	if !denied || indexFailed {
		t.Fatalf("permission classify: denied=%v indexFailed=%v", denied, indexFailed)
	}
	out := emptyRetrieveResponse(RetrieveRequest{Query: "x", Purpose: RetrievePurposeModelInput})
	out.MatchedDocuments = 1
	out.IndexFailedMatched = 1
	out, err = finalizeRetrieve(out, nil, 8)
	if retrieveErrorCode(err) != "knowledge_unavailable" {
		t.Fatalf("finalize want knowledge_unavailable, got %v / %+v", err, out)
	}
	if len(out.Hits) != 0 || out.Status == "ok" {
		t.Fatalf("fake success on index failure: %+v", out)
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
	if out.Status != "ok" || len(out.Hits) == 0 || out.Engine != RetrieveEngine || out.MatchStrategy != MatchStrategyStrposTsvectorSimple {
		t.Fatalf("%+v", out)
	}
	if out.IndexFailedMatched != 0 {
		t.Fatalf("unexpected indexFailedMatched %+v", out)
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

func TestRetrieveBadLimitRejected(t *testing.T) {
	for _, lim := range []int{-1, 21, 100} {
		_, err := RetrieveFromCorpus(nil, RetrieveRequest{Query: "x", Purpose: RetrievePurposeModelInput, Limit: lim}, time.Now().UTC())
		if retrieveErrorCode(err) != "invalid_argument" {
			t.Fatalf("limit=%d: %v", lim, err)
		}
	}
}

func TestRetrieveArchivedAndExpiredIgnoredAsNoHit(t *testing.T) {
	now := time.Now().UTC()
	archived := retrieveFixtureMeme(true)
	archived.Status = "archived"
	expired := retrieveFixtureMeme(true)
	expired.ExpiresAt = now.Add(-time.Hour).Format(time.RFC3339Nano)
	candidate := retrieveFixtureMeme(true)
	candidate.Status = "candidate"

	for _, tc := range []struct {
		name string
		docs []data.KnowledgeMeme
	}{
		{"archived", []data.KnowledgeMeme{archived}},
		{"expired", []data.KnowledgeMeme{expired}},
		{"candidate", []data.KnowledgeMeme{candidate}},
		{"mixed-non-live", []data.KnowledgeMeme{archived, expired, candidate}},
	} {
		out, err := RetrieveFromCorpus(tc.docs, RetrieveRequest{Query: "misunderstanding coworker", Purpose: RetrievePurposeModelInput}, now)
		if err != nil {
			t.Fatalf("%s: unexpected err %v", tc.name, err)
		}
		if out.Status != "no_hit" || len(out.Hits) != 0 || out.MatchedDocuments != 0 || out.DeniedOrUnknownMatched != 0 || out.IndexFailedMatched != 0 {
			t.Fatalf("%s must be honest no_hit (not error, not hits): %+v", tc.name, out)
		}
	}
}

func TestRetrieveBoundaryEmptyVsErrorVsArchivedMatrix(t *testing.T) {
	now := time.Now().UTC()
	allowed := retrieveFixtureMeme(true)
	denied := retrieveFixtureMeme(false)
	archived := retrieveFixtureMeme(true)
	archived.Status = "archived"
	type want struct {
		errCode string
		status  string
	}
	cases := []struct {
		name string
		docs []data.KnowledgeMeme
		req  RetrieveRequest
		want want
	}{
		{"empty-query", nil, RetrieveRequest{Query: " ", Purpose: RetrievePurposeModelInput}, want{errCode: "invalid_argument"}},
		{"bad-purpose", nil, RetrieveRequest{Query: "x", Purpose: "export"}, want{errCode: "invalid_argument"}},
		{"bad-limit", nil, RetrieveRequest{Query: "x", Purpose: RetrievePurposeModelInput, Limit: 99}, want{errCode: "invalid_argument"}},
		{"empty-corpus-no-hit", nil, RetrieveRequest{Query: "anything", Purpose: RetrievePurposeModelInput}, want{status: "no_hit"}},
		{"no-lexical-match-no-hit", []data.KnowledgeMeme{allowed}, RetrieveRequest{Query: "zzznomatchtoken", Purpose: RetrievePurposeModelInput}, want{status: "no_hit"}},
		{"archived-match-no-hit", []data.KnowledgeMeme{archived}, RetrieveRequest{Query: "misunderstanding coworker", Purpose: RetrievePurposeModelInput}, want{status: "no_hit"}},
		{"denied-only-permission", []data.KnowledgeMeme{denied}, RetrieveRequest{Query: "misunderstanding coworker", Purpose: RetrievePurposeModelInput}, want{errCode: "knowledge_permission_unavailable"}},
	}
	for _, tc := range cases {
		out, err := RetrieveFromCorpus(tc.docs, tc.req, now)
		code := retrieveErrorCode(err)
		if tc.want.errCode != "" {
			if code != tc.want.errCode {
				t.Fatalf("%s: err=%v want %s", tc.name, err, tc.want.errCode)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: unexpected err %v", tc.name, err)
		}
		if out.Status != tc.want.status || len(out.Hits) != 0 {
			t.Fatalf("%s: %+v", tc.name, out)
		}
	}
	// knowledge_unavailable: lexical match counted + indexFailed (empty searchable body cannot
	// also match terms via documentSearchBlob; finalize path is the honesty gate).
	out := emptyRetrieveResponse(RetrieveRequest{Query: "x", Purpose: RetrievePurposeModelInput})
	out.MatchedDocuments, out.IndexFailedMatched = 1, 1
	out, err := finalizeRetrieve(out, nil, 8)
	if retrieveErrorCode(err) != "knowledge_unavailable" || len(out.Hits) != 0 {
		t.Fatalf("index-failed finalize: %v %+v", err, out)
	}
}
