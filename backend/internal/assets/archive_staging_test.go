package assets

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var archiveStagingPrincipal = data.Principal{
	UserID:      "11111111-1111-4111-8111-111111111111",
	WorkspaceID: "22222222-2222-4222-8222-222222222222",
	Role:        "owner",
}

func archiveStagingPNG(t *testing.T) []byte {
	t.Helper()
	pixels := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	pixels.SetNRGBA(1, 2, color.NRGBA{R: 19, G: 111, B: 181, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func archiveStagingHash(body []byte) string {
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}

func archiveStagingService(t *testing.T, remote *objectstore.S3) *Service {
	t.Helper()
	service := &Service{Root: t.TempDir(), ObjectStore: remote}
	if remote == nil {
		// These unit tests must not discover a developer's configured S3 endpoint.
		service.remoteOnce.Do(func() {})
	}
	return service
}

func archiveStagingFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[relative] = body
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func archiveStagingCAS(t *testing.T, service *Service, body []byte) string {
	t.Helper()
	digest := archiveStagingHash(body)
	path, err := service.Path(filepath.Join(digest[:2], digest))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStageArchiveInspectsOriginalWithoutPublishing(t *testing.T) {
	remote, transport := archiveStagingRemote(t)
	service := archiveStagingService(t, remote)
	body := archiveStagingPNG(t)
	digest := archiveStagingHash(body)
	stage, err := service.StageArchive(context.Background(), archiveStagingPrincipal, "真实原件.png", digest, int64(len(body)), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stage.Discard() })
	metadata := stage.Metadata()
	if domain.String(metadata, "name") != "真实原件.png" || domain.String(metadata, "sha256") != digest || domain.String(metadata, "mime_type") != "image/png" || domain.Number(metadata, "size") != float64(len(body)) || domain.Number(metadata, "width") != 2 || domain.Number(metadata, "height") != 3 {
		t.Fatalf("staged metadata does not describe the verified original: %#v", metadata)
	}
	key := filepath.Join(digest[:2], digest)
	if domain.String(metadata, "storage_key") != key {
		t.Fatalf("unexpected immutable key: %#v", metadata)
	}
	path, err := service.Path(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("StageArchive published a formal CAS object: %v", err)
	}
	files := archiveStagingFiles(t, service.Root)
	if len(files) != 1 {
		t.Fatalf("expected one owned temporary original, got %d files", len(files))
	}
	for name, original := range files {
		if !bytes.Equal(original, body) {
			t.Fatalf("temporary original %s changed bytes", name)
		}
	}
	if transport.requestCount() != 0 {
		t.Fatal("StageArchive contacted remote storage before admission")
	}
	if err = stage.Discard(); err != nil {
		t.Fatal(err)
	}
	if len(archiveStagingFiles(t, service.Root)) != 0 || transport.requestCount() != 0 {
		t.Fatal("discard left temporary bytes or contacted remote storage")
	}
	if err = stage.Publish(context.Background()); err == nil {
		t.Fatal("discarded unpublished bytes remained publishable")
	}
}

func TestStageArchiveDiscardPreservesExistingSameHashAndOtherStage(t *testing.T) {
	service := archiveStagingService(t, nil)
	body := archiveStagingPNG(t)
	cas := archiveStagingCAS(t, service, body)
	if err := os.WriteFile(filepath.Join(service.Root, "unrelated-original.txt"), []byte("not owned by either stage"), 0600); err != nil {
		t.Fatal(err)
	}
	baseline := archiveStagingFiles(t, service.Root)
	first, err := service.StageArchive(context.Background(), archiveStagingPrincipal, "第一份.png", archiveStagingHash(body), int64(len(body)), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Discard() })
	firstFiles := archiveStagingFiles(t, service.Root)
	second, err := service.StageArchive(context.Background(), archiveStagingPrincipal, "第二份.png", archiveStagingHash(body), int64(len(body)), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Discard() })
	secondFiles := archiveStagingFiles(t, service.Root)
	if len(firstFiles) != len(baseline)+1 || len(secondFiles) != len(baseline)+2 {
		t.Fatal("stages did not retain separate temporary originals")
	}
	if err = first.Discard(); err != nil {
		t.Fatal(err)
	}
	wanted := make(map[string][]byte, len(baseline)+1)
	for name, original := range baseline {
		wanted[name] = original
	}
	for name, original := range secondFiles {
		if _, existed := firstFiles[name]; !existed {
			wanted[name] = original
		}
	}
	if got := archiveStagingFiles(t, service.Root); !reflect.DeepEqual(got, wanted) {
		t.Fatal("Discard removed another stage, the existing same-hash CAS, or an unrelated original")
	}
	if err = second.Discard(); err != nil {
		t.Fatal(err)
	}
	if got := archiveStagingFiles(t, service.Root); !reflect.DeepEqual(got, baseline) {
		t.Fatal("discarding both stages changed pre-existing originals")
	}
	if original, err := os.ReadFile(cas); err != nil || !bytes.Equal(original, body) {
		t.Fatalf("same-hash immutable original was lost: %v", err)
	}
}

func TestStageArchivePublishMakesOriginalReadableAndIsIdempotent(t *testing.T) {
	for _, mode := range []string{"local", "remote"} {
		t.Run(mode, func(t *testing.T) {
			var remote *objectstore.S3
			var transport *archiveStagingS3
			if mode == "remote" {
				remote, transport = archiveStagingRemote(t)
			}
			service := archiveStagingService(t, remote)
			body := archiveStagingPNG(t)
			stage, err := service.StageArchive(context.Background(), archiveStagingPrincipal, "待正式发布.png", archiveStagingHash(body), int64(len(body)), bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = stage.Discard() })
			metadata := stage.Metadata()
			path, err := service.Path(domain.String(metadata, "storage_key"))
			if err != nil {
				t.Fatal(err)
			}
			if err = stage.Publish(context.Background()); err != nil {
				t.Fatal(err)
			}
			if original, err := os.ReadFile(path); err != nil || !bytes.Equal(original, body) {
				t.Fatalf("published CAS original is not readable: %v", err)
			}
			if err = stage.Publish(context.Background()); err != nil {
				t.Fatalf("repeated Publish is not idempotent: %v", err)
			}
			if transport != nil {
				key := objectstore.Key(archiveStagingPrincipal.WorkspaceID, domain.String(metadata, "storage_key"))
				object, puts := transport.object(key)
				_, disposition, dispositionErr := mime.ParseMediaType(object.disposition)
				if puts != 1 || !bytes.Equal(object.body, body) || object.mime != "image/png" || object.hash != archiveStagingHash(body) || dispositionErr != nil || disposition["filename"] != "待正式发布.png" {
					t.Fatalf("remote publication changed the original or repeated PUT: puts=%d bytes=%d mime=%s hash=%s disposition=%s error=%v", puts, len(object.body), object.mime, object.hash, object.disposition, dispositionErr)
				}
				restored := filepath.Join(t.TempDir(), "downloaded-original.png")
				if err = remote.Materialize(context.Background(), key, restored, archiveStagingHash(body), int64(len(body))); err != nil {
					t.Fatalf("published remote original is not readable: %v", err)
				}
				if original, err := os.ReadFile(restored); err != nil || !bytes.Equal(original, body) {
					t.Fatalf("remote read did not preserve the exact original: %v", err)
				}
			}
			if err = stage.Discard(); err != nil {
				t.Fatal(err)
			}
			if err = stage.Publish(context.Background()); err != nil {
				t.Fatalf("discard after publication invalidated the confirmed publication: %v", err)
			}
			if files := archiveStagingFiles(t, service.Root); len(files) != 1 {
				t.Fatalf("published stage leaked temporary files: %d files", len(files))
			}
			if original, err := os.ReadFile(path); err != nil || !bytes.Equal(original, body) {
				t.Fatalf("Discard removed the published CAS original: %v", err)
			}
		})
	}
}

type archiveStagingFailedReader struct{ err error }

func (reader archiveStagingFailedReader) Read([]byte) (int, error) { return 0, reader.err }

func TestStageArchiveValidationFailureCleansOnlyItsTemporaryOriginal(t *testing.T) {
	body := archiveStagingPNG(t)
	brokenImage := body[:24]
	readFailure := errors.New("isolated incomplete original")
	for _, test := range []struct {
		name   string
		body   []byte
		hash   string
		size   int64
		reader io.Reader
	}{
		{name: "hash mismatch", body: body, hash: strings.Repeat("0", 64), size: int64(len(body))},
		{name: "short original", body: body[:len(body)-1], hash: archiveStagingHash(body), size: int64(len(body))},
		{name: "extra original bytes", body: append(append([]byte{}, body...), '!'), hash: archiveStagingHash(body), size: int64(len(body))},
		{name: "invalid image", body: brokenImage, hash: archiveStagingHash(brokenImage), size: int64(len(brokenImage))},
		{name: "reader failure", hash: archiveStagingHash(body), size: int64(len(body)), reader: io.MultiReader(bytes.NewReader(body[:8]), archiveStagingFailedReader{err: readFailure})},
	} {
		t.Run(test.name, func(t *testing.T) {
			remote, transport := archiveStagingRemote(t)
			service := archiveStagingService(t, remote)
			archiveStagingCAS(t, service, body)
			if err := os.WriteFile(filepath.Join(service.Root, "unrelated.txt"), []byte("leave this original alone"), 0600); err != nil {
				t.Fatal(err)
			}
			before := archiveStagingFiles(t, service.Root)
			reader := test.reader
			if reader == nil {
				reader = bytes.NewReader(test.body)
			}
			stage, err := service.StageArchive(context.Background(), archiveStagingPrincipal, "待验证.png", test.hash, test.size, reader)
			if stage != nil {
				_ = stage.Discard()
				t.Fatal("rejected original returned a usable stage")
			}
			if err == nil {
				t.Fatal("invalid original was accepted")
			}
			if test.name == "reader failure" && !errors.Is(err, readFailure) {
				t.Fatalf("original read failure was hidden: %v", err)
			}
			if after := archiveStagingFiles(t, service.Root); !reflect.DeepEqual(before, after) {
				t.Fatal("failed validation leaked a temporary file or changed an existing original")
			}
			if transport.requestCount() != 0 {
				t.Fatal("failed validation published or probed remote storage")
			}
		})
	}
}

func TestPrepareArchiveStillPublishesImmediately(t *testing.T) {
	service := archiveStagingService(t, nil)
	body := archiveStagingPNG(t)
	metadata, err := service.PrepareArchive(context.Background(), archiveStagingPrincipal, "兼容原入口.png", archiveStagingHash(body), int64(len(body)), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	path, err := service.Path(domain.String(metadata, "storage_key"))
	if err != nil {
		t.Fatal(err)
	}
	if original, err := os.ReadFile(path); err != nil || !bytes.Equal(original, body) {
		t.Fatalf("PrepareArchive no longer publishes the immutable original: %v", err)
	}
	if len(archiveStagingFiles(t, service.Root)) != 1 {
		t.Fatal("PrepareArchive leaked its staging original")
	}
}

type archiveStagingObject struct {
	body                    []byte
	mime, hash, disposition string
}

type archiveStagingS3 struct {
	mu       sync.Mutex
	requests int
	objects  map[string]archiveStagingObject
	puts     map[string]int
}

func (store *archiveStagingS3) requestCount() int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.requests
}

func (store *archiveStagingS3) object(key string) (archiveStagingObject, int) {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.objects[key], store.puts[key]
}

func archiveStagingRemote(t *testing.T) (*objectstore.S3, *archiveStagingS3) {
	t.Helper()
	const bucket = "archive-staging-contract"
	store := &archiveStagingS3{objects: make(map[string]archiveStagingObject), puts: make(map[string]int)}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		store.mu.Lock()
		defer store.mu.Unlock()
		store.requests++
		if request.URL.Path == "/"+bucket || request.URL.Path == "/"+bucket+"/" {
			if request.Method == http.MethodHead {
				response.WriteHeader(http.StatusOK)
				return
			}
		}
		prefix := "/" + bucket + "/"
		if !strings.HasPrefix(request.URL.Path, prefix) {
			http.Error(response, "unexpected fixture bucket", http.StatusBadRequest)
			return
		}
		key := strings.TrimPrefix(request.URL.Path, prefix)
		if request.Method == http.MethodPut {
			var original io.Reader = request.Body
			if strings.HasPrefix(request.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") || strings.Contains(request.Header.Get("Content-Encoding"), "aws-chunked") {
				// S3 decodes SigV4 chunk framing before storing the object bytes.
				original = httputil.NewChunkedReader(request.Body)
			}
			body, err := io.ReadAll(original)
			if err != nil {
				http.Error(response, "fixture cannot read original", http.StatusBadRequest)
				return
			}
			store.objects[key] = archiveStagingObject{body: body, mime: request.Header.Get("Content-Type"), hash: request.Header.Get("X-Amz-Meta-Sha256"), disposition: request.Header.Get("Content-Disposition")}
			store.puts[key]++
			digest := md5.Sum(body)
			response.Header().Set("ETag", `"`+hex.EncodeToString(digest[:])+`"`)
			response.WriteHeader(http.StatusOK)
			return
		}
		object, exists := store.objects[key]
		if !exists {
			response.Header().Set("Content-Type", "application/xml")
			response.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(response, "<Error><Code>NoSuchKey</Code><Message>Not published</Message></Error>")
			return
		}
		if request.Method != http.MethodHead && request.Method != http.MethodGet {
			http.Error(response, "unexpected fixture method", http.StatusMethodNotAllowed)
			return
		}
		digest := md5.Sum(object.body)
		response.Header().Set("ETag", `"`+hex.EncodeToString(digest[:])+`"`)
		response.Header().Set("Last-Modified", time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC).Format(http.TimeFormat))
		response.Header().Set("Content-Length", strconv.Itoa(len(object.body)))
		response.Header().Set("Content-Type", object.mime)
		response.Header().Set("X-Amz-Meta-Sha256", object.hash)
		response.WriteHeader(http.StatusOK)
		if request.Method == http.MethodGet {
			_, _ = response.Write(object.body)
		}
	}))
	t.Cleanup(server.Close)
	remote, err := objectstore.New(objectstore.Config{Endpoint: server.URL, Bucket: bucket, Region: "us-east-1", AccessKey: "isolated-test", SecretKey: "isolated-test-secret"})
	if err != nil {
		t.Fatal(err)
	}
	return remote, store
}
