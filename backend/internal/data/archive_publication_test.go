package data

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

type publicationFixture struct {
	mu         sync.Mutex
	objects    map[string]bool
	calls      int
	failAt     int
	inspectErr bool
	entered    chan struct{}
	proceed    chan struct{}
}

func (f *publicationFixture) Inspect(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.inspectErr {
		return false, errors.New("injected HEAD unavailable")
	}
	return f.objects[id], nil
}
func (f *publicationFixture) Publish(ctx context.Context, id string) error {
	f.mu.Lock()
	f.calls++
	call := f.calls
	f.mu.Unlock()
	if call == 1 && f.entered != nil {
		close(f.entered)
		select {
		case <-f.proceed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if call == f.failAt {
		return errors.New("injected Nth object publication failure")
	}
	f.objects[id] = true
	return nil
}
func publicationStatus(t *testing.T, s *Store, p Principal, operation, state string, reserved int64) domain.Row {
	t.Helper()
	row, err := s.ArchiveImportOperation(context.Background(), p, operation)
	if err != nil || domain.String(row, "state") != state || int64(domain.Number(row, "reservedBytes")) != reserved {
		t.Fatalf("status %s/%d: %#v %v", state, reserved, row, err)
	}
	return row
}
func TestArchivePublicationNthFailureRetainsQuotaAndResumesOriginal(t *testing.T) {
	s, p, project, v, prepared := archiveQuotaFixture(t, 17, 23)
	ctx := context.Background()
	op := domain.ID()
	sum := Hash("durable ZIP")
	portableAsset := domain.String(v.Assets[0], "id")
	prepared[portableAsset]["storage_key"] = "archive\\objects"
	f := &publicationFixture{objects: map[string]bool{}, failAt: 2}
	before := archiveQuotaCounts(t, s)
	if _, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "原导入", v, prepared, nil, f); errorCode(err) != "archive_import_unconfirmed" {
		t.Fatal(err)
	}
	publicationStatus(t, s, p, op, "awaiting_reconciliation", 40)
	prepared[portableAsset]["storage_key"] = "archive/objects"
	if after := archiveQuotaCounts(t, s); after[0] != before[0] || after[6] != before[6] {
		t.Fatal("partial project/receipt escaped rollback", after, before)
	}
	usage, err := s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.StorageUsedBytes != 40 || usage.StorageReservedBytes != 40 {
		t.Fatal(usage, err)
	}
	files, err := s.StorageFiles(ctx, p, StorageFilesInput{})
	if err != nil || len(files["archiveImports"].([]domain.Row)) != 1 {
		t.Fatal(files, err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "79")
	if _, err = s.ImportProject(ctx, p, domain.ID(), Hash("other ZIP"), "新导入", v, prepared, nil); errorCode(err) != "storage_quota_exceeded" {
		t.Fatal("unattached objects must consume quota", err)
	}
	if _, err = s.ImportProjectWithDurableMediaPublisher(ctx, p, op, Hash("changed ZIP"), "原导入", v, prepared, nil, f); errorCode(err) != "idempotency_conflict" {
		t.Fatal(err)
	}
	if f.calls != 2 {
		t.Fatal("changed payload published", f.calls)
	}
	firstAsset := domain.String(v.Assets[0], "id")
	previousName := prepared[firstAsset]["name"]
	prepared[firstAsset]["name"] = "changed metadata"
	if _, err = s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "原导入", v, prepared, nil, f); errorCode(err) != "idempotency_conflict" {
		t.Fatal("same archive identity must not accept changed object plan", err)
	}
	prepared[firstAsset]["name"] = previousName
	// A missing/unavailable observation cannot release an existing intent.
	f.inspectErr = true
	if _, err = s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "原导入", v, prepared, nil, f); errorCode(err) != "archive_import_unconfirmed" {
		t.Fatal(err)
	}
	publicationStatus(t, s, p, op, "awaiting_reconciliation", 40)
	f.inspectErr = false
	f.failAt = 0
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "80")
	result, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "原导入", v, prepared, nil, f)
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 3 {
		t.Fatal("already present original object was republished", f.calls)
	}
	publicationStatus(t, s, p, op, "committed", 0)
	if old, err := s.Snapshot(ctx, p, project.ID); err != nil || len(old.Assets) != 2 {
		t.Fatal("original graph no longer readable", old, err)
	}
	// Original legal replay precedes capacity admission and all object inspection.
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	f.inspectErr = true
	replay, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "原导入", v, prepared, nil, f)
	if err != nil || !replay.Replayed || replay.Project.ID != result.Project.ID || f.calls != 3 {
		t.Fatal(replay, err, f.calls)
	}
}
func TestArchivePublicationCommitFailuresAndAcknowledgementRecovery(t *testing.T) {
	for _, mode := range []string{"before_commit", "lost_ack", "unlock_connection_lost"} {
		t.Run(mode, func(t *testing.T) {
			s, p, _, v, prepared := archiveQuotaFixture(t, 19)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			// Real single-connection pool exercises admission, graph tx, observation,
			// session-unlock and Snapshot without nested pool acquisitions.
			cfg := s.Pool.Config()
			cfg.MaxConns = 1
			single, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			s.Pool = single
			t.Cleanup(single.Close)
			op := domain.ID()
			sum := Hash(mode)
			f := &publicationFixture{objects: map[string]bool{}}
			hook := &archivePublication{commit: func(ctx context.Context, tx pgx.Tx) error {
				if mode == "before_commit" {
					return errors.New("injected Commit failure before durable commit")
				}
				if err := tx.Commit(ctx); err != nil {
					return err
				}
				if mode == "unlock_connection_lost" {
					_ = tx.Conn().Close(ctx)
					return nil
				}
				return errors.New("injected successful COMMIT with lost acknowledgement")
			}}
			result, err := s.ImportProjectWithDurableMediaPublisher(context.WithValue(ctx, archivePublicationKey{}, hook), p, op, sum, "提交故障", v, prepared, nil, f)
			if mode == "before_commit" {
				if errorCode(err) != "archive_import_unconfirmed" {
					t.Fatal(err)
				}
				publicationStatus(t, s, p, op, "awaiting_reconciliation", 19)
				result, err = s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "提交故障", v, prepared, nil, f)
			}
			if err != nil || result.Project.ID == "" {
				t.Fatal(result, err)
			}
			publicationStatus(t, s, p, op, "committed", 0)
			if f.calls != 1 {
				t.Fatal("commit recovery republished immutable object", f.calls)
			}
			var projects, commands, locks int
			if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM project_imports),(SELECT count(*) FROM commands WHERE type='project.import'),(SELECT count(*) FROM pg_locks WHERE pid=pg_backend_pid() AND locktype='advisory')`).Scan(&projects, &commands, &locks); err != nil || projects != 1 || commands != 1 || locks != 0 {
				t.Fatal(projects, commands, locks, err)
			}
		})
	}
}
func TestArchivePublicationConcurrentSameOperationAndRevocation(t *testing.T) {
	s, p, _, v, prepared := archiveQuotaFixture(t, 21)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	op := domain.ID()
	sum := Hash("concurrent durable")
	f := &publicationFixture{objects: map[string]bool{}, entered: make(chan struct{}), proceed: make(chan struct{})}
	type response struct {
		result ImportResult
		err    error
	}
	results := make(chan response, 2)
	run := func() {
		r, e := s.ImportProjectWithDurableMediaPublisher(ctx, p, op, sum, "同一次", v, prepared, nil, f)
		results <- response{r, e}
	}
	go run()
	<-f.entered
	go run()
	close(f.proceed)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.result.Project.ID != second.result.Project.ID || f.calls != 1 || first.result.Replayed == second.result.Replayed {
		t.Fatal(first, second, f.calls)
	}
	// Existing physical bytes shared by another import are observed, never deleted.
	shared := &publicationFixture{objects: f.objects}
	if _, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, domain.ID(), Hash("shared ZIP"), "共享原件", v, prepared, nil, shared); err != nil || shared.calls != 0 {
		t.Fatal(err, shared.calls)
	}
	failedOp := domain.ID()
	failed := &publicationFixture{objects: map[string]bool{}, failAt: 1}
	if _, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, failedOp, Hash("revoked"), "权限", v, prepared, nil, failed); errorCode(err) != "archive_import_unconfirmed" {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, failedOp, Hash("revoked"), "权限", v, prepared, nil, failed); errorCode(err) != "forbidden" {
		t.Fatal("stale owner principal bypassed revocation", err)
	}
	if _, err := s.ArchiveImportOperation(ctx, p, failedOp); errorCode(err) != "forbidden" {
		t.Fatal(err)
	}
	var state string
	var reserved int64
	if err := s.Pool.QueryRow(ctx, `SELECT state,reserved_bytes FROM archive_import_operations WHERE id=$1`, archiveOperationID(p, failedOp)).Scan(&state, &reserved); err != nil || state != "awaiting_reconciliation" || reserved != 21 || failed.calls != 1 {
		t.Fatal(state, reserved, failed.calls, err)
	}
}
func TestArchivePublicationNoIntentCanReleaseReservation(t *testing.T) {
	s, p, _, v, prepared := archiveQuotaFixture(t)
	hook := &archivePublication{commit: func(context.Context, pgx.Tx) error {
		return errors.New("injected SQL commit failure before any media Publish")
	}}
	op := domain.ID()
	if _, err := s.ImportProjectWithDurableMediaPublisher(context.WithValue(context.Background(), archivePublicationKey{}, hook), p, op, Hash("no media"), "纯稿件", v, prepared, nil, nil); errorCode(err) != "archive_import_unconfirmed" {
		t.Fatal(err)
	}
	publicationStatus(t, s, p, op, "not_published", 0)
	if _, err := s.ImportProjectWithDurableMediaPublisher(context.Background(), p, op, Hash("no media"), "纯稿件", v, prepared, nil, nil); err != nil {
		t.Fatal("explicit retry of unentered publication must reuse original ID", err)
	}
	publicationStatus(t, s, p, op, "committed", 0)
}

func TestArchivePublicationTablesStayOutsideDocument(t *testing.T) {
	for _, name := range []string{"archive_import_operations", "archive_import_objects"} {
		if plane, ok := tablePlane(name); !ok || plane != planeRuntime {
			t.Fatal(name, plane, ok)
		}
		for _, spec := range snapshotDocumentTables {
			if spec.Name == name {
				t.Fatal("runtime journal entered project snapshot", name)
			}
		}
		for _, table := range branchResourceTables {
			if table == name {
				t.Fatal("runtime journal entered branch copy", name)
			}
		}
	}
}

func TestArchivePublicationRevokedBeforeFirstIntentReleasesKnownUnpublishedHold(t *testing.T) {
	s, p, project, v, prepared := archiveQuotaFixture(t, 29)
	ctx := context.Background()
	op := domain.ID()
	f := &publicationFixture{objects: map[string]bool{}}
	// Actual PostgreSQL fault injection at the admission commit boundary. The
	// revocation is durable before any publication intent can be entered.
	_, err := s.Pool.Exec(ctx, `CREATE FUNCTION revoke_archive_fixture() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE memberships SET role='viewer' WHERE workspace_id=NEW.workspace_id AND user_id=NEW.actor_id; RETURN NEW; END $$; CREATE TRIGGER revoke_archive_fixture AFTER INSERT ON archive_import_operations FOR EACH ROW EXECUTE FUNCTION revoke_archive_fixture()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportProjectWithDurableMediaPublisher(ctx, p, op, Hash("revoked before first intent"), "未发布", v, prepared, nil, f); errorCode(err) != "archive_import_unconfirmed" || f.calls != 0 {
		t.Fatal("revoked membership reached external publication", f.calls, err)
	}
	var state string
	var reserved int64
	if err = s.Pool.QueryRow(ctx, `SELECT state,reserved_bytes FROM archive_import_operations WHERE id=$1`, archiveOperationID(p, op)).Scan(&state, &reserved); err != nil || state != "not_published" || reserved != 0 {
		t.Fatal(state, reserved, err)
	}
	if _, err = s.Snapshot(ctx, p, project.ID); err != nil {
		t.Fatal("old original was removed or hidden", err)
	}
	if _, err = s.Pool.Exec(ctx, `DROP TRIGGER revoke_archive_fixture ON archive_import_operations; DROP FUNCTION revoke_archive_fixture()`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	result, err := s.ImportProjectWithDurableMediaPublisher(ctx, p, op, Hash("revoked before first intent"), "未发布", v, prepared, nil, f)
	if err != nil || result.Project.ID == "" || f.calls != 1 {
		t.Fatal(result, f.calls, err)
	}
	publicationStatus(t, s, p, op, "committed", 0)
}

func TestArchivePublicationLookupRecoversPreJournalReceipt(t *testing.T) {
	s, p, _, v, prepared := archiveQuotaFixture(t, 13)
	ctx := context.Background()
	op := domain.ID()
	result, err := s.ImportProject(ctx, p, op, Hash("legacy pre journal"), "历史原导入", v, prepared, nil)
	if err != nil {
		t.Fatal(err)
	}
	row, err := s.ArchiveImportOperation(ctx, p, op)
	if err != nil || row["state"] != "committed" || row["projectId"] != result.Project.ID || row["branchId"] != result.Project.BranchID || row["name"] != "历史原导入" {
		t.Fatal(row, err)
	}
	var journals int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM archive_import_operations`).Scan(&journals); err != nil || journals != 0 {
		t.Fatal("read-only legacy lookup fabricated a journal", journals, err)
	}
}
