package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"orafo/internal/uploads"
)

// This is an in-process S3 protocol server, not a persistent API service. The
// first PUT stores bytes but loses its acknowledgement and hides observations.
func TestArchiveHTTPUnknownS3PublicationQueriesAndRecoversOriginal(t *testing.T) {
	api, store, p, project, archive, original, cookie, csrf := archiveHTTPQuotaFixture(t)
	incoming, newHash := archiveDistinctPNG(t, archive, 181)
	type object struct {
		bytes     []byte
		sum, mime string
	}
	var mu sync.Mutex
	objects := map[string]object{}
	unknown := true
	puts := 0
	deletes := 0
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.Trim(r.URL.Path, "/") == "archive-recovery" {
			w.WriteHeader(200)
			return
		}
		if r.Method == "DELETE" {
			deletes++
			w.WriteHeader(403)
			return
		}
		if r.Method == "PUT" {
			content, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			// minio signs streaming uploads with AWS chunk frames.
			if r.Header.Get("X-Amz-Decoded-Content-Length") != "" {
				reader := bufio.NewReader(bytes.NewReader(content))
				var decoded bytes.Buffer
				for {
					line, e := reader.ReadString('\n')
					if e != nil {
						t.Error(e)
						w.WriteHeader(500)
						return
					}
					size, e := strconv.ParseInt(strings.Split(strings.TrimSpace(line), ";")[0], 16, 64)
					if e != nil {
						t.Error(e)
						w.WriteHeader(500)
						return
					}
					if size == 0 {
						break
					}
					if _, e = io.CopyN(&decoded, reader, size); e != nil {
						t.Error(e)
						w.WriteHeader(500)
						return
					}
					if _, e = reader.Discard(2); e != nil {
						t.Error(e)
						w.WriteHeader(500)
						return
					}
				}
				content = decoded.Bytes()
			}
			puts++
			objects[r.URL.Path] = object{content, r.Header.Get("X-Amz-Meta-Sha256"), r.Header.Get("Content-Type")}
			// A definite HTTP refusal cannot prove whether this already-stored object
			// exists; the following failed HEAD must leave the journal reserved.
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(403)
			_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>injected acknowledgement loss</Message></Error>`)
			return
		}
		obj, exists := objects[r.URL.Path]
		if exists && unknown {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(403)
			return
		}
		if !exists {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(404)
			_, _ = io.WriteString(w, `<Error><Code>NoSuchKey</Code></Error>`)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(obj.bytes)))
		w.Header().Set("Content-Type", obj.mime)
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("X-Amz-Meta-Sha256", obj.sum)
		w.Header().Set("ETag", `"0123456789abcdef0123456789abcdef"`)
		w.WriteHeader(200)
		if r.Method == "GET" {
			_, _ = w.Write(obj.bytes)
		}
	}))
	defer remote.Close()
	s3, err := objectstore.New(objectstore.Config{Endpoint: remote.URL, AccessKey: "archive-loopback-only", SecretKey: "archive-loopback-only-secret", Bucket: "archive-recovery"})
	if err != nil {
		t.Fatal(err)
	}
	api.Assets.ObjectStore = s3
	op := domain.ID()
	name := "原ID恢复发布"
	unknownResponse := importRequest(api, incoming, name, op, cookie, csrf)
	rejected := asRow(t, unknownResponse, 503)
	if rejected["code"] != "archive_import_unconfirmed" {
		t.Fatal(rejected)
	}
	if unknownResponse.Header().Get("X-Archive-Operation-Id") != op {
		t.Fatal("lost response recovery omitted original operation ID")
	}
	newPath, err := api.Assets.Path(newHash[:2] + "/" + newHash)
	if err != nil {
		t.Fatal(err)
	}
	if localHash, _, err := objectstore.HashFile(newPath); err != nil || localHash != newHash {
		t.Fatal("unknown publication lost its actual local CAS", localHash, err)
	}
	var unattached int
	if err = store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM assets WHERE workspace_id=$1 AND sha256=$2`, p.WorkspaceID, newHash).Scan(&unattached); err != nil || unattached != 0 {
		t.Fatal("fault injection must precede graph registration", unattached, err)
	}
	observedResponse := request(api, "GET", "/api/v1/projects/import-operations/"+op, nil, cookie, "")
	observed := asRow(t, observedResponse, 200)
	if observedResponse.Header().Get("Cache-Control") != "private, no-store" || observed["state"] != "awaiting_reconciliation" || domain.Number(observed, "reservedBytes") <= 0 || observed["projectId"] != nil {
		t.Fatal(observedResponse.Header(), observed)
	}
	before := archiveHTTPQuotaCounts(t, store)
	usage, err := store.CapacityUsage(context.Background(), p.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(usage.StorageUsedBytes+usage.StorageReservedBytes, 10))
	_, err = api.Uploads.Create(context.Background(), p, uploads.Input{ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, Name: "must-not-bypass.txt", Kind: "text", MIME: "text/plain", Size: 1, SHA256: data.Hash("x")})
	var refusal *domain.Error
	if !errors.As(err, &refusal) || refusal.Code != "storage_quota_exceeded" {
		t.Fatal("unattached published object must consume ordinary upload quota", err)
	}
	mu.Lock()
	unknown = false
	mu.Unlock()
	result := asRow(t, importRequest(api, incoming, name, op, cookie, csrf), 201)
	committed := asRow(t, request(api, "GET", "/api/v1/projects/import-operations/"+op, nil, cookie, ""), 200)
	if committed["state"] != "committed" || domain.Number(committed, "reservedBytes") != 0 || committed["projectId"] != domain.DecodeRow(result["project"])["id"] {
		t.Fatal(committed, result)
	}
	after := archiveHTTPQuotaCounts(t, store)
	if after[0] != before[0]+1 || after[2] != before[2]+1 || after[5] != before[5]+1 {
		t.Fatal(before, after)
	}
	mu.Lock()
	if puts != 1 || deletes != 0 {
		t.Error("same object was written/deleted again", puts, deletes)
	}
	mu.Unlock()
	// The preexisting shared original and its SQL identity remain readable.
	path, err := api.Assets.Path(original.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	oldHash, _, err := objectstore.HashFile(path)
	if err != nil || oldHash != original.SHA256 || oldHash == newHash {
		t.Fatal(oldHash, err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	replay := asRow(t, importRequest(api, incoming, name, op, cookie, csrf), 200)
	if replay["replayed"] != true {
		t.Fatal(replay)
	}
}
