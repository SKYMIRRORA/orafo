package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func archiveQuotaFixture(t *testing.T, sizes ...int64) (*Store, Principal, domain.Project, domain.Snapshot, map[string]domain.Row) {
	t.Helper()
	s, p, project := fixture(t)
	ctx := context.Background()
	for _, size := range sizes {
		// Deliberately share a checksum: capacity counts asset rows, not unique blobs.
		if _, err := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'quota fixture','image/png',$4,$5,'quota-fixture')`, domain.ID(), p.WorkspaceID, project.ID, size, Hash("same-quota-content")); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := s.Snapshot(ctx, p, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, p, project, snapshot, graphicArchivePrepared(snapshot)
}

func archiveQuotaCounts(t *testing.T, s *Store) []int64 {
	t.Helper()
	var counts [10]int64
	err := s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM projects),(SELECT count(*) FROM branches),(SELECT count(*) FROM boards),(SELECT count(*) FROM timelines),(SELECT count(*) FROM briefs),(SELECT count(*) FROM assets),(SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM project_imports),(SELECT count(*) FROM runtime_runs)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6], &counts[7], &counts[8], &counts[9])
	if err != nil {
		t.Fatal(err)
	}
	return counts[:]
}

func archiveQuotaReservation(t *testing.T, s *Store, p Principal, project domain.Project, size int64, state string, expires time.Time) {
	t.Helper()
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO upload_sessions(id,workspace_id,user_id,project_id,branch_id,name,kind,mime_type,size,sha256,chunk_size,state,expires_at) VALUES($1,$2,$3,$4,$5,'reserved.png','image','image/png',$6,$7,8,$8,$9)`, domain.ID(), p.WorkspaceID, p.UserID, project.ID, project.BranchID, size, Hash("reserved-quota-content"), state, expires)
	if err != nil {
		t.Fatal(err)
	}
}

func archiveQuotaSessionLock(t *testing.T, s *Store, workspace string) (int32, func()) {
	t.Helper()
	ctx := context.Background()
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	key := "orafo.upload:workspace:" + workspace
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, key); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	var once sync.Once
	return int32(conn.Conn().PgConn().PID()), func() {
		once.Do(func() {
			_, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, key)
			if err != nil {
				conn.Conn().Close(ctx)
			}
			conn.Release()
		})
	}
}

func archiveQuotaWaiters(t *testing.T, s *Store, owner int32, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var count int
		err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND (database,classid,objid,objsubid) IN (SELECT database,classid,objid,objsubid FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND granted)`, owner).Scan(&count)
		if err != nil {
			t.Fatal("waiting for common workspace lock", err)
		}
		if count == want {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("workspace lock waiters=%d want=%d", count, want)
		}
	}
}

func TestArchiveStorageQuotaIncludesUsedAndLiveReservationsAndReplays(t *testing.T) {
	s, p, project, snapshot, prepared := archiveQuotaFixture(t, 40)
	ctx := context.Background()
	archiveQuotaReservation(t, s, p, project, 20, "uploading", time.Now().Add(time.Hour))
	archiveQuotaReservation(t, s, p, project, 10, "checking", time.Now().Add(time.Hour))
	archiveQuotaReservation(t, s, p, project, 1000, "uploading", time.Now().Add(-time.Hour))
	for _, state := range []string{"completed", "cancelled", "failed", "expired"} {
		archiveQuotaReservation(t, s, p, project, 1000, state, time.Now().Add(time.Hour))
	}
	operation, hash, name := domain.ID(), Hash("quota-import"), "容量准入"
	before := archiveQuotaCounts(t, s)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "109")
	if _, err := s.ImportProject(ctx, p, operation, hash, name, snapshot, prepared, nil); errorCode(err) != "storage_quota_exceeded" {
		t.Fatal("used 40 + uploading 20 + checking 10 + incoming 40 must exceed 109", err)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("rejected import left partial authoring/receipt state", before, after)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "110")
	imported, err := s.ImportProject(ctx, p, operation, hash, name, snapshot, prepared, nil)
	if err != nil || imported.Replayed {
		t.Fatal("exact capacity must fit; inactive reservations must not count", imported, err)
	}
	usage, err := s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.StorageUsedBytes != 80 || usage.StorageReservedBytes != 30 {
		t.Fatal("same-SHA imported asset did not count as another row", usage, err)
	}
	before = archiveQuotaCounts(t, s)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replayed, err := s.ImportProject(ctx, p, operation, hash, name, snapshot, nil, nil)
	if err != nil || !replayed.Replayed || replayed.Project.ID != imported.Project.ID {
		t.Fatal("full quota must return the original same-ID import before preparation/admission", replayed, err)
	}
	for _, changed := range []struct{ hash, name string }{{Hash("different-package"), name}, {hash, "changed name"}} {
		if _, err = s.ImportProject(ctx, p, operation, changed.hash, changed.name, snapshot, prepared, nil); errorCode(err) != "idempotency_conflict" {
			t.Fatal("same identity with different input must reject before quota", err)
		}
	}
	if _, err = s.ImportProject(ctx, p, domain.ID(), hash, name, snapshot, prepared, nil); errorCode(err) != "storage_quota_exceeded" {
		t.Fatal("new ID must not reuse existing blob capacity", err)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("replay/conflict/rejection wrote extra rows", before, after)
	}
}

func TestArchiveStorageQuotaConcurrentImportsShareUploadWorkspaceLock(t *testing.T) {
	s, p, _, snapshot, prepared := archiveQuotaFixture(t, 40)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "80")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	owner, unlock := archiveQuotaSessionLock(t, s, p.WorkspaceID)
	defer unlock()
	type result struct {
		value ImportResult
		err   error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			value, err := s.ImportProject(ctx, p, domain.ID(), Hash("concurrent-quota"), "并发导入", snapshot, prepared, nil)
			results <- result{value, err}
		}()
	}
	archiveQuotaWaiters(t, s, owner, 2)
	unlock()
	succeeded, rejected := 0, 0
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err == nil && !r.value.Replayed {
			succeeded++
		} else if errorCode(r.err) == "storage_quota_exceeded" {
			rejected++
		} else {
			t.Fatal("unexpected concurrent import outcome", r)
		}
	}
	counts := archiveQuotaCounts(t, s)
	if succeeded != 1 || rejected != 1 || counts[0] != 2 || counts[5] != 2 || counts[8] != 1 || counts[9] != 0 {
		t.Fatal("concurrent imports exceeded capacity or left partial project", succeeded, rejected, counts)
	}
	usage, err := s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.StorageUsedBytes != 80 {
		t.Fatal(usage, err)
	}
}

func TestArchiveStorageQuotaConcurrentSameIdentityCountsOnce(t *testing.T) {
	s, p, _, snapshot, prepared := archiveQuotaFixture(t, 40)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "80")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	operation := domain.ID()
	start := make(chan struct{})
	type result struct {
		value ImportResult
		err   error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			value, err := s.ImportProject(ctx, p, operation, Hash("same-id-quota"), "原请求", snapshot, prepared, nil)
			results <- result{value, err}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.value.Project.ID != b.value.Project.ID || a.value.Replayed == b.value.Replayed {
		t.Fatal("same-ID concurrent retries did not resolve to one original", a, b)
	}
	counts := archiveQuotaCounts(t, s)
	if counts[0] != 2 || counts[5] != 2 || counts[8] != 1 {
		t.Fatal("same-ID retries duplicated rows", counts)
	}
}

func TestArchiveStorageQuotaCopyCountsNewRowsAndKeepsAuthoringOnlyImports(t *testing.T) {
	s, p, project, _, _ := archiveQuotaFixture(t, 40)
	ctx := context.Background()
	version, _, err := s.SaveCreationVersion(ctx, p, project.ID, SaveCreationVersion{OperationID: domain.ID(), Name: "固定原稿", ExpectedRevision: creationRevision(t, s, project.ID)})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "80")
	operation := domain.ID()
	copied, err := s.CopyCreationVersion(ctx, p, project.ID, version.ID, operation, "另开工程")
	if err != nil {
		t.Fatal(err)
	}
	before := archiveQuotaCounts(t, s)
	if _, err = s.CopyCreationVersion(ctx, p, project.ID, version.ID, domain.ID(), "再复制"); errorCode(err) != "storage_quota_exceeded" {
		t.Fatal("same physical SHA in a copy must count the new asset row", err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replayed, err := s.CopyCreationVersion(ctx, p, project.ID, version.ID, operation, "另开工程")
	if err != nil || !replayed.Replayed || replayed.Project.ID != copied.Project.ID {
		t.Fatal("copy replay was blocked by subsequently full quota", replayed, err)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("rejected/replayed copy left new rows", before, after)
	}
	plain, err := s.CreateProject(ctx, p, "纯稿件", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Snapshot(ctx, p, plain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportProject(ctx, p, domain.ID(), Hash("authoring-only"), "纯稿件回开", snapshot, map[string]domain.Row{}, json.RawMessage(`{}`)); err != nil {
		t.Fatal("no-new-media import must preserve project-creation semantics", err)
	}
	usage, err := s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.StorageUsedBytes != 80 || usage.StorageBytesEffective != 1 {
		t.Fatal("authoring-only import changed capacity policy or counted imaginary media", usage, err)
	}
}

func TestArchiveStorageQuotaInvalidPreparedSizesDoNotWrite(t *testing.T) {
	s, p, _, snapshot, prepared := archiveQuotaFixture(t, 40)
	for _, tc := range []struct {
		name string
		size any
	}{{"zero", 0}, {"negative", -1}, {"fraction", 0.5}, {"string", "40"}, {"null", nil}, {"bigint overflow", json.Number("9223372036854775808")}} {
		t.Run(tc.name, func(t *testing.T) {
			size := tc.size
			asset := domain.String(snapshot.Assets[0], "id")
			snapshot.Assets[0]["size"], prepared[asset]["size"] = size, size
			before := archiveQuotaCounts(t, s)
			if _, err := s.ImportProject(context.Background(), p, domain.ID(), Hash("invalid-size"), "非法字节数", snapshot, prepared, nil); errorCode(err) != "invalid_archive" {
				t.Fatal("invalid prepared size accepted", size, err)
			}
			if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
				t.Fatal("invalid size wrote partial project", before, after)
			}
		})
	}
}

func TestArchiveStorageQuotaRejectsAccumulationOverflow(t *testing.T) {
	s, p, _, snapshot, prepared := archiveQuotaFixture(t, 40, 40)
	// This integer survives the snapshot's float64 projection exactly, while
	// two new asset rows would overflow a signed bigint when added together.
	const size = int64(1) << 62
	byID := map[string]domain.Row{}
	for _, asset := range snapshot.Assets {
		id := domain.String(asset, "id")
		asset["size"], prepared[id]["size"] = size, size
		byID[id] = asset
	}
	for i := range snapshot.AssetUseRecords {
		record := &snapshot.AssetUseRecords[i]
		asset, ok := byID[record.AssetID]
		if !ok {
			t.Fatal("overflow fixture contains a foreign asset-use identity", record.AssetID)
		}
		record.Size, record.SHA256 = size, domain.String(asset, "sha256")
	}
	if _, err := ValidateArchiveGraph(snapshot); err != nil {
		t.Fatal("overflow fixture must pass the graph gate before storage admission", err)
	}
	before := archiveQuotaCounts(t, s)
	if _, err := s.ImportProject(context.Background(), p, domain.ID(), Hash("overflow-size"), "超大素材累计", snapshot, prepared, nil); errorCode(err) != "storage_quota_exceeded" {
		t.Fatal("incoming sum overflow must not bypass capacity", err)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("overflowed size wrote partial project", before, after)
	}
}

func TestArchiveMediaPublisherRejectionAndReplayDoNotPublish(t *testing.T) {
	s, p, _, snapshot, prepared := archiveQuotaFixture(t, 40)
	ctx := context.Background()
	before := archiveQuotaCounts(t, s)
	called := 0
	publish := func(context.Context) error { called++; return nil }
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "40")
	if _, err := s.ImportProjectWithMediaPublisher(ctx, p, domain.ID(), Hash("publisher-quota"), "容量拒绝", snapshot, prepared, nil, publish); errorCode(err) != "storage_quota_exceeded" {
		t.Fatal("quota rejection", err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "80")
	viewer := p
	viewer.Role = "viewer"
	if _, err := s.ImportProjectWithMediaPublisher(ctx, viewer, domain.ID(), Hash("publisher-permission"), "权限拒绝", snapshot, prepared, nil, publish); errorCode(err) != "forbidden" {
		t.Fatal("permission rejection", err)
	}
	invalid := snapshot
	invalid.Project.Kind = "unsupported"
	if _, err := s.ImportProjectWithMediaPublisher(ctx, p, domain.ID(), Hash("publisher-graph"), "图拒绝", invalid, prepared, nil, publish); errorCode(err) != "invalid_archive" {
		t.Fatal("graph rejection", err)
	}
	// This reaches the late project_imports receipt INSERT after authoring rows
	// have been written, then fails PostgreSQL's jsonb conversion before publish.
	if _, err := s.ImportProjectWithMediaPublisher(ctx, p, domain.ID(), Hash("publisher-sql"), "回执拒绝", snapshot, prepared, json.RawMessage(`{`), publish); err == nil {
		t.Fatal("invalid SQL receipt unexpectedly succeeded")
	}
	if called != 0 {
		t.Fatal("rejected import published staged media", called)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("rejected publisher import wrote partial rows", before, after)
	}
	operation, hash, name := domain.ID(), Hash("publisher-success"), "获准发布"
	imported, err := s.ImportProjectWithMediaPublisher(ctx, p, operation, hash, name, snapshot, prepared, nil, publish)
	if err != nil || called != 1 || imported.Replayed {
		t.Fatal("admitted import must publish exactly once", imported, called, err)
	}
	before = archiveQuotaCounts(t, s)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replayed, err := s.ImportProjectWithMediaPublisher(ctx, p, operation, hash, name, snapshot, nil, nil, publish)
	if err != nil || !replayed.Replayed || replayed.Project.ID != imported.Project.ID || called != 1 {
		t.Fatal("original identity must replay without publishing at full quota", replayed, called, err)
	}
	if _, err = s.ImportProjectWithMediaPublisher(ctx, p, operation, Hash("different-publisher-input"), name, snapshot, prepared, nil, publish); errorCode(err) != "idempotency_conflict" || called != 1 {
		t.Fatal("identity conflict must not publish", called, err)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("publisher replay or conflict added rows", before, after)
	}
}

func TestArchiveMediaPublisherRunsBeforeCommitAndFailureRollsBack(t *testing.T) {
	s, p, _, snapshot, prepared := archiveQuotaFixture(t, 40)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "80")
	ctx := context.Background()
	before := archiveQuotaCounts(t, s)
	operation, hash, name := domain.ID(), Hash("publisher-failure"), "发布回滚"
	failure := errors.New("staged media publisher failed")
	called := 0
	publish := func(ctx context.Context) error {
		called++
		// A second connection cannot observe any imported rows before publish.
		if visible := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, visible) {
			t.Fatal("import committed before media publication", before, visible)
		}
		// These transaction-held table locks show the final import/command/outbox
		// INSERTs have already run, even though their rows are still uncommitted.
		var receiptTables int
		if err := s.Pool.QueryRow(ctx, `SELECT count(DISTINCT relation) FROM pg_locks WHERE granted AND mode='RowExclusiveLock' AND relation IN (to_regclass('project_imports'),to_regclass('commands'),to_regclass('outbox'))`).Scan(&receiptTables); err != nil || receiptTables != 3 {
			t.Fatal("publisher ran before final SQL receipts", receiptTables, err)
		}
		conn, err := s.Pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		key := "orafo.upload:workspace:" + p.WorkspaceID
		var acquired bool
		if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1,0))`, key).Scan(&acquired); err != nil {
			t.Fatal(err)
		}
		if acquired {
			_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, key)
			t.Fatal("publisher ran without the workspace admission lock")
		}
		return failure
	}
	if _, err := s.ImportProjectWithMediaPublisher(ctx, p, operation, hash, name, snapshot, prepared, nil, publish); !errors.Is(err, failure) || called != 1 {
		t.Fatal("publisher error must return without commit", called, err)
	}
	if after := archiveQuotaCounts(t, s); !reflect.DeepEqual(before, after) {
		t.Fatal("publisher failure left committed project/assets/receipts", before, after)
	}
	// Rollback must release the workspace lock and leave the original operation
	// available, rather than consume its identity or record a fictitious result.
	imported, err := s.ImportProjectWithMediaPublisher(ctx, p, operation, hash, name, snapshot, prepared, nil, func(context.Context) error { called++; return nil })
	if err != nil || imported.Replayed || called != 2 {
		t.Fatal("publisher failure consumed the original identity or admission", imported, called, err)
	}
}
