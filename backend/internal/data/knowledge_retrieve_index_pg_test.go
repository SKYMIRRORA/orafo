package data

import (
	"context"
	"testing"
	"time"

	"orafo/internal/domain"
)

// Isolated PG integration for durable keyword/tsvector retrieve chunks.
// Requires ORAFO_TEST_DATABASE_URL (schema-isolated via testStore); not the desktop app DB.
func TestKnowledgeRetrieveChunksPGKeywordTsvector(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()

	allowed, _, _ := grantKnowledgeFixture(t, s, p)

	// Second verified meme with overlapping Chinese tokens but NO model_input grant.
	deniedIn := knowledgeFixtureInput()
	deniedIn.ID = domain.ID()
	deniedIn.Title = "未许可的信息差同事夹具"
	deniedIn.Summary = "信息差让同事误判，但未授予 model_input"
	deniedIn.Mechanism = "信息差 同事 测试"
	denied, err := s.ImportKnowledgeMeme(ctx, p, deniedIn)
	if err != nil {
		t.Fatal(err)
	}
	denied, err = s.PatchKnowledgeMeme(ctx, p, denied.ID, denied.Revision, "verified", nil)
	if err != nil {
		t.Fatal(err)
	}

	docs, err := s.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) < 2 {
		t.Fatalf("corpus size %d", len(docs))
	}

	// Grant fixture uses Chinese body (信息差 / 同事 / 误会). Keyword = strpos on search_text.
	terms := []string{"信息差"}
	hits, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, terms, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("expected keyword hits from granted meme")
	}
	for _, h := range hits {
		if h.Reference.KnowledgeID != allowed.ID {
			t.Fatalf("denied/other body leaked via index: %+v", h)
		}
		if h.Body == "" || h.ChunkID == "" || h.Reference.PermissionRevision < 1 {
			t.Fatalf("incomplete hit %+v", h)
		}
		if h.Score < 1 {
			t.Fatalf("score %+v", h)
		}
	}

	var chunkCount int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&chunkCount); err != nil {
		t.Fatal(err)
	}
	if chunkCount < 1 {
		t.Fatal("granted meme not persisted in knowledge_retrieve_chunks")
	}
	var deniedChunks int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, denied.ID).Scan(&deniedChunks); err != nil {
		t.Fatal(err)
	}
	if deniedChunks != 0 {
		t.Fatalf("denied meme indexed: %d", deniedChunks)
	}

	// CJK honesty: title contains 误会反转 — strpos path, not zh FTS config.
	cjkHits, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, []string{"误会"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	foundCJK := false
	for _, h := range cjkHits {
		if h.Reference.KnowledgeID == allowed.ID {
			foundCJK = true
		}
	}
	if !foundCJK {
		t.Fatal("expected CJK strpos hit on granted fixture title")
	}

	// Latin scaffolding: index an English-only granted card and match via strpos (+ tsvector simple).
	engIn := knowledgeFixtureInput()
	engIn.ID = domain.ID()
	engIn.Title = "english keyword standin fixture"
	engIn.Summary = "information gap makes a careful lead misjudge a coworker"
	engIn.Mechanism = "show evidence before the lead misreads coworker signals"
	engIn.Tags = []string{"test", "reversal"}
	engIn.Characters = []string{"careful lead", "coworker"}
	engIn.Uses = []string{"plant evidence early"}
	engIn.Pitfalls = []string{"avoid buzzwords alone"}
	eng, err := s.ImportKnowledgeMeme(ctx, p, engIn)
	if err != nil {
		t.Fatal(err)
	}
	eng, err = s.PatchKnowledgeMeme(ctx, p, eng.ID, eng.Revision, "verified", nil)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().UTC().Add(time.Hour)
	if _, err = s.KnowledgeModelInputCommand(ctx, p, eng.ID, KnowledgeModelInputCommand{
		CommandID: domain.ID(), Action: "grant", ExpectedRevision: eng.Revision,
		Basis: "original english fixture allows model input", ValidUntil: &until,
	}); err != nil {
		t.Fatal(err)
	}
	docs, err = s.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	engHits, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, []string{"information", "gap", "coworker"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	foundEng := false
	for _, h := range engHits {
		if h.Reference.KnowledgeID == eng.ID {
			foundEng = true
		}
		if h.Reference.KnowledgeID == denied.ID {
			t.Fatalf("denied leaked: %+v", h)
		}
	}
	if !foundEng {
		t.Fatal("expected latin keyword/tsvector hits on english granted meme")
	}

	allowed, err = s.KnowledgeMeme(ctx, p, allowed.ID)
	if err != nil {
		t.Fatal(err)
	}
	withdraw := KnowledgeModelInputCommand{
		CommandID: domain.ID(), Action: "withdraw",
		ExpectedRevision: allowed.Revision, ExpectedPermissionRevision: allowed.ModelInputPermission.Revision,
	}
	if _, err := s.KnowledgeModelInputCommand(ctx, p, allowed.ID, withdraw); err != nil {
		t.Fatal(err)
	}
	var afterWithdraw int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&afterWithdraw); err != nil {
		t.Fatal(err)
	}
	if afterWithdraw != 0 {
		t.Fatalf("chunks remained after withdraw: %d", afterWithdraw)
	}
}

func TestKnowledgeRetrieveChunksPermissionPatchClearsIndex(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	allowed, _, _ := grantKnowledgeFixture(t, s, p)

	var before int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before < 1 {
		t.Fatal("expected grant to upsert retrieve chunks")
	}

	// Content/status patch clears model_input and must delete durable chunks in the same tx.
	allowed, err := s.KnowledgeMeme(ctx, p, allowed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchKnowledgeMeme(ctx, p, allowed.ID, allowed.Revision, "archived", nil); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != 0 {
		t.Fatalf("chunks remained after patch cleared permission: %d", after)
	}
}

func TestKnowledgeRetrieveChunksRegrantRestoresIndex(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	allowed, _, _ := grantKnowledgeFixture(t, s, p)

	allowed, err := s.KnowledgeMeme(ctx, p, allowed.ID)
	if err != nil {
		t.Fatal(err)
	}
	withdraw := KnowledgeModelInputCommand{
		CommandID: domain.ID(), Action: "withdraw",
		ExpectedRevision: allowed.Revision, ExpectedPermissionRevision: allowed.ModelInputPermission.Revision,
	}
	if _, err := s.KnowledgeModelInputCommand(ctx, p, allowed.ID, withdraw); err != nil {
		t.Fatal(err)
	}
	var mid int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&mid); err != nil {
		t.Fatal(err)
	}
	if mid != 0 {
		t.Fatalf("chunks after withdraw: %d", mid)
	}

	allowed, err = s.KnowledgeMeme(ctx, p, allowed.ID)
	if err != nil {
		t.Fatal(err)
	}
	until := now.Add(time.Hour)
	permRev := int64(0)
	if allowed.ModelInputPermission != nil {
		permRev = allowed.ModelInputPermission.Revision
	}
	if _, err := s.KnowledgeModelInputCommand(ctx, p, allowed.ID, KnowledgeModelInputCommand{
		CommandID: domain.ID(), Action: "grant", ExpectedRevision: allowed.Revision,
		ExpectedPermissionRevision: permRev,
		Basis:                      "original test material explicitly allows model input again", ValidUntil: &until,
	}); err != nil {
		t.Fatal(err)
	}
	var restored int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&restored); err != nil {
		t.Fatal(err)
	}
	if restored < 1 {
		t.Fatal("re-grant did not restore retrieve chunks")
	}

	docs, err := s.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, []string{"信息差"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range hits {
		if h.Reference.KnowledgeID == allowed.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("re-granted meme not searchable")
	}
}

func TestKnowledgeRetrieveEmptyCorpusHonestNoHit(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	docs, err := s.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	// Fresh workspace may still have zero verified memes.
	hits, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, []string{"nope-token-xyz"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("empty/no-match corpus invented hits: %+v", hits)
	}
	hits2, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, nil, []string{"nope-token-xyz"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits2) != 0 {
		t.Fatalf("nil corpus invented hits: %+v", hits2)
	}
}

func TestKnowledgeRetrieveGrantEmptyBodyFailsHonestly(t *testing.T) {
	// Grant must not succeed as a fake ingest when Build yields knowledge_unavailable.
	// Import always requires title/summary/mechanism via validate — so exercise Build shape
	// already covered in unit tests; here assert Replace empty fails before touching DB.
	err := ReplaceKnowledgeRetrieveChunksTx(context.Background(), nil, domain.ID(), nil)
	if err == nil {
		t.Fatal("empty replace must not succeed")
	}
	if e, ok := err.(*domain.Error); !ok || e.Code != "invalid_argument" {
		t.Fatalf("%v", err)
	}
}

func TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex(t *testing.T) {
	// Soft archive must not pretend to be live indexed content: corpus SQL is verified-only,
	// Patch status=archived clears model_input + deletes durable chunks in the same tx.
	s, p, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	allowed, _, _ := grantKnowledgeFixture(t, s, p)

	docs, err := s.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range docs {
		if d.ID == allowed.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("granted verified meme missing from corpus before archive")
	}
	hits, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs, []string{"信息差"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("expected pre-archive keyword hits")
	}

	allowed, err = s.KnowledgeMeme(ctx, p, allowed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchKnowledgeMeme(ctx, p, allowed.ID, allowed.Revision, "archived", nil); err != nil {
		t.Fatal(err)
	}

	docs2, err := s.ListKnowledgeRetrieveCorpus(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs2 {
		if d.ID == allowed.ID {
			t.Fatal("archived meme still in retrieve corpus")
		}
		if d.Status == "archived" {
			t.Fatalf("corpus leaked archived status: %s", d.ID)
		}
	}
	var chunks int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_retrieve_chunks WHERE workspace_id=$1 AND knowledge_id=$2`, p.WorkspaceID, allowed.ID).Scan(&chunks); err != nil {
		t.Fatal(err)
	}
	if chunks != 0 {
		t.Fatalf("archived meme still has retrieve chunks: %d", chunks)
	}
	// Searching prior corpus snapshot must not invent live hits from deleted chunks either.
	hits2, err := s.SyncAndSearchKnowledgeRetrieve(ctx, p, docs2, []string{"信息差"}, 8, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits2 {
		if h.Reference.KnowledgeID == allowed.ID {
			t.Fatalf("archived knowledge still returned as hit: %+v", h)
		}
	}

	// List API used alongside retrieve must agree: default + status=verified never surface archived as live/indexable.
	defaultList, err := s.KnowledgeMemes(ctx, p, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	verifiedList, err := s.KnowledgeMemes(ctx, p, "", "verified", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range append(append([]KnowledgeMeme{}, defaultList.Items...), verifiedList.Items...) {
		if item.ID == allowed.ID {
			t.Fatalf("list leaked archived meme as live (status=%s filter path)", item.Status)
		}
		if item.Status == "archived" {
			t.Fatalf("default/verified list leaked archived status: %s", item.ID)
		}
	}
	archivedList, err := s.KnowledgeMemes(ctx, p, "", "archived", "")
	if err != nil {
		t.Fatal(err)
	}
	foundArchived := false
	for _, item := range archivedList.Items {
		if item.ID == allowed.ID {
			foundArchived = true
			if item.Status != "archived" {
				t.Fatalf("explicit archived filter returned non-archived status: %s", item.Status)
			}
		}
	}
	if !foundArchived {
		t.Fatal("explicit status=archived must still return soft-archived management row")
	}
	// Corpus and live list views agree: archived id absent from both.
	for _, d := range docs2 {
		if d.ID == allowed.ID {
			t.Fatal("corpus/list agreement broken: id still in corpus")
		}
	}
}
