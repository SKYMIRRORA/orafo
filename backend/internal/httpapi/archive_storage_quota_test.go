package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/uploads"
)

func archiveHTTPQuotaFixture(t *testing.T) (*Server, *data.Store, data.Principal, domain.Project, []byte, domain.Asset, *http.Cookie, string) {
	t.Helper()
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "quota-owner", "password": "local-quota-password"}, nil, "")
	ss := asRow(t, setup, http.StatusCreated)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), Role: "owner"}
	project, err := store.CreateProject(ctx, p, "容量测试原工程", "narrative", "")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.Snapshot(ctx, p, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var content bytes.Buffer
	if err = png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 16, 10))); err != nil {
		t.Fatal(err)
	}
	asset, _, err := api.Assets.RegisterOperation(ctx, p, project.ID, domain.String(snapshot.Clips[0], "entityId"), domain.ID(), "quota-source.png", "", bytes.NewReader(content.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	archive := request(api, "GET", "/api/v1/projects/"+project.ID+"/export?format=zip", nil, cookie, "")
	if archive.Code != http.StatusOK {
		t.Fatal("export quota fixture", archive.Code, archive.Body.String())
	}
	return api, store, p, project, append([]byte(nil), archive.Body.Bytes()...), asset, cookie, csrf
}

func archiveHTTPQuotaCounts(t *testing.T, store *data.Store) []int64 {
	t.Helper()
	var counts [8]int64
	err := store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM projects),(SELECT count(*) FROM branches),(SELECT count(*) FROM assets),(SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM project_imports),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM upload_sessions)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6], &counts[7])
	if err != nil {
		t.Fatal(err)
	}
	return counts[:]
}

func TestArchiveHTTPStorageQuotaRejectsAtomicallyAndReplays(t *testing.T) {
	api, store, p, _, archive, asset, cookie, csrf := archiveHTTPQuotaFixture(t)
	ctx := context.Background()
	operation := domain.ID()
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(asset.Size, 10))
	before := archiveHTTPQuotaCounts(t, store)
	rejected := asRow(t, importRequest(api, archive, "容量回开", operation, cookie, csrf), http.StatusBadRequest)
	if rejected["code"] != "storage_quota_exceeded" {
		t.Fatal("ZIP import bypassed workspace capacity", rejected)
	}
	if after := archiveHTTPQuotaCounts(t, store); !reflect.DeepEqual(before, after) {
		t.Fatal("HTTP rejection left partial project/assets/receipts", before, after)
	}
	// Retry the rejected identity after capacity is available: the rejection did
	// not consume it or mutate the original content-addressed source.
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(2*asset.Size, 10))
	created := asRow(t, importRequest(api, archive, "容量回开", operation, cookie, csrf), http.StatusCreated)
	newID := domain.String(domain.DecodeRow(created["project"]), "id")
	usage, err := store.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.StorageUsedBytes != 2*asset.Size || created["replayed"] != false {
		t.Fatal("imported identical content did not count as a new asset row", created, usage, err)
	}
	before = archiveHTTPQuotaCounts(t, store)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replayed := asRow(t, importRequest(api, archive, "容量回开", operation, cookie, csrf), http.StatusOK)
	if replayed["replayed"] != true || domain.String(domain.DecodeRow(replayed["project"]), "id") != newID {
		t.Fatal("full quota blocked original HTTP import identity", replayed)
	}
	conflict := asRow(t, importRequest(api, archive, "改名复用身份", operation, cookie, csrf), http.StatusConflict)
	if conflict["code"] != "idempotency_conflict" {
		t.Fatal("changed request was treated as replay or capacity error", conflict)
	}
	if after := archiveHTTPQuotaCounts(t, store); !reflect.DeepEqual(before, after) {
		t.Fatal("replay/conflict added rows or dispatched", before, after)
	}
	file := request(api, "GET", "/api/v1/assets/"+asset.ID+"/file", nil, cookie, "")
	if file.Code != http.StatusOK || int64(file.Body.Len()) != asset.Size || data.Hash(file.Body.String()) != asset.SHA256 {
		t.Fatal("rejected import changed original asset bytes", file.Code)
	}
}

func TestArchiveHTTPStorageQuotaSerializesWithUploadReservation(t *testing.T) {
	api, store, p, project, archive, asset, cookie, csrf := archiveHTTPQuotaFixture(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(2*asset.Size, 10))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := store.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	key := "orafo.upload:workspace:" + p.WorkspaceID
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, key); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	var once sync.Once
	unlock := func() {
		once.Do(func() {
			_, err := conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1,0))`, key)
			if err != nil {
				conn.Conn().Close(context.Background())
			}
			conn.Release()
		})
	}
	defer unlock()
	owner := int32(conn.Conn().PgConn().PID())
	responses := make(chan *httptest.ResponseRecorder, 2)
	go func() { responses <- importRequest(api, archive, "并发容量回开", domain.ID(), cookie, csrf) }()
	go func() {
		responses <- request(api, "POST", "/api/v1/uploads", uploads.Input{ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, Name: "reserved.png", Kind: "image", MIME: "image/png", Size: asset.Size, SHA256: asset.SHA256}, cookie, csrf)
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var count int
		err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted AND (database,classid,objid,objsubid) IN (SELECT database,classid,objid,objsubid FROM pg_locks WHERE pid=$1 AND locktype='advisory' AND granted)`, owner).Scan(&count)
		if err != nil {
			t.Fatal("common upload/import workspace lock", err)
		}
		if count == 2 {
			break
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("upload/import workspace waiters=%d want=2", count)
		}
	}
	unlock()
	succeeded, rejected := 0, 0
	for i := 0; i < 2; i++ {
		response := <-responses
		if response.Code == http.StatusOK || response.Code == http.StatusCreated {
			succeeded++
		} else {
			body := asRow(t, response, http.StatusBadRequest)
			if body["code"] != "storage_quota_exceeded" {
				t.Fatal("unexpected concurrent admission error", body)
			}
			rejected++
		}
	}
	usage, err := store.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || succeeded != 1 || rejected != 1 || usage.StorageUsedBytes+usage.StorageReservedBytes != 2*asset.Size {
		t.Fatal("upload reservation and import oversubscribed capacity", succeeded, rejected, usage, err)
	}
	counts := archiveHTTPQuotaCounts(t, store)
	if counts[0] != 1+counts[5] || counts[2] != 1+counts[5] || counts[5]+counts[7] != 1 || counts[6] != 0 {
		t.Fatal("losing concurrent request left partial project/asset/upload or dispatched", counts)
	}
}
