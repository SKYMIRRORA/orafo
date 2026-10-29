package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"orafo/internal/uploads"
)

func legacyQuotaPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 10))
	img.Set(0, 0, color.RGBA{R: 211, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func legacyQuotaUpload(api *Server, projectID, operation string, content []byte, cookie *http.Cookie, csrf string, fields map[string]string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "quota.png")
	_, _ = part.Write(content)
	for name, value := range fields {
		_ = form.WriteField(name, value)
	}
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/v1/projects/"+projectID+"/assets", &body)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Idempotency-Key", operation)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	return w
}

func legacyQuotaRows(t *testing.T, api *Server) []int64 {
	t.Helper()
	counts := archiveHTTPQuotaCounts(t, api.Store)
	var entities, takes, outbox int64
	if err := api.Store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM creative_entities),(SELECT count(*) FROM takes),(SELECT count(*) FROM outbox)`).Scan(&entities, &takes, &outbox); err != nil {
		t.Fatal(err)
	}
	return append(counts, entities, takes, outbox)
}

func TestLegacyUploadAndMaskQuotaRejectBeforePublication(t *testing.T) {
	api, _, _, project, _, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size, 10))
	beforeFiles, beforeRows := archivePhysicalFiles(t, api.Assets.Root), legacyQuotaRows(t, api)
	remoteCalls := archivePublicationTrap(t, api)
	for _, tc := range []struct {
		name   string
		fields map[string]string
	}{
		{"ordinary", nil},
		{"mask", map[string]string{"purpose": "mask", "sourceAssetId": original.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := legacyQuotaUpload(api, project.ID, domain.ID(), legacyQuotaPNG(t), cookie, csrf, tc.fields)
			result := asRow(t, w, http.StatusBadRequest)
			if result["code"] != "storage_quota_exceeded" {
				t.Fatal("legacy upload bypassed quota", result)
			}
			if !reflect.DeepEqual(beforeFiles, archivePhysicalFiles(t, api.Assets.Root)) || !reflect.DeepEqual(beforeRows, legacyQuotaRows(t, api)) || remoteCalls.Load() != 0 {
				t.Fatal("quota rejection published bytes, retained staging, contacted S3 or registered objects")
			}
		})
	}
}

func TestLegacyUploadReplaysOriginalAtFullQuotaWithoutPublication(t *testing.T) {
	api, _, _, project, _, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	content, operation := legacyQuotaPNG(t), domain.ID()
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	first := asRow(t, legacyQuotaUpload(api, project.ID, operation, content, cookie, csrf, nil), http.StatusCreated)
	beforeFiles, beforeRows := archivePhysicalFiles(t, api.Assets.Root), legacyQuotaRows(t, api)
	remoteCalls := archivePublicationTrap(t, api)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replay := asRow(t, legacyQuotaUpload(api, project.ID, operation, content, cookie, csrf, nil), http.StatusCreated)
	for _, resource := range []string{"asset", "take"} {
		if domain.String(domain.DecodeRow(first[resource]), "id") != domain.String(domain.DecodeRow(replay[resource]), "id") {
			t.Fatal("same operation changed original identity", resource)
		}
	}
	changed := append(append([]byte(nil), content...), 1)
	conflict := asRow(t, legacyQuotaUpload(api, project.ID, operation, changed, cookie, csrf, nil), http.StatusConflict)
	if conflict["code"] != "idempotency_conflict" || !reflect.DeepEqual(beforeFiles, archivePhysicalFiles(t, api.Assets.Root)) || !reflect.DeepEqual(beforeRows, legacyQuotaRows(t, api)) || remoteCalls.Load() != 0 {
		t.Fatal("replay/conflict republished or changed registered objects", conflict)
	}
}

func TestLegacyUploadsAcrossProjectsShareWorkspaceQuota(t *testing.T) {
	api, store, p, first, _, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	second, err := store.CreateProject(context.Background(), p, "second-quota-project", "visual", "")
	if err != nil {
		t.Fatal(err)
	}
	content := legacyQuotaPNG(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	var wait sync.WaitGroup
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, project := range []string{first.ID, second.ID} {
		wait.Add(1)
		go func(project string) {
			defer wait.Done()
			<-start
			results <- legacyQuotaUpload(api, project, domain.ID(), content, cookie, csrf, nil)
		}(project)
	}
	close(start)
	wait.Wait()
	close(results)
	succeeded, refused := 0, 0
	for result := range results {
		switch result.Code {
		case http.StatusCreated:
			succeeded++
		case http.StatusBadRequest:
			if asRow(t, result, http.StatusBadRequest)["code"] != "storage_quota_exceeded" {
				t.Fatal("unexpected concurrent refusal")
			}
			refused++
		default:
			t.Fatal("unexpected concurrent response", result.Code, result.Body.String())
		}
	}
	usage, err := store.CapacityUsage(context.Background(), p.WorkspaceID)
	if err != nil || succeeded != 1 || refused != 1 || usage.StorageUsedBytes != original.Size+int64(len(content)) {
		t.Fatal("workspace quota was not serialized across projects", succeeded, refused, usage, err)
	}
}

func TestLegacyUploadPublishFailureRollsBackAndRetainsOperation(t *testing.T) {
	api, _, _, project, _, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	content, operation := legacyQuotaPNG(t), domain.ID()
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	before := legacyQuotaRows(t, api)
	var calls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code><Message>isolated publication failure</Message></Error>`))
	}))
	defer remote.Close()
	s3, err := objectstore.New(objectstore.Config{Endpoint: remote.URL, AccessKey: "local-test-only", SecretKey: "local-test-only-secret", Bucket: "upload-test"})
	if err != nil {
		t.Fatal(err)
	}
	api.Assets.ObjectStore = s3
	failed := legacyQuotaUpload(api, project.ID, operation, content, cookie, csrf, nil)
	if failed.Code < 400 || calls.Load() == 0 || !reflect.DeepEqual(before, legacyQuotaRows(t, api)) {
		t.Fatal("publication failure committed an asset, command or event", failed.Code, calls.Load(), failed.Body.String())
	}
	// Published/unknown CAS bytes are not deleted: they might predate this call
	// or have reached remote storage. A same-operation retry completes one row.
	api.Assets.ObjectStore = nil
	recovered := asRow(t, legacyQuotaUpload(api, project.ID, operation, content, cookie, csrf, nil), http.StatusCreated)
	asset := domain.DecodeRow(recovered["asset"])
	if domain.String(asset, "sha256") != uploadSum(content) || legacyQuotaRows(t, api)[2] != before[2]+1 {
		t.Fatal("same-operation recovery lost the original file identity", recovered)
	}
}

func TestLegacyQuotaGateDoesNotDoubleCountResumableReservation(t *testing.T) {
	api, _, p, project, _, original, _, _ := archiveHTTPQuotaFixture(t)
	content := legacyQuotaPNG(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size+int64(len(content)), 10))
	in := uploads.Input{ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, Name: "reserved.png", Kind: "image", MIME: "image/png", Size: int64(len(content)), SHA256: uploadSum(content)}
	if _, err := api.Uploads.Create(context.Background(), p, in); err != nil {
		t.Fatal(err)
	}
	if _, err := api.Uploads.Put(context.Background(), p, in.ID, 0, in.SHA256, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	completed, err := api.Uploads.Complete(context.Background(), p, in.ID)
	if err != nil || completed.State != "completed" || completed.Result == nil || completed.Result.Asset.SHA256 != in.SHA256 {
		t.Fatal("the original fully reserved upload was charged twice", completed, err)
	}
}
