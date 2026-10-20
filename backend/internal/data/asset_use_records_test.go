package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func useRead(t *testing.T, s *Store, p Principal, pr domain.Project, asset string) domain.AssetUseRecord {
	t.Helper()
	r, e := s.AssetUseRecord(context.Background(), p, pr.ID, pr.BranchID, asset)
	if e != nil {
		t.Fatal(e)
	}
	return r
}

func TestAssetUseStoredHeaderAndAuditUseStandardUUIDShape(t *testing.T) {
	v := domain.UnknownAssetUseValues()
	r := domain.AssetUseRecord{ID: domain.ID(), WorkspaceID: domain.ID(), ProjectID: domain.ID(), AssetID: domain.ID(), SHA256: Hash("original"), Size: 42, Revision: 1, Values: v, ValuesDigest: domain.AssetUseValuesDigest(v), UpdatedAt: "2026-09-22T00:00:00Z", SourceAudit: []domain.AssetUseSourceAudit{}}
	if e := validateStoredAssetUse(r); e != nil {
		t.Fatal(e)
	}
	bad := r
	bad.ProjectID = "urn:uuid:" + r.ProjectID
	if errorCode(validateStoredAssetUse(bad)) != "asset_use_unavailable" {
		t.Fatal("archive identity would be unreadable by typed client")
	}
	a := domain.AssetUseSourceAudit{SourceWorkspaceID: r.WorkspaceID, SourceProjectID: r.ProjectID, SourceAssetID: r.AssetID, SourceRecordID: r.ID, SourceRevision: 1, SourceSHA256: r.SHA256, SourceSize: r.Size, SourceValuesDigest: r.ValuesDigest, ArchiveSHA256: Hash("archive"), ImportedBy: domain.ID(), ImportedAt: r.UpdatedAt}
	r.SourceAudit = []domain.AssetUseSourceAudit{a}
	if e := validateStoredAssetUse(r); e != nil {
		t.Fatal(e)
	}
	r.SourceAudit[0].SourceAssetID = "urn:uuid:" + a.SourceAssetID
	if errorCode(validateStoredAssetUse(r)) != "asset_use_unavailable" {
		t.Fatal("source audit accepted nonstandard identity")
	}
}
func useCommand(p Principal, pr domain.Project, r domain.AssetUseRecord, v domain.AssetUseValues) domain.Command {
	c := envelope(p, pr, "assetUse.save", domain.Row{"assetId": r.AssetID, "values": v, "reason": "记录实际用户提供的条件", "confirmImported": false}, nil, map[string]int64{r.ID: r.Revision})
	c.Scope.AssetIDs = []string{r.AssetID}
	return c
}
func useSave(t *testing.T, s *Store, p Principal, pr domain.Project, r domain.AssetUseRecord, v domain.AssetUseValues) domain.Command {
	t.Helper()
	c := useCommand(p, pr, r, v)
	res, e := s.Execute(context.Background(), p, c)
	if e != nil {
		t.Fatal(e)
	}
	if res.CommandID != c.CommandID || res.BranchID != pr.BranchID || res.Revisions[r.ID] != r.Revision+1 {
		t.Fatal("incorrect success identity", res)
	}
	return c
}
func TestAssetUseRecordCASHistoryAndSharedBranches(t *testing.T) {
	s, p, pr, assets, _ := assetOrgFixture(t)
	ctx := context.Background()
	r := useRead(t, s, p, pr, assets[0])
	if r.RegisteredBy != "" || r.RegisteredAt != "" || r.Revision != 1 || r.ValuesDigest != domain.AssetUseValuesDigest(domain.UnknownAssetUseValues()) {
		t.Fatal("invented initial declaration", r)
	}
	v := domain.UnknownAssetUseValues()
	v.SourceName = "用户提供材料"
	v.Proofs = []domain.AssetUseProof{{ID: domain.ID(), Title: "来源", Text: "这是用户说明，不是系统认证", URL: "https://example.invalid/proof"}}
	v.OriginalDistribution = "forbidden"
	c := useSave(t, s, p, pr, r, v)
	after := useRead(t, s, p, pr, r.AssetID)
	if after.RegisteredBy != p.UserID || after.Revision != 2 {
		t.Fatal(after)
	}
	if replay, e := s.Execute(ctx, p, c); e != nil || !replay.Replayed || replay.Revisions[r.ID] != 2 {
		t.Fatal("original receipt lost", e)
	}
	stale := useCommand(p, pr, r, v)
	if _, e := s.Execute(ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatal("stale overwrite", e)
	}
	useSave(t, s, p, pr, after, v)
	same := useRead(t, s, p, pr, r.AssetID)
	if same.Revision != 3 || same.ValuesDigest != after.ValuesDigest {
		t.Fatal("same-value ABA not versioned")
	}
	page, e := s.AssetUseHistory(ctx, p, pr.ID, pr.BranchID, r.AssetID, "", 1)
	if e != nil || len(page.Items) != 1 || page.Items[0].Record.Revision != 3 || page.NextCursor == "" {
		t.Fatal(page, e)
	}
	next, e := s.AssetUseHistory(ctx, p, pr.ID, pr.BranchID, r.AssetID, page.NextCursor, 1)
	if e != nil || len(next.Items) != 1 || next.Items[0].Record.Revision != 2 || next.NextCursor != "" {
		t.Fatal(next, e)
	}
	if _, e = s.AssetUseHistory(ctx, p, pr.ID, pr.BranchID, assets[1], page.NextCursor, 1); errorCode(e) != "invalid_argument" {
		t.Fatal("foreign cursor accepted", e)
	}
	branchID := domain.ID()
	currentProject, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	entityIDs := []string{}
	for _, ent := range currentProject.Entities {
		entityIDs = append(entityIDs, domain.String(ent, "id"))
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "branch.create", domain.Row{"id": branchID, "name": "同原件另方案"}, entityIDs, map[string]int64{pr.BranchID: currentProject.Project.BranchHeadRevision})); e != nil {
		t.Fatal(e)
	}
	copy := pr
	copy.BranchID = branchID
	other := useRead(t, s, p, copy, r.AssetID)
	if !reflect.DeepEqual(same, other) {
		t.Fatal("branch cloned global declaration")
	}
	before, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.AssetUseReceipt(ctx, p, pr.ID, pr.BranchID, r.AssetID, c.CommandID); e != nil {
		t.Fatal(e)
	}
	_ = useRead(t, s, p, pr, r.AssetID)
	afterSnap, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil || !reflect.DeepEqual(before, afterSnap) {
		t.Fatal("read changed snapshot", e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": c.CommandID}, nil, nil)); errorCode(e) != "not_undoable" {
		t.Fatal("generic undo bypass", e)
	}
}
func TestAssetUseRecordIndependentIdentityAuthorityArchive(t *testing.T) {
	s, p, pr, assets, _ := assetOrgFixture(t)
	ctx := context.Background()
	r := useRead(t, s, p, pr, assets[0])
	v := domain.UnknownAssetUseValues()
	v.CommercialUse = "forbidden"
	c := useSave(t, s, p, pr, r, v)
	other := useRead(t, s, p, pr, assets[1])
	if other.Values.CommercialUse != "unspecified" || other.ID == r.ID {
		t.Fatal("same byte identity inherited policy")
	}
	foreign, e := s.CreateProject(ctx, p, "另一项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.AssetUseRecord(ctx, p, foreign.ID, foreign.BranchID, r.AssetID); errorCode(e) != "not_found" {
		t.Fatal("cross project leak", e)
	}
	wrong := p
	wrong.WorkspaceID = domain.ID()
	if _, e = s.AssetUseRecord(ctx, wrong, pr.ID, pr.BranchID, r.AssetID); errorCode(e) != "not_found" {
		t.Fatal("cross workspace leak", e)
	}
	for _, role := range []string{"viewer", "reviewer"} {
		if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role=$1 WHERE workspace_id=$2 AND user_id=$3`, role, p.WorkspaceID, p.UserID); e != nil {
			t.Fatal(e)
		}
		current := useRead(t, s, p, pr, r.AssetID)
		if _, e = s.Execute(ctx, p, useCommand(p, pr, current, v)); errorCode(e) != "forbidden" {
			t.Fatal("stale owner bypass", role, e)
		}
		if _, e = s.AssetUseReceipt(ctx, p, pr.ID, pr.BranchID, r.AssetID, c.CommandID); e != nil {
			t.Fatal("readonly old receipt lost", e)
		}
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	currentProject, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "project.archive", domain.Row{"archived": true}, nil, map[string]int64{pr.ID: currentProject.Project.Revision})); e != nil {
		t.Fatal(e)
	}
	current := useRead(t, s, p, pr, r.AssetID)
	if _, e = s.Execute(ctx, p, useCommand(p, pr, current, v)); errorCode(e) != "project_archived" {
		t.Fatal("archived write", e)
	}
	if _, e = s.AssetUseReceipt(ctx, p, pr.ID, pr.BranchID, r.AssetID, c.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AssetUseRecord(ctx, p, pr.ID, pr.BranchID, r.AssetID); errorCode(e) != "not_found" {
		t.Fatal("revoked read", e)
	}
}
func TestAssetUseRecordConcurrentCASAndFixedIdentity(t *testing.T) {
	s, p, pr, assets, _ := assetOrgFixture(t)
	r := useRead(t, s, p, pr, assets[0])
	v := domain.UnknownAssetUseValues()
	v.SourceNotes = "相同底稿"
	a, b := useCommand(p, pr, r, v), useCommand(p, pr, r, v)
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for _, c := range []domain.Command{a, b} {
		wg.Add(1)
		go func(c domain.Command) { defer wg.Done(); _, e := s.Execute(context.Background(), p, c); errors <- e }(c)
	}
	wg.Wait()
	close(errors)
	pass, conflict := 0, 0
	for e := range errors {
		if e == nil {
			pass++
		} else if errorCode(e) == "revision_conflict" {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if pass != 1 || conflict != 1 {
		t.Fatal(pass, conflict)
	}
	if _, e := LoadAssetUseRecords(context.Background(), s.Pool, p, pr.ID, []domain.AssetUseIdentity{{AssetID: r.AssetID, SHA256: strings.Repeat("f", 64), Size: r.Size}}, false); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("wrong fixed bytes accepted", e)
	}
	if _, e := s.Pool.Exec(context.Background(), `UPDATE asset_use_records SET body=jsonb_set(body,'{commercialUse}','"invented"') WHERE id=$1`, r.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.AssetUseRecord(context.Background(), p, pr.ID, pr.BranchID, r.AssetID); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("bad policy passed", e)
	}
	if _, e := s.SnapshotBranch(context.Background(), p, pr.ID, pr.BranchID); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("ordinary snapshot silently omitted broken declarations", e)
	}
	if _, _, e := s.ArchiveSnapshot(context.Background(), p, pr.ID, pr.BranchID); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("export silently omitted broken declarations", e)
	}
	basis, e := snapshotLifecycleBasis(context.Background(), s.Pool, pr.ID, pr.BranchID)
	if e != nil || len(basis.Assets) == 0 || len(basis.AssetUseRecords) != 0 {
		t.Fatal("lifecycle technical basis could not record a past fact", e)
	}
}

func TestAssetUseRecordRevokedDuringReadPublishesNothing(t *testing.T) {
	s, p, pr, assets, _ := assetOrgFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	lock, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Rollback(context.Background())
	if _, e = lock.Exec(ctx, `LOCK TABLE asset_use_records IN ACCESS EXCLUSIVE MODE`); e != nil {
		t.Fatal(e)
	}
	pid := int64(lock.Conn().PgConn().PID())
	type result struct {
		record domain.AssetUseRecord
		err    error
	}
	done := make(chan result, 1)
	go func() { r, e := s.AssetUseRecord(ctx, p, pr.ID, pr.BranchID, assets[0]); done <- result{r, e} }()
	blocked := false
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if e = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); e != nil {
			t.Fatal(e)
		}
		if blocked {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !blocked {
		t.Fatal("record read did not reach real database lock")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if e = lock.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case res := <-done:
		if errorCode(res.err) != "forbidden" || res.record.ID != "" {
			t.Fatal("late revoked record leaked", res)
		}
	case <-ctx.Done():
		t.Fatal("read did not finish")
	}
}

func TestAssetUseRecordTriggerCreatesUnknownAndRejectsForeignScope(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	id := domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'metadata-only','text/plain',1,$4,'fixture-only')`, id, p.WorkspaceID, pr.ID, Hash("x")); e != nil {
		t.Fatal(e)
	}
	r := useRead(t, s, p, pr, id)
	if r.RegisteredBy != "" || r.RegisteredAt != "" || r.Revision != 1 || r.SHA256 != Hash("x") {
		t.Fatal("trigger invented user registration", r)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'invalid-scope','text/plain',1,$4,'fixture-only')`, domain.ID(), domain.ID(), pr.ID, Hash("x")); e == nil {
		t.Fatal("trigger accepted another workspace")
	}
	var count int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, pr.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal("failed insert partially persisted", count, e)
	}
}

func TestAssetUseMigrationBackfillsExistingOriginalWithoutRegistration(t *testing.T) {
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL to run real PostgreSQL migration")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_use_migration_" + strings.ReplaceAll(domain.ID(), "-", "")
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		admin.Close()
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &Store{Pool: pool}
	pre := t.TempDir()
	dir := filepath.Join("..", "..", "migrations")
	files, e := filepath.Glob(filepath.Join(dir, "*.sql"))
	if e != nil {
		t.Fatal(e)
	}
	for _, file := range files {
		name := filepath.Base(file)
		if name >= "038_" {
			continue
		}
		b, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(pre, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.Migrate(ctx, pre); e != nil {
		t.Fatal(e)
	}
	session, e := s.Setup(ctx, "old-schema-owner", "test-password-1234")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	// Build this historical fixture using its actual pre-038 schema. Current
	// CreateProject requires later command-admission migrations at startup.
	var historicalSchema bool
	if e = pool.QueryRow(ctx, `SELECT to_regclass('asset_use_records') IS NULL AND to_regclass('text_revision_admissions') IS NULL`).Scan(&historicalSchema); e != nil || !historicalSchema {
		t.Fatal("fixture is not a pre-038 schema", historicalSchema, e)
	}
	pr := domain.Project{ID: domain.ID(), WorkspaceID: p.WorkspaceID, BranchID: domain.ID(), BoardID: domain.ID(), TimelineID: domain.ID(), Name: "旧版原件迁移", Kind: "blank"}
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	for _, seed := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind) VALUES($1,$2,$3,$4,$5,$6,'blank')`, []any{pr.ID, p.WorkspaceID, pr.BranchID, pr.BoardID, pr.TimelineID, pr.Name}},
		{`INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id) VALUES($1,$2,$3,'旧主方案',$4,$5)`, []any{pr.BranchID, pr.ID, p.WorkspaceID, pr.BoardID, pr.TimelineID}},
		{`INSERT INTO boards(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'旧画布')`, []any{pr.BoardID, p.WorkspaceID, pr.ID, pr.BranchID}},
		{`INSERT INTO timelines(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'旧时间线')`, []any{pr.TimelineID, p.WorkspaceID, pr.ID, pr.BranchID}},
	} {
		if _, e = tx.Exec(ctx, seed.query, seed.args...); e != nil {
			t.Fatal(e)
		}
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	asset := domain.ID()
	if _, e = pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'before-038','text/plain',42,$4,'metadata-only')`, asset, p.WorkspaceID, pr.ID, Hash("preexisting-original")); e != nil {
		t.Fatal(e)
	}
	before, e := one(ctx, pool, "assets", asset, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx, dir); e != nil {
		t.Fatal(e)
	}
	r := useRead(t, s, p, pr, asset)
	if r.RegisteredBy != "" || r.RegisteredAt != "" || r.Revision != 1 || r.ImportedPending || r.ValuesDigest != domain.AssetUseValuesDigest(domain.UnknownAssetUseValues()) {
		t.Fatal("backfill invented registration", r)
	}
	after, e := one(ctx, pool, "assets", asset, pr.ID, false)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("migration changed original", e)
	}
	if e = s.Migrate(ctx, dir); e != nil {
		t.Fatal(e)
	}
	again := useRead(t, s, p, pr, asset)
	if !reflect.DeepEqual(r, again) {
		t.Fatal("repeated migrate changed head")
	}
}

func TestAssetUseBatchBudgetNeverReturnsPartialPolicies(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	v := domain.UnknownAssetUseValues()
	v.SourceNotes = strings.Repeat("s", 4000)
	v.RestrictionsText = strings.Repeat("r", 4000)
	for i := 0; i < 10; i++ {
		v.Proofs = append(v.Proofs, domain.AssetUseProof{ID: domain.ID(), Title: "声明材料", Text: strings.Repeat("x", 4000)})
	}
	if e := domain.ValidateAssetUseValues(v); e != nil {
		t.Fatal(e)
	}
	body, _ := json.Marshal(v)
	rows, e := s.Pool.Query(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) SELECT gen_random_uuid(),$1,$2,'budget metadata','text/plain',42,$3,'metadata-only' FROM generate_series(1,190) RETURNING id::text`, p.WorkspaceID, pr.ID, Hash("batch-original"))
	if e != nil {
		t.Fatal(e)
	}
	ids := []domain.AssetUseIdentity{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			t.Fatal(e)
		}
		ids = append(ids, domain.AssetUseIdentity{AssetID: id, SHA256: Hash("batch-original"), Size: 42})
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	rows.Close()
	if _, e = s.Pool.Exec(ctx, `UPDATE asset_use_records SET body=$1,values_digest=$2,registered_by=$3,registered_at=clock_timestamp(),revision=2 WHERE project_id=$4`, body, domain.AssetUseValuesDigest(v), p.UserID, pr.ID); e != nil {
		t.Fatal(e)
	}
	var before string
	if e = s.Pool.QueryRow(ctx, `SELECT md5(string_agg(to_jsonb(r)::text,'' ORDER BY id)) FROM asset_use_records r WHERE project_id=$1`, pr.ID).Scan(&before); e != nil {
		t.Fatal(e)
	}
	got, e := LoadAssetUseRecords(ctx, s.Pool, p, pr.ID, ids, false)
	if errorCode(e) != "asset_use_limit" || got != nil {
		t.Fatalf("budget returned partial declarations: %d %v", len(got), e)
	}
	got, e = LoadAssetUseRecords(ctx, s.Pool, p, pr.ID, ids[:5], false)
	if e != nil || len(got) != 5 {
		t.Fatal("bounded complete batch failed", e)
	}
	var after string
	if e = s.Pool.QueryRow(ctx, `SELECT md5(string_agg(to_jsonb(r)::text,'' ORDER BY id)) FROM asset_use_records r WHERE project_id=$1`, pr.ID).Scan(&after); e != nil || before != after {
		t.Fatal("read limit mutated declarations", e)
	}
}
func TestAssetUseArchivePreservesConditionsWithoutInheritedAllowance(t *testing.T) {
	s, p, pr, assets, _ := assetOrgFixture(t)
	ctx := context.Background()
	r := useRead(t, s, p, pr, assets[0])
	v := domain.UnknownAssetUseValues()
	v.Purposes = domain.AssetUsePurposes{Mode: "only", Values: []string{"internal_review"}}
	v.CommercialUse = "allowed"
	v.OriginalDistribution = "forbidden"
	v.RestrictionsText = "授权说明需核对"
	v.Expiry = domain.AssetUseExpiry{Mode: "at", At: "2025-01-01T00:00:00Z"}
	v.TimeZone = "UTC"
	useSave(t, s, p, pr, r, v)
	source, audit, e := s.ArchiveSnapshot(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	sourceBytes, _ := json.Marshal(source)
	auditBytes, _ := json.Marshal(audit)
	prepared := map[string]domain.Row{}
	for _, a := range source.Assets {
		row := fromAPI(a)
		row["storage_key"] = "metadata-fixture-only"
		prepared[domain.String(a, "id")] = row
	}
	operation := domain.ID()
	result, e := s.ImportProject(ctx, p, operation, Hash("use-record-archive"), "使用记录导入", source, prepared, auditBytes)
	if e != nil {
		t.Fatal(e)
	}
	mapped := useRead(t, s, p, result.Project, result.IDMap[r.AssetID])
	if mapped.ID != result.IDMap[r.ID] || mapped.ValuesDigest != domain.AssetUseValuesDigest(v) || !mapped.ImportedPending || len(mapped.SourceAudit) != 1 || mapped.SourceAudit[0].SourceAssetID != r.AssetID || mapped.SourceAudit[0].SourceProjectID != pr.ID || mapped.RegisteredBy != p.UserID {
		t.Fatal("import changed scope or erased policy", mapped)
	}
	evaluation := domain.EvaluateAssetUse(mapped, domain.AssetUseContext{Purpose: "public_distribution", Commercial: "yes"}, true, time.Now())
	statuses := map[string]bool{}
	for _, f := range evaluation.Findings {
		statuses[f.Status] = true
	}
	for _, state := range []string{"conflict", "expired", "manual_review"} {
		if !statuses[state] {
			t.Fatal("known imported restriction lost", state, evaluation)
		}
	}
	c := useSave(t, s, p, result.Project, mapped, v)
	_ = c
	mapped = useRead(t, s, p, result.Project, mapped.AssetID)
	if !mapped.ImportedPending {
		t.Fatal("ordinary edit silently confirmed imported allowance")
	}
	confirm := useCommand(p, result.Project, mapped, v)
	var payload domain.Row
	_ = json.Unmarshal(confirm.Payload, &payload)
	payload["confirmImported"] = true
	confirm.Payload, _ = json.Marshal(payload)
	if _, e = s.Execute(ctx, p, confirm); e != nil {
		t.Fatal(e)
	}
	confirmed := useRead(t, s, p, result.Project, mapped.AssetID)
	if confirmed.ImportedPending || !reflect.DeepEqual(confirmed.SourceAudit, mapped.SourceAudit) {
		t.Fatal("explicit confirmation erased source audit")
	}
	replayed, e := s.ImportProject(ctx, p, operation, Hash("use-record-archive"), "使用记录导入", source, prepared, auditBytes)
	if e != nil || !replayed.Replayed || replayed.Project.ID != result.Project.ID {
		t.Fatal("import replay changed identity", e)
	}
	legacy := source
	legacy.AssetUseRecords = nil
	old, e := s.ImportProject(ctx, p, domain.ID(), Hash("legacy-use-archive"), "旧版包", legacy, prepared, auditBytes)
	if e != nil {
		t.Fatal(e)
	}
	unknown := useRead(t, s, p, old.Project, old.IDMap[r.AssetID])
	if unknown.RegisteredBy != "" || unknown.ImportedPending || unknown.Values.CommercialUse != "unspecified" {
		t.Fatal("old archive invented registration")
	}
	after, _, e := s.ArchiveSnapshot(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	afterBytes, _ := json.Marshal(after)
	if string(sourceBytes) != string(afterBytes) {
		t.Fatal("import changed source")
	}
	bad := source
	bad.AssetUseRecords = append([]domain.AssetUseRecord{}, source.AssetUseRecords...)
	bad.AssetUseRecords[0].SHA256 = strings.Repeat("f", 64)
	if _, e = ValidateArchiveGraph(bad); errorCode(e) != "invalid_archive" {
		t.Fatal("mismatched original accepted", e)
	}
}
