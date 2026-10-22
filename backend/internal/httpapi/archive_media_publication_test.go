package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func archivePhysicalFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[rel] = data.Hash(string(content))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func archiveDistinctPNG(t *testing.T, archive []byte, variant uint8) ([]byte, string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 10))
	img.Set(2, 3, color.RGBA{R: variant, G: 151, B: 73, A: 255})
	var media bytes.Buffer
	if err := png.Encode(&media, img); err != nil {
		t.Fatal(err)
	}
	sum := data.Hash(media.String())
	rewritten := rewriteArchive(t, archive, func(files map[string][]byte) {
		var manifest archiveManifest
		var snapshot domain.Snapshot
		if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(files["project.orafo.json"], &snapshot); err != nil {
			t.Fatal(err)
		}
		if len(manifest.Assets) != 1 || len(snapshot.Assets) != 1 {
			t.Fatal("physical quota fixture needs exactly one real source asset")
		}
		manifest.Assets[0].SHA256 = sum
		manifest.Assets[0].Size = int64(media.Len())
		snapshot.Assets[0]["sha256"] = sum
		snapshot.Assets[0]["size"] = media.Len()
		for index := range snapshot.AssetUseRecords {
			if snapshot.AssetUseRecords[index].AssetID == manifest.Assets[0].ID {
				snapshot.AssetUseRecords[index].SHA256 = sum
				snapshot.AssetUseRecords[index].Size = int64(media.Len())
			}
		}
		if _, err := data.ValidateArchiveGraph(snapshot); err != nil {
			t.Fatal("new-SHA quota fixture must pass the complete graph before HTTP admission", err)
		}
		files[manifest.Assets[0].Path] = media.Bytes()
		var err error
		if files["manifest.json"], err = json.Marshal(manifest); err != nil {
			t.Fatal(err)
		}
		if files["project.orafo.json"], err = json.Marshal(snapshot); err != nil {
			t.Fatal(err)
		}
	})
	return rewritten, sum
}

// A trap S3 is injected only after the fixture has its old original. Rejected
// imports and original-key replay must never contact remote publication at all.
func archivePublicationTrap(t *testing.T, api *Server) *atomic.Int64 {
	t.Helper()
	reads := new(atomic.Int64)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		http.Error(w, "publication must not run", http.StatusInternalServerError)
	}))
	t.Cleanup(remote.Close)
	store, err := objectstore.New(objectstore.Config{Endpoint: remote.URL, AccessKey: "local-test-only", SecretKey: "local-test-only-secret", Bucket: "archive-test"})
	if err != nil {
		t.Fatal(err)
	}
	api.Assets.ObjectStore = store
	return reads
}

func TestArchiveHTTPFullQuotaRejectsNewHashesWithoutPublishingMedia(t *testing.T) {
	api, store, _, _, archive, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(original.Size, 10))
	beforeFiles, beforeRows := archivePhysicalFiles(t, api.Assets.Root), archiveHTTPQuotaCounts(t, store)
	originalRemote := api.Assets.ObjectStore
	remoteCalls := archivePublicationTrap(t, api)
	for _, variant := range []uint8{31, 71, 117} {
		incoming, sum := archiveDistinctPNG(t, archive, variant)
		if sum == original.SHA256 {
			t.Fatal("new-SHA regression accidentally reused the existing original")
		}
		body := asRow(t, importRequest(api, incoming, "满额不写新物理对象", domain.ID(), cookie, csrf), http.StatusBadRequest)
		if body["code"] != "storage_quota_exceeded" {
			t.Fatal("new ZIP media bypassed quota admission", body)
		}
		if after := archivePhysicalFiles(t, api.Assets.Root); !reflect.DeepEqual(beforeFiles, after) {
			t.Fatal("quota rejection left permanent CAS or temporary files, or changed an old original", beforeFiles, after)
		}
		if after := archiveHTTPQuotaCounts(t, store); !reflect.DeepEqual(beforeRows, after) {
			t.Fatal("quota rejection changed the project/receipt/run graph", beforeRows, after)
		}
		if remoteCalls.Load() != 0 {
			t.Fatal("quota rejection contacted remote media publication", remoteCalls.Load())
		}
	}
	// The same-hash path also stages privately and must not remove the old CAS
	// when its own temporary file is discarded after rejection.
	body := asRow(t, importRequest(api, archive, "满额保留旧同hash", domain.ID(), cookie, csrf), http.StatusBadRequest)
	if body["code"] != "storage_quota_exceeded" || !reflect.DeepEqual(beforeFiles, archivePhysicalFiles(t, api.Assets.Root)) || remoteCalls.Load() != 0 {
		t.Fatal("same-hash rejection changed old bytes or contacted remote publication", body, remoteCalls.Load())
	}
	// The trap proves imports made no remote request. Restore the fixture's
	// actual storage before testing its old original through the normal GET;
	// an injected failing remote is not a readable storage configuration.
	api.Assets.ObjectStore = originalRemote
	file := request(api, "GET", "/api/v1/assets/"+original.ID+"/file", nil, cookie, "")
	if file.Code != http.StatusOK || data.Hash(file.Body.String()) != original.SHA256 {
		t.Fatal("original media is not readable after rejected staged imports", file.Code, file.Body.String())
	}
}

func TestArchiveHTTPOriginalKeyReplayDoesNotRepublishMedia(t *testing.T) {
	api, _, _, _, archive, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(2*original.Size, 10))
	operation, name := domain.ID(), "原响应未知后仍按原身份找回"
	first := asRow(t, importRequest(api, archive, name, operation, cookie, csrf), http.StatusCreated)
	projectID := domain.String(domain.DecodeRow(first["project"]), "id")
	beforeFiles := archivePhysicalFiles(t, api.Assets.Root)
	remoteCalls := archivePublicationTrap(t, api)
	// Model a client that did not receive the first success and now repeats only
	// its frozen request. Even a full quota must return the committed receipt.
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replayed := asRow(t, importRequest(api, archive, name, operation, cookie, csrf), http.StatusOK)
	if replayed["replayed"] != true || domain.String(domain.DecodeRow(replayed["project"]), "id") != projectID {
		t.Fatal("original-key replay did not return the original project", replayed)
	}
	if remoteCalls.Load() != 0 || !reflect.DeepEqual(beforeFiles, archivePhysicalFiles(t, api.Assets.Root)) {
		t.Fatal("original-key replay republished media or retained temporary files", remoteCalls.Load())
	}
}
