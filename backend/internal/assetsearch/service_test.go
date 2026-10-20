package assetsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type serviceFixture struct {
	service Service
	actor   data.Principal
	project domain.Project
}

func newServiceFixture(t *testing.T) serviceFixture {
	t.Helper()
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL for real isolated PostgreSQL and original-file integration tests")
	}
	// Originals are local to t.TempDir. Inherited supplier/S3 settings cannot
	// turn a search test or an upload fixture into an external request.
	t.Setenv("ORAFO_S3_ENDPOINT", "")
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "search_test_" + strings.ReplaceAll(domain.ID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	session, err := store.Setup(ctx, "search test owner", "search-test-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.CreateProject(ctx, session.Principal, "只读证据检索夹具", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	return serviceFixture{Service{Store: store, Assets: &assets.Service{Store: store, Root: t.TempDir()}}, session.Principal, project}
}

func (f serviceFixture) text(t *testing.T, name, content string) domain.Asset {
	t.Helper()
	a, _, err := f.service.Assets.RegisterOperationInBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID, "", domain.ID(), name, "text/plain", strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.MimeType, "text/") {
		t.Fatalf("fixture did not register a real text original: %+v", a)
	}
	return a
}

func (f serviceFixture) query(t *testing.T, q string, limit int, cursor string) domain.AssetSearchResult {
	t.Helper()
	v, err := f.service.Query(context.Background(), f.actor, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: q, Source: "text"}, limit, cursor)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func serviceErrorCode(err error) string {
	var e *domain.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func (f serviceFixture) unchangedState(t *testing.T) []byte {
	t.Helper()
	snapshot, err := f.service.Store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	var counts [7]int64
	err = f.service.Store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM outbox),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM transcription_jobs)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6])
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(struct {
		Snapshot domain.Snapshot
		Counts   [7]int64
	}{snapshot, counts})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestServicePGUTF8OriginalEvidenceAbsolutePositionsAndReadOnly(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	decoded := "引言😀e\u0301\r\n\r\n  😀e\u0301红色包装\r\n另一行红色\r\n \t\r\n" + strings.Repeat("长段前缀", 450) + "红色" + strings.Repeat("保留原文", 200)
	raw := "\ufeff" + decoded
	a := f.text(t, "同名原件.txt", raw)
	b := f.text(t, "同名原件.txt", "不同原件的红色证据")
	before := f.unchangedState(t)
	got := f.query(t, "红色", 20, "")
	if !got.Coverage.Complete || got.Coverage.Text.Searched != 2 || got.Counts.MatchedAssets != 2 || got.Counts.MatchedEvidence != 3 || len(got.Items) != 3 {
		t.Fatalf("same names collapsed or actual originals were not searched: %+v", got)
	}
	for _, hit := range got.Items {
		source := []rune(decoded)
		if hit.Asset.ID == b.ID {
			source = []rune("不同原件的红色证据")
		} else if hit.Asset.ID != a.ID {
			t.Fatal("foreign asset returned")
		}
		if hit.Source.TextSHA256 != digestText(string(source)) || hit.Source.ExtractorVersion != domain.AssetSearchExtractor {
			t.Fatalf("text identity does not represent exact decoded original: %+v", hit.Source)
		}
		if hit.Asset.ID == a.ID && (hit.Asset.SHA256 != digestText(raw) || hit.Asset.SHA256 == hit.Source.TextSHA256) {
			t.Fatal("original-byte hash was replaced by BOM-stripped display hash")
		}
		for _, match := range hit.Matches {
			if string(source[match.StartCp:match.EndCp]) != "红色" || string([]rune(hit.Excerpt.Text)[match.StartCp-hit.Excerpt.StartCp:match.EndCp-hit.Excerpt.StartCp]) != "红色" {
				t.Fatalf("query range is not an absolute source rune range: %+v", hit)
			}
		}
		evidence, err := f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, hit.EvidenceKey)
		if err != nil {
			t.Fatal(err)
		}
		if evidence.OriginalURL != "/api/v1/assets/"+hit.Asset.ID+"/file" || evidence.Window.Text != string(source[evidence.Window.StartCp:evidence.Window.EndCp]) || len([]rune(evidence.Window.Text)) > 2000 || evidence.Hit.Locator != hit.Locator {
			t.Fatalf("evidence changed source/paragraph/window identity: %+v", evidence)
		}
		for _, match := range evidence.Matches {
			if string(source[match.StartCp:match.EndCp]) != "红色" || match.StartCp < evidence.Window.StartCp || match.EndCp > evidence.Window.EndCp {
				t.Fatal("evidence highlight is outside exact source window")
			}
		}
		var key evidenceIdentity
		if err = decodeOpaque(hit.EvidenceKey, &key); err != nil {
			t.Fatal(err)
		}
		key.AssetSHA = strings.Repeat("0", 64)
		if _, err = f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, encode(key)); serviceErrorCode(err) != "search_evidence_stale" {
			t.Fatalf("tampered original SHA accepted: %v", err)
		}
	}
	if !bytes.Equal(before, f.unchangedState(t)) {
		t.Fatal("Query/Evidence changed snapshot or scheduled domain/runtime/ASR work")
	}
	path, err := f.service.Assets.Resolve(ctx, f.actor, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actual, []byte(raw)) {
		t.Fatalf("original bytes were normalized by read: %v", err)
	}
}

func TestServicePGCursorIncludesNonmatchingSourcesAndMetadataRevisions(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	f.text(t, "matches.txt", "needle one\n\nneedle two\n\nneedle three")
	nonmatching := f.text(t, "unmatched.txt", "ordinary unmatched source")
	first := f.query(t, "needle", 1, "")
	if first.NextCursor == "" || len(first.Items) != 1 || first.Counts.MatchedEvidence != 3 {
		t.Fatal("fixture did not create a paginated result")
	}
	seen := map[string]bool{first.Items[0].EvidenceKey: true}
	for cursor := first.NextCursor; cursor != ""; {
		page := f.query(t, "needle", 1, cursor)
		if len(page.Items) != 1 || page.Counts.MatchedEvidence != 3 || seen[page.Items[0].EvidenceKey] {
			t.Fatal("stable pagination repeated/omitted evidence")
		}
		seen[page.Items[0].EvidenceKey] = true
		cursor = page.NextCursor
	}
	if len(seen) != 3 {
		t.Fatal("pagination did not visit every source container")
	}
	path, err := f.service.Assets.Resolve(ctx, f.actor, nonmatching.ID)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("different unmatched bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	defer os.WriteFile(path, original, 0600)
	query := domain.AssetSearchQuery{Q: "needle", Source: "text"}
	if _, err = f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, query, 1, first.NextCursor); serviceErrorCode(err) != "search_cursor_stale" {
		t.Fatalf("nonmatching original read-state change did not stale cursor: %v", err)
	}
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	fresh := f.query(t, "needle", 1, "")
	if _, err = f.service.Store.Pool.Exec(ctx, `UPDATE asset_metadata SET purpose='still unmatched',revision=revision+1 WHERE asset_id=$1`, nonmatching.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, query, 1, fresh.NextCursor); serviceErrorCode(err) != "search_cursor_stale" {
		t.Fatalf("nonmatching metadata revision absent from cursor digest: %v", err)
	}
	if _, err = f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: "other", Source: "text"}, 1, fresh.NextCursor); serviceErrorCode(err) != "invalid_argument" {
		t.Fatalf("cursor can switch query: %v", err)
	}
}

func TestServicePGMissingOriginalIsPartialAndEvidenceRetryIsReadOnly(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	missing := f.text(t, "read-failure.txt", "needle in original to be temporarily unavailable")
	f.text(t, "available.txt", "needle remains readable")
	first := f.query(t, "needle", 20, "")
	key := ""
	for _, hit := range first.Items {
		if hit.Asset.ID == missing.ID {
			key = hit.EvidenceKey
		}
	}
	if key == "" {
		t.Fatal("missing evidence baseline")
	}
	path, err := f.service.Assets.Resolve(ctx, f.actor, missing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+".held"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(path+".held", path)
	before := f.unchangedState(t)
	got := f.query(t, "needle", 20, "")
	if got.Coverage.Complete || got.Counts.Complete || got.Coverage.Text.ReadFailed != 1 || got.Coverage.Text.Searched != 1 || got.Counts.MatchedAssets != 1 || len(got.Items) != 1 {
		t.Fatalf("read failure became a complete empty result: %+v", got)
	}
	if _, err = f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, key); serviceErrorCode(err) != "search_source_unavailable" {
		t.Fatalf("unavailable original evidence gave false/stale content: %v", err)
	}
	if err = os.Rename(path+".held", path); err != nil {
		t.Fatal(err)
	}
	if evidence, err := f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, key); err != nil || evidence.Window.Text != "needle in original to be temporarily unavailable" {
		t.Fatalf("GET-style original retry did not recover same identity: %+v %v", evidence, err)
	}
	if !bytes.Equal(before, f.unchangedState(t)) {
		t.Fatal("read failure/recovery created a mutation or model job")
	}
}

func TestServicePGScopesRevocationAndEvidenceRevision(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	a := f.text(t, "needle original.txt", "needle source text")
	other, err := f.service.Store.CreateProject(ctx, f.actor, "其他项目", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	key := f.query(t, "needle", 20, "").Items[0].EvidenceKey
	if _, err = f.service.Query(ctx, f.actor, f.project.ID, other.BranchID, domain.AssetSearchQuery{Q: "needle"}, 20, ""); serviceErrorCode(err) != "not_found" {
		t.Fatalf("foreign project branch accepted: %v", err)
	}
	if _, err = f.service.Evidence(ctx, f.actor, other.ID, other.BranchID, key); serviceErrorCode(err) != "invalid_argument" {
		t.Fatalf("original key works in another project: %v", err)
	}
	var rewritten evidenceIdentity
	if err = decodeOpaque(key, &rewritten); err != nil {
		t.Fatal(err)
	}
	rewritten.Scope.Project, rewritten.Scope.Branch = other.ID, other.BranchID
	if _, err = f.service.Evidence(ctx, f.actor, other.ID, other.BranchID, encode(rewritten)); serviceErrorCode(err) != "not_found" {
		t.Fatalf("rewritten scope fetched an external asset: %v", err)
	}
	wrongWorkspace := f.actor
	wrongWorkspace.WorkspaceID = domain.ID()
	if _, err = f.service.Query(ctx, wrongWorkspace, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: "needle"}, 20, ""); serviceErrorCode(err) != "not_found" {
		t.Fatalf("workspace isolation failed: %v", err)
	}
	metadata, err := f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: "needle", Source: "metadata"}, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	metadataKey := ""
	for _, hit := range metadata.Items {
		if hit.Source.Field == "displayName" {
			metadataKey = hit.EvidenceKey
		}
	}
	if metadataKey == "" {
		t.Fatal("missing saved displayName evidence")
	}
	if _, err = f.service.Store.Pool.Exec(ctx, `UPDATE asset_metadata SET revision=revision+1 WHERE asset_id=$1`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, metadataKey); serviceErrorCode(err) != "search_evidence_stale" {
		t.Fatalf("unchanged text but changed source revision kept an old identity: %v", err)
	}
	if err = f.service.Store.GrantTier(ctx, f.actor.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	invite, err := f.service.Store.CreateInvitation(ctx, f.actor, "viewer", 1)
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := f.service.Store.AcceptInvitation(ctx, domain.String(invite, "token"), "search-viewer", "search-viewer-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	read, err := f.service.Query(ctx, viewer.Principal, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: "needle", Source: "text"}, 20, "")
	if err != nil || len(read.Items) != 1 {
		t.Fatalf("authorized viewer cannot search: %+v %v", read, err)
	}
	if _, err = f.service.Evidence(ctx, viewer.Principal, f.project.ID, f.project.BranchID, key); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, viewer.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Query(ctx, viewer.Principal, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: "needle"}, 20, ""); serviceErrorCode(err) != "not_found" {
		t.Fatalf("revoked reader retained query access: %v", err)
	}
	if _, err = f.service.Evidence(ctx, viewer.Principal, f.project.ID, f.project.BranchID, key); serviceErrorCode(err) != "not_found" {
		t.Fatalf("revoked reader retained evidence/cached original access: %v", err)
	}
}

func TestServicePGManyParagraphsReturnBoundedPageAndExactCount(t *testing.T) {
	f := newServiceFixture(t)
	const count = 20000
	var text strings.Builder
	for i := 0; i < count; i++ {
		fmt.Fprintf(&text, "needle paragraph %05d\n\n", i)
	}
	f.text(t, "many-paragraphs.txt", text.String())
	before := f.unchangedState(t)
	first := f.query(t, "needle", 3, "")
	if first.Counts.MatchedEvidence != count || first.Counts.MatchedAssets != 1 || len(first.Items) != 3 || !first.Coverage.Complete || first.NextCursor == "" {
		t.Fatalf("many-container count/page incorrect: %+v", first.Counts)
	}
	encoded, err := json.Marshal(first)
	if err != nil || len(encoded) > 20000 {
		t.Fatalf("bounded page retained full matched paragraphs in response: %d %v", len(encoded), err)
	}
	second := f.query(t, "needle", 3, first.NextCursor)
	if len(second.Items) != 3 || second.Counts != first.Counts || second.Items[0].Source.Paragraph != 4 || reflect.DeepEqual(first.Items, second.Items) {
		t.Fatal("large result pagination lost exact position")
	}
	if !bytes.Equal(before, f.unchangedState(t)) {
		t.Fatal("large query created a persistent index or domain mutation")
	}
	// This verifies the observable page/count contract, not a peak-heap benchmark.
	// Service.Query's visitor streams the identity hash and retains only the page;
	// no memory-usage claim is inferred solely from this response-size assertion.
}

func TestServicePGWhitespaceOriginalsConsumeWholeFileScanBudget(t *testing.T) {
	f := newServiceFixture(t)
	const size = 1 << 20
	for i, suffix := range []string{"\n", "\r", "\t"} {
		f.text(t, fmt.Sprintf("whitespace-%d.txt", i), strings.Repeat(" ", size-1)+suffix)
	}
	before := f.unchangedState(t)
	got := f.query(t, "needle", 20, "")
	if got.Coverage.Text.Eligible != 3 || got.Coverage.Text.Searched != 1 || got.Coverage.Text.BudgetSkipped != 2 || got.Coverage.Text.TooLarge != 0 || got.Coverage.Complete || got.Counts.Complete || got.Counts.MatchedEvidence != 0 || len(got.Items) != 0 {
		t.Fatalf("blank separators bypassed whole-original scan budget: %+v %+v", got.Coverage, got.Counts)
	}
	if !bytes.Equal(before, f.unchangedState(t)) {
		t.Fatal("budget-limited read changed original/domain state")
	}
}

func (f serviceFixture) command(t *testing.T, kind string, body domain.Row, ids []string, revisions map[string]int64) {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.Store.Execute(context.Background(), f.actor, domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: revisions, Payload: payload, CorrelationID: domain.ID()})
	if err != nil {
		t.Fatal(err)
	}
}

// These are saved media metadata and transcript documents, not generated ASR or
// a claim that a video decoder was exercised. Search reads current transcript
// text and validates it against the actual saved asset/Take rows.
func (f serviceFixture) transcriptMedia(t *testing.T, entity, name string) domain.TranscriptSource {
	t.Helper()
	if entity == "" {
		entity = domain.ID()
		f.command(t, "entity.create", domain.Row{"id": entity, "type": "note", "title": "转录固定来源"}, nil, nil)
	}
	asset, take := domain.ID(), domain.ID()
	source := domain.TranscriptSource{EntityID: entity, EntityRevision: 1, TakeID: take, TakeRevision: 1, AssetID: asset, SHA256: digestText(name), Name: name, MIME: "video/mp4", DurationTick: 12000, StartTick: 1000, EndTick: 5000, Timebase: 1000}
	f.command(t, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": name, "mime_type": "video/mp4", "size": 17, "sha256": source.SHA256, "storage_key": "search-service-transcript-fixture/" + asset, "duration_ms": source.DurationTick}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": name}}, []string{entity}, nil)
	return source
}

func (f serviceFixture) transcript(t *testing.T, source domain.TranscriptSource) (string, domain.TranscriptDocument) {
	t.Helper()
	id := domain.ID()
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Segments: []domain.TranscriptSegment{{ID: domain.ID(), StartTick: 1500, EndTick: 2500, Text: "😀e\u0301 当前红色校正正文", SpeakerID: "speaker-1", Alignment: "text_changed"}}, Speakers: []domain.TranscriptSpeaker{{ID: "speaker-1", Label: "未确认身份"}}}
	original := doc
	original.Segments = append([]domain.TranscriptSegment{}, doc.Segments...)
	original.Segments[0].Text, original.Segments[0].Alignment = "仅历史原稿不可命中", "provider"
	encodeJSON := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	_, err := f.service.Store.Pool.Exec(context.Background(), `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document,revision) VALUES($1,$2,$3,$4,$5,$6,$7,3)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, encodeJSON(source), encodeJSON(doc), encodeJSON(original))
	if err != nil {
		t.Fatal(err)
	}
	return id, doc
}

func (f serviceFixture) writeTranscriptFixture(t *testing.T, id string, source domain.TranscriptSource, doc domain.TranscriptDocument) {
	t.Helper()
	sourceJSON, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	docJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Store.Pool.Exec(context.Background(), `UPDATE transcripts SET source=$2,document=$3 WHERE id=$1`, id, string(sourceJSON), string(docJSON)); err != nil {
		t.Fatal(err)
	}
}

func (f serviceFixture) transcriptQuery(t *testing.T) domain.AssetSearchResult {
	t.Helper()
	v, err := f.service.Query(context.Background(), f.actor, f.project.ID, f.project.BranchID, domain.AssetSearchQuery{Q: "红色", Source: "transcript"}, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestServicePGTranscriptRejectsInvalidSourceAndSegmentEvidence(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	source := f.transcriptMedia(t, "", "immutable-transcript-source.mp4")
	id, doc := f.transcript(t, source)
	baseline := f.transcriptQuery(t)
	if len(baseline.Items) != 1 || baseline.Coverage.Transcript.Searched != 1 || !baseline.Coverage.Complete {
		t.Fatalf("valid saved transcript was not searchable: %+v", baseline)
	}
	key := baseline.Items[0].EvidenceKey
	for _, tc := range []struct {
		name   string
		change func(*domain.TranscriptSource, *domain.TranscriptSegment)
	}{
		{"missing_timebase", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.Timebase = 0 }},
		{"sample_timebase", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.Timebase = 48000 }},
		{"missing_duration", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.DurationTick = 0 }},
		{"duration_differs_from_asset", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.DurationTick++ }},
		{"missing_sha", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.SHA256 = "" }},
		{"sha_differs_from_asset", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.SHA256 = strings.Repeat("0", 64) }},
		{"negative_source_start", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.StartTick = -1 }},
		{"empty_source_range", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.EndTick = s.StartTick }},
		{"reversed_source_range", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.EndTick = s.StartTick - 1 }},
		{"source_past_original_duration", func(s *domain.TranscriptSource, _ *domain.TranscriptSegment) { s.EndTick = s.DurationTick + 1 }},
		{"segment_before_source", func(s *domain.TranscriptSource, v *domain.TranscriptSegment) { v.StartTick = s.StartTick - 1 }},
		{"segment_after_source", func(s *domain.TranscriptSource, v *domain.TranscriptSegment) { v.EndTick = s.EndTick + 1 }},
		{"empty_segment", func(_ *domain.TranscriptSource, v *domain.TranscriptSegment) { v.EndTick = v.StartTick }},
		{"reversed_segment", func(_ *domain.TranscriptSource, v *domain.TranscriptSegment) { v.EndTick = v.StartTick - 1 }},
		{"missing_alignment", func(_ *domain.TranscriptSource, v *domain.TranscriptSegment) { v.Alignment = "" }},
		{"unknown_alignment", func(_ *domain.TranscriptSource, v *domain.TranscriptSegment) { v.Alignment = "trusted" }},
		{"invalid_segment_id", func(_ *domain.TranscriptSource, v *domain.TranscriptSegment) {
			v.ID = "segment-outside-identity-contract"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changedSource, changedDoc := source, doc
			changedDoc.Segments = append([]domain.TranscriptSegment{}, doc.Segments...)
			tc.change(&changedSource, &changedDoc.Segments[0])
			// Keep ID, revision and text unchanged: rejection must come from
			// source validation, not merely a revision mismatch.
			f.writeTranscriptFixture(t, id, changedSource, changedDoc)
			defer f.writeTranscriptFixture(t, id, source, doc)
			before := f.unchangedState(t)
			got := f.transcriptQuery(t)
			if got.Coverage.TranscriptDocuments != 1 || got.Coverage.Transcript.Eligible != 1 || got.Coverage.Transcript.InvalidSource != 1 || got.Coverage.Transcript.Searched != 0 || got.Coverage.Transcript.BudgetSkipped != 0 || got.Coverage.Complete || got.Counts.Complete || got.Counts.MatchedEvidence != 0 || len(got.Items) != 0 {
				t.Fatalf("invalid current source was published or called complete: %+v", got)
			}
			if _, err := f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, key); serviceErrorCode(err) != "search_evidence_stale" {
				t.Fatalf("old evidence bypassed current source validation: %v", err)
			}
			if !bytes.Equal(before, f.unchangedState(t)) {
				t.Fatal("invalid-source reads changed transcript/domain/runtime state")
			}
		})
	}
	// Every permitted alignment remains visible verbatim. text_changed must not
	// be promoted to provider timing or silently hidden as an invalid source.
	for _, alignment := range []string{"provider", "text_changed", "human_checked"} {
		t.Run("valid_"+alignment, func(t *testing.T) {
			aligned := doc
			aligned.Segments = append([]domain.TranscriptSegment{}, doc.Segments...)
			aligned.Segments[0].Alignment = alignment
			f.writeTranscriptFixture(t, id, source, aligned)
			before := f.unchangedState(t)
			got := f.transcriptQuery(t)
			if len(got.Items) != 1 || got.Coverage.Transcript.InvalidSource != 0 || got.Coverage.Transcript.Searched != 1 || !got.Counts.Complete || got.Items[0].Source.Alignment != alignment {
				t.Fatalf("valid alignment was changed/rejected: %+v", got)
			}
			evidence, err := f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, got.Items[0].EvidenceKey)
			if err != nil || evidence.Hit.Source.Alignment != alignment || evidence.Window.Text != doc.Segments[0].Text {
				t.Fatalf("valid alignment evidence lost current text: %+v %v", evidence, err)
			}
			if !bytes.Equal(before, f.unchangedState(t)) {
				t.Fatal("valid transcript read mutated saved data")
			}
		})
	}
}

func TestServicePGTranscriptFixedSourceSurvivesTakeAdoptionRevision(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	source := f.transcriptMedia(t, "", "fixed-first-source.mp4")
	id, doc := f.transcript(t, source)
	first := f.transcriptQuery(t)
	if len(first.Items) != 1 {
		t.Fatalf("valid current transcript fixture missing: %+v", first)
	}
	key := first.Items[0].EvidenceKey
	selectTake := func(take string) {
		t.Helper()
		var takeRevision, entityRevision int64
		if err := f.service.Store.Pool.QueryRow(ctx, `SELECT k.revision,n.revision FROM takes k JOIN creative_entities n ON n.id=k.entity_id WHERE k.id=$1`, take).Scan(&takeRevision, &entityRevision); err != nil {
			t.Fatal(err)
		}
		f.command(t, "take.select", domain.Row{"id": take}, []string{source.EntityID}, map[string]int64{take: takeRevision, source.EntityID: entityRevision})
	}
	selectTake(source.TakeID)
	replacement := f.transcriptMedia(t, source.EntityID, "new-selected-source.mp4")
	selectTake(replacement.TakeID)
	var actualTakeRevision, actualEntityRevision int64
	var selected bool
	if err := f.service.Store.Pool.QueryRow(ctx, `SELECT k.revision,n.revision,k.selected FROM takes k JOIN creative_entities n ON n.id=k.entity_id WHERE k.id=$1`, source.TakeID).Scan(&actualTakeRevision, &actualEntityRevision, &selected); err != nil || selected || actualTakeRevision <= source.TakeRevision || actualEntityRevision <= source.EntityRevision {
		t.Fatalf("fixture did not change original adoption and both revisions: take=%d entity=%d selected=%v err=%v", actualTakeRevision, actualEntityRevision, selected, err)
	}
	before := f.unchangedState(t)
	got := f.transcriptQuery(t)
	if len(got.Items) != 1 || !got.Coverage.Complete || got.Coverage.Transcript.InvalidSource != 0 || got.Items[0].EvidenceKey != key || got.Items[0].Asset.ID != source.AssetID || got.Items[0].Asset.SHA256 != source.SHA256 || got.Items[0].Source.SourceID != id || got.Items[0].Source.TakeID != source.TakeID || got.Items[0].Source.Revision == nil || *got.Items[0].Source.Revision != 3 {
		t.Fatalf("adoption substituted the selected asset or invalidated fixed evidence: %+v", got)
	}
	evidence, err := f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, key)
	if err != nil || evidence.OriginalURL != "/api/v1/assets/"+source.AssetID+"/file" || evidence.Window.Text != doc.Segments[0].Text || evidence.Hit.Locator.StartTick != 1500 || evidence.Hit.Locator.EndTick != 2500 || evidence.Hit.Locator.Timebase != 1000 || evidence.Hit.Source.Alignment != "text_changed" {
		t.Fatalf("fixed evidence changed original milliseconds/text/alignment after adoption: %+v %v", evidence, err)
	}
	for _, match := range evidence.Matches {
		if string([]rune(doc.Segments[0].Text)[match.StartCp:match.EndCp]) != "红色" {
			t.Fatal("transcript match positions are not segment-local code points")
		}
	}
	if !bytes.Equal(before, f.unchangedState(t)) {
		t.Fatal("fixed source lookup mutated selected Take, transcript, or runtime")
	}
}

func TestServicePGMalformedTranscriptFieldsArePartialAndInvalidateCursor(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	source := f.transcriptMedia(t, "", "partially-damaged-transcripts.mp4")
	goodID, good := f.transcript(t, source)
	good.Segments = append(good.Segments, domain.TranscriptSegment{ID: domain.ID(), StartTick: 2600, EndTick: 3500, Text: "另一句合法红色正文", Alignment: "human_checked"})
	f.writeTranscriptFixture(t, goodID, source, good)
	badID, originallyValid := f.transcript(t, source)
	baseline := f.transcriptQuery(t)
	if len(baseline.Items) != 3 || baseline.Coverage.Transcript.Searched != 3 || !baseline.Coverage.Complete {
		t.Fatalf("valid transcript fixture is incomplete: %+v", baseline)
	}
	badKey := ""
	for _, hit := range baseline.Items {
		if hit.Source.SourceID == badID {
			badKey = hit.EvidenceKey
		}
	}
	if badKey == "" {
		t.Fatal("missing initially valid evidence identity")
	}
	for _, tc := range []struct {
		name, sql, firstJSON, nextJSON string
	}{
		{"segment_text_number", `UPDATE transcripts SET document=jsonb_set(document,'{segments,0,text}',$2::jsonb) WHERE id=$1`, `71`, `72`},
		{"source_duration_string", `UPDATE transcripts SET source=jsonb_set(source,'{durationTick}',$2::jsonb) WHERE id=$1`, `"bad-duration-A"`, `"bad-duration-B"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer f.writeTranscriptFixture(t, badID, source, originallyValid)
			if _, err := f.service.Store.Pool.Exec(ctx, tc.sql, badID, tc.firstJSON); err != nil {
				t.Fatal(err)
			}
			query := domain.AssetSearchQuery{Q: "红色", Source: "transcript"}
			before := f.unchangedState(t)
			first, err := f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, query, 1, "")
			if err != nil {
				t.Fatalf("one malformed typed field failed the whole query: %v", err)
			}
			if first.Coverage.TranscriptDocuments != 2 || first.Coverage.Transcript.Eligible != 3 || first.Coverage.Transcript.InvalidSource != 1 || first.Coverage.Transcript.Searched != 2 || first.Coverage.Complete || first.Counts.Complete || first.Counts.MatchedEvidence != 2 || first.Counts.MatchedAssets != 1 || len(first.Items) != 1 || first.NextCursor == "" || first.Items[0].Source.SourceID != goodID {
				t.Fatalf("malformed field hid other evidence or overstated coverage: %+v", first)
			}
			second, err := f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, query, 1, first.NextCursor)
			if err != nil || len(second.Items) != 1 || second.Items[0].Source.SourceID != goodID || second.Items[0].Source.SegmentID == first.Items[0].Source.SegmentID || second.NextCursor != "" || second.Counts != first.Counts {
				t.Fatalf("valid evidence after damaged row failed pagination: %+v %v", second, err)
			}
			for _, hit := range []domain.AssetSearchHit{first.Items[0], second.Items[0]} {
				if _, err = f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, hit.EvidenceKey); err != nil {
					t.Fatalf("damaged neighboring transcript denied valid evidence: %v", err)
				}
			}
			if _, err = f.service.Evidence(ctx, f.actor, f.project.ID, f.project.BranchID, badKey); serviceErrorCode(err) != "search_evidence_stale" {
				t.Fatalf("old malformed-source evidence must be stale, not content or internal error: %v", err)
			}
			if !bytes.Equal(before, f.unchangedState(t)) {
				t.Fatal("partial query/evidence changed corrupted or valid source/domain data")
			}
			// Both corrupt values decode to the same unusable typed value. Only
			// the saved raw record changed, without a revision/count/text change
			// in any valid record. Its byte identity must still expire the page.
			if _, err = f.service.Store.Pool.Exec(ctx, tc.sql, badID, tc.nextJSON); err != nil {
				t.Fatal(err)
			}
			before = f.unchangedState(t)
			if _, err = f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, query, 1, first.NextCursor); serviceErrorCode(err) != "search_cursor_stale" {
				t.Fatalf("raw damaged record changed without expiring old cursor: %v", err)
			}
			fresh, err := f.service.Query(ctx, f.actor, f.project.ID, f.project.BranchID, query, 1, "")
			if err != nil || fresh.Counts != first.Counts || !reflect.DeepEqual(fresh.Coverage, first.Coverage) {
				t.Fatalf("fresh partial search should retain the same valid coverage: %+v %v", fresh, err)
			}
			if !bytes.Equal(before, f.unchangedState(t)) {
				t.Fatal("stale-cursor recovery changed persistent data")
			}
		})
	}
}
