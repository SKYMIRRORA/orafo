package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/minio/minio-go/v7"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"orafo/internal/uploads"
)

func uploadSum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func uploadWAV(size int) []byte {
	b := make([]byte, size)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(size-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 48000)
	binary.LittleEndian.PutUint32(b[28:], 96000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(size-44))
	return b
}
func uploadInput(p domain.Project, b []byte) uploads.Input {
	return uploads.Input{ID: domain.ID(), ProjectID: p.ID, BranchID: p.BranchID, Name: "采访原声-续传.wav", Kind: "audio", MIME: "audio/wav", Size: int64(len(b)), SHA256: uploadSum(b)}
}
func uploadResponse(t *testing.T, w *httptest.ResponseRecorder) uploads.Session {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("upload HTTP %d: %s", w.Code, w.Body.String())
	}
	var v uploads.Session
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func putPart(api *Server, in uploads.Input, part int, b []byte, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/uploads/%s/parts/%d?sha256=%s", in.ID, part, uploadSum(b)), bytes.NewReader(b))
	r.AddCookie(cookie)
	r.Header.Set("X-CSRF-Token", csrf)
	r.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}
func uploadFixture(t *testing.T) (*Server, *data.Store, data.Session, domain.Project, *http.Cookie) {
	t.Helper()
	api, store := testAPI(t)
	if os.Getenv("ORAFO_TEST_S3") == "1" {
		remote, e := objectstore.FromEnv()
		if e != nil || remote == nil {
			t.Fatal("S3 config missing", e)
		}
		remote.Bucket = "orafo-upload-test-" + domain.ID()[:8]
		api.Assets.ObjectStore = remote
		t.Cleanup(func() {
			ctx := context.Background()
			for object := range remote.Client.ListObjects(ctx, remote.Bucket, minio.ListObjectsOptions{Recursive: true}) {
				if object.Err == nil {
					remote.Client.RemoveObject(ctx, remote.Bucket, object.Key, minio.RemoveObjectOptions{})
				}
			}
			remote.Client.RemoveBucket(ctx, remote.Bucket)
		})
	}
	ss, e := store.Setup(context.Background(), "上传验证员", "resumable-test-password")
	if e != nil {
		t.Fatal(e)
	}
	project, e := store.CreateProject(context.Background(), ss.Principal, "分片验证专用", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	return api, store, ss, project, &http.Cookie{Name: "orafo_session", Value: ss.Token}
}

func TestResumableUploadInterruptRestartRepeatAndUnknownComplete(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	original := uploadWAV(17*1024*1024 + 44)
	in := uploadInput(p, original)
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", in, cookie, ss.CSRFToken))
	first := original[:uploads.ChunkSize]
	v := uploadResponse(t, putPart(api, in, 0, first, cookie, ss.CSRFToken))
	if v.ReceivedBytes != uploads.ChunkSize {
		t.Fatal("wrong confirmed progress")
	}
	// A fresh server/service simulates process restart; all confirmed state is DB/disk.
	api = New(store, &assets.Service{Store: store, Root: api.Assets.Root, ObjectStore: api.Assets.ObjectStore})
	v = uploadResponse(t, request(api, "GET", "/api/v1/uploads/"+in.ID, nil, cookie, ""))
	if len(v.Parts) != 1 {
		t.Fatal("restart lost chunk")
	}
	v = uploadResponse(t, putPart(api, in, 0, first, cookie, ss.CSRFToken))
	if v.ReceivedBytes != uploads.ChunkSize {
		t.Fatal("duplicate chunk inflated progress")
	}
	changed := append([]byte{}, first...)
	changed[500] = 1
	if putPart(api, in, 0, changed, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("changed chunk replaced immutable part")
	}
	for part := 1; part < int((in.Size+uploads.ChunkSize-1)/uploads.ChunkSize); part++ {
		end := min((part+1)*int(uploads.ChunkSize), len(original))
		uploadResponse(t, putPart(api, in, part, original[part*int(uploads.ChunkSize):end], cookie, ss.CSRFToken))
	}
	var results [3]uploads.Session
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := request(api, "POST", "/api/v1/uploads/"+in.ID+"/complete", nil, cookie, ss.CSRFToken)
			if w.Code != 200 {
				t.Errorf("concurrent complete HTTP %d: %s", w.Code, w.Body.String())
				return
			}
			json.Unmarshal(w.Body.Bytes(), &results[i])
		}(i)
	}
	wg.Wait()
	if results[0].State != "completed" || results[0].Result == nil {
		t.Fatal("complete missing output")
	}
	assetID := results[0].Result.Asset.ID
	for _, v := range results {
		if v.Result == nil || v.Result.Asset.ID != assetID || v.Result.Take.Selected {
			t.Fatal("complete duplicated or adopted asset")
		}
	}
	var count int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, p.ID).Scan(&count)
	if count != 1 {
		t.Fatal("more than one asset", count)
	}
	// Model process death after Asset commit but before session receipt commit.
	store.Pool.Exec(ctx, `UPDATE upload_sessions SET state='checking',result=NULL WHERE id=$1`, in.ID)
	v = uploadResponse(t, request(api, "GET", "/api/v1/uploads/"+in.ID, nil, cookie, ""))
	if v.State != "completed" || v.Result.Asset.ID != assetID {
		t.Fatal("lost complete receipt not reconciled")
	}
	if e := api.Uploads.Cleanup(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(api.Assets.Root, "uploads", in.ID)); !os.IsNotExist(e) {
		t.Fatal("staging not removed")
	}
	v = uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+in.ID+"/complete", nil, cookie, ss.CSRFToken))
	if v.Result.Asset.ID != assetID {
		t.Fatal("repeat complete required deleted staging")
	}
	path, e := api.Assets.Resolve(ctx, ss.Principal, assetID)
	if e != nil {
		t.Fatal(e)
	}
	actual, size, e := objectstore.HashFile(path)
	if e != nil || actual != in.SHA256 || size != in.Size {
		t.Fatal("stored original bytes differ")
	}
}

func TestResumableUploadLimitsQuotaTypeCancelExpiryAndRevocation(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	b := uploadWAV(128 * 1024)
	in := uploadInput(p, b)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "200000")
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", in, cookie, ss.CSRFToken))
	other := in
	other.ID = domain.ID()
	if request(api, "POST", "/api/v1/uploads", other, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("reservation did not enforce quota")
	}
	if request(api, "POST", "/api/v1/uploads", in, cookie, "").Code != 403 {
		t.Fatal("CSRF bypass")
	}
	v := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+in.ID+"/cancel", nil, cookie, ss.CSRFToken))
	if v.State != "cancelled" {
		t.Fatal("cancel not persisted")
	}
	if putPart(api, in, 0, b, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("cancel accepted new data")
	}
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", other, cookie, ss.CSRFToken))
	store.Pool.Exec(ctx, `UPDATE upload_sessions SET expires_at=now()-interval '1 second' WHERE id=$1`, other.ID)
	if putPart(api, other, 0, b, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("expired session accepted data")
	}
	if e := api.Uploads.Cleanup(ctx); e != nil {
		t.Fatal(e)
	}
	oversized := in
	oversized.ID = domain.ID()
	oversized.Kind = "image"
	oversized.Size = 50*1024*1024 + 1
	if request(api, "POST", "/api/v1/uploads", oversized, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("image limit bypass")
	}
	fake := []byte("this is not a decodable video")
	bad := uploadInput(p, fake)
	bad.Name = "伪装视频.mp4"
	bad.Kind = "video"
	bad.MIME = "video/mp4"
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", bad, cookie, ss.CSRFToken))
	uploadResponse(t, putPart(api, bad, 0, fake, cookie, ss.CSRFToken))
	if request(api, "POST", "/api/v1/uploads/"+bad.ID+"/complete", nil, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("fake media registered")
	}
	v = uploadResponse(t, request(api, "GET", "/api/v1/uploads/"+bad.ID, nil, cookie, ""))
	if v.State != "failed" {
		t.Fatal("probe failure missing state")
	}
	corrupt := uploadInput(p, b)
	corrupt.SHA256 = uploadSum([]byte("another original"))
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", corrupt, cookie, ss.CSRFToken))
	uploadResponse(t, putPart(api, corrupt, 0, b, cookie, ss.CSRFToken))
	if request(api, "POST", "/api/v1/uploads/"+corrupt.ID+"/complete", nil, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("whole hash mismatch accepted")
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "20000000")
	revoked := uploadInput(p, b)
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", revoked, cookie, ss.CSRFToken))
	store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID)
	if _, e := api.Uploads.Put(ctx, ss.Principal, revoked.ID, 0, uploadSum(b), bytes.NewReader(b)); e == nil {
		t.Fatal("stale owner principal bypassed current role")
	}
	var count int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, p.ID).Scan(&count)
	if count != 0 {
		t.Fatal("invalid/cancelled upload registered an asset")
	}
	wrong := ss.Principal
	wrong.UserID = domain.ID()
	if _, e := api.Uploads.Get(ctx, wrong, revoked.ID); e == nil {
		t.Fatal("another account read task")
	}
}

func TestResumableUploadLargeAudioAndSeaweedChunkRecovery(t *testing.T) {
	if os.Getenv("ORAFO_TEST_S3") != "1" {
		t.Skip("set ORAFO_TEST_S3=1 for actual large media and S3 recovery")
	}
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	remote, e := objectstore.FromEnv()
	if e != nil || remote == nil {
		t.Fatal("S3 config missing", e)
	}
	remote.Bucket = "orafo-resume-" + domain.ID()[:8]
	api.Assets.ObjectStore = remote
	t.Cleanup(func() {
		for object := range remote.Client.ListObjects(ctx, remote.Bucket, minio.ListObjectsOptions{Recursive: true}) {
			remote.Client.RemoveObject(ctx, remote.Bucket, object.Key, minio.RemoveObjectOptions{})
		}
		remote.Client.RemoveBucket(ctx, remote.Bucket)
	})
	original := uploadWAV(101*1024*1024 + 44)
	in := uploadInput(p, original)
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", in, cookie, ss.CSRFToken))
	for part := 0; part < int((in.Size+uploads.ChunkSize-1)/uploads.ChunkSize); part++ {
		end := min((part+1)*int(uploads.ChunkSize), len(original))
		uploadResponse(t, putPart(api, in, part, original[part*int(uploads.ChunkSize):end], cookie, ss.CSRFToken))
	}
	// Delete only this fixture's checked staging directory to prove S3 durability.
	checked, e := api.Assets.Path("uploads/" + in.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.RemoveAll(checked); e != nil {
		t.Fatal(e)
	}
	api = New(store, &assets.Service{Store: store, Root: api.Assets.Root, ObjectStore: remote})
	v := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+in.ID+"/complete", nil, cookie, ss.CSRFToken))
	if v.State != "completed" || v.Result.Asset.Size != in.Size || v.Result.Asset.DurationMs <= 0 {
		t.Fatal("large actual WAV failed media probe")
	}
	if e = api.Uploads.Cleanup(ctx); e != nil {
		t.Fatal(e)
	}
	for object := range remote.Client.ListObjects(ctx, remote.Bucket, minio.ListObjectsOptions{Prefix: objectstore.Key(ss.Principal.WorkspaceID, "uploads/"+in.ID+"/"), Recursive: true}) {
		if object.Err != nil {
			t.Fatal(object.Err)
		}
		t.Fatal("terminal S3 chunks leaked")
	}
}

func TestResumableStatePersistenceFailureDoesNotPublishOrCancel(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	b := uploadWAV(128 * 1024)
	in := uploadInput(p, b)
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", in, cookie, ss.CSRFToken))
	uploadResponse(t, putPart(api, in, 0, b, cookie, ss.CSRFToken))
	_, e := store.Pool.Exec(ctx, `CREATE FUNCTION fail_upload_state() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.state IN ('checking','cancelled','expired') THEN RAISE EXCEPTION 'injected upload state persistence failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_upload_state BEFORE UPDATE ON upload_sessions FOR EACH ROW EXECUTE FUNCTION fail_upload_state()`)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = api.Uploads.Complete(ctx, ss.Principal, in.ID); e == nil {
		t.Fatal("checking persistence failure ignored")
	}
	var assets int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, p.ID).Scan(&assets)
	if assets != 0 {
		t.Fatal("asset published before durable checking intent")
	}
	if _, e = api.Uploads.Cancel(ctx, ss.Principal, in.ID); e == nil {
		t.Fatal("cancel persistence failure ignored")
	}
	var state string
	store.Pool.QueryRow(ctx, `SELECT state FROM upload_sessions WHERE id=$1`, in.ID).Scan(&state)
	if state != "uploading" {
		t.Fatal("false terminal state")
	}
	store.Pool.Exec(ctx, `UPDATE upload_sessions SET expires_at=now()-interval '1 second' WHERE id=$1`, in.ID)
	if e = api.Uploads.Cleanup(ctx); e == nil {
		t.Fatal("cleanup ignored failed expiry persistence")
	}
	path, e := api.Assets.Path("uploads/" + in.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); e != nil {
		t.Fatal("cleanup removed unconfirmed expired data", e)
	}
	if _, e = store.Pool.Exec(ctx, `DROP TRIGGER fail_upload_state ON upload_sessions; DROP FUNCTION fail_upload_state()`); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE upload_sessions SET expires_at=now()+interval '1 hour' WHERE id=$1`, in.ID); e != nil {
		t.Fatal(e)
	}
	v, e := api.Uploads.Complete(ctx, ss.Principal, in.ID)
	if e != nil || v.State != "completed" {
		t.Fatal("same intent did not resume after DB recovery", e)
	}
	// Expiry cleanup must still reconcile a committed asset with a lost receipt.
	store.Pool.Exec(ctx, `UPDATE upload_sessions SET state='checking',result=NULL,expires_at=now()-interval '1 second' WHERE id=$1`, in.ID)
	if e = api.Uploads.Cleanup(ctx); e != nil {
		t.Fatal(e)
	}
	restored, e := api.Uploads.Get(ctx, ss.Principal, in.ID)
	if e != nil || restored.State != "completed" || restored.Result.Asset.ID != v.Result.Asset.ID {
		t.Fatal("cleanup lost committed completion receipt", e)
	}
}
