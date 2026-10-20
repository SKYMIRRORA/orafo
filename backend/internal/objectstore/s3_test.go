package objectstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/cors"
	"io"
	"net/http"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func integrationStore(t *testing.T) *S3 {
	t.Helper()
	if os.Getenv("ORAFO_TEST_S3") != "1" {
		t.Skip("set ORAFO_TEST_S3=1 and ORAFO_S3_* for real S3 contract tests")
	}
	s, e := FromEnv()
	if e != nil || s == nil {
		t.Fatalf("S3 configuration: %v", e)
	}
	s.Bucket = "orafo-contract-" + domain.ID()[:8]
	if e = s.Ensure(context.Background()); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for o := range s.Client.ListObjects(ctx, s.Bucket, minio.ListObjectsOptions{Recursive: true}) {
			s.Client.RemoveObject(ctx, s.Bucket, o.Key, minio.RemoveObjectOptions{})
		}
		s.Client.RemoveBucket(ctx, s.Bucket)
	})
	return s
}

func TestSeaweedPersistentVolumeRestart(t *testing.T) {
	if os.Getenv("ORAFO_TEST_S3_RESTART") != "1" {
		t.Skip("explicit ORAFO_TEST_S3_RESTART=1 and verified owned container/volume are required")
	}
	target := ownedS3RestartTarget(t)
	s := integrationStore(t)
	ctx := context.Background()
	content := []byte("persistent immutable source after full container restart")
	file := filepath.Join(t.TempDir(), "persist.txt")
	os.WriteFile(file, content, 0600)
	key := "restart/verified-original"
	if e := s.PutFile(ctx, key, file, "text/plain", "persist.txt", sum(content)); e != nil {
		t.Fatal(e)
	}
	target.restart(t)
	deadline := time.Now().Add(30 * time.Second)
	for {
		probeCtx, cancel := context.WithTimeout(ctx, time.Second)
		e := s.Ready(probeCtx)
		cancel()
		if e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("S3 did not recover after restart", e)
		}
		time.Sleep(250 * time.Millisecond)
	}
	restored := filepath.Join(t.TempDir(), "restored.txt")
	if e := s.Materialize(ctx, key, restored, sum(content), int64(len(content))); e != nil {
		t.Fatal(e)
	}
	got, e := os.ReadFile(restored)
	if e != nil || !bytes.Equal(got, content) {
		t.Fatal("persistent volume failed immutable source roundtrip")
	}
}
func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func TestSeaweedImmutableRangeSignedExpiryAndCORS(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	contents := bytes.Repeat([]byte("ORAFO real storage pixels 中文\n"), 1024)
	file := filepath.Join(t.TempDir(), "中文源文件.txt")
	os.WriteFile(file, contents, 0600)
	key := "workspace/immutable/中文文件"
	if e := s.PutFile(ctx, key, file, "text/plain", "中文源文件.txt", sum(contents)); e != nil {
		t.Fatal(e)
	}
	if e := s.PutFile(ctx, key, file, "text/plain", "中文源文件.txt", sum(contents)); e != nil {
		t.Fatal("same upload not idempotent", e)
	}
	head, e := s.Client.StatObject(ctx, s.Bucket, key, minio.StatObjectOptions{})
	if e != nil || head.Size != int64(len(contents)) || head.ETag == "" || head.ContentType != "text/plain" || head.Metadata.Get("X-Amz-Meta-Sha256") != sum(contents) {
		t.Fatalf("HEAD mismatch: %+v %v", head, e)
	}
	if head.Metadata.Get("Content-Disposition") == "" {
		t.Fatal("missing content disposition")
	}
	var opts minio.GetObjectOptions
	opts.SetRange(17, 113)
	obj, e := s.Client.GetObject(ctx, s.Bucket, key, opts)
	if e != nil {
		t.Fatal(e)
	}
	part, e := io.ReadAll(obj)
	obj.Close()
	if e != nil || !bytes.Equal(part, contents[17:114]) {
		t.Fatal("Range GET differs")
	}
	signed, e := s.PresignGet(ctx, key, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	response, e := http.Get(signed.String())
	if e != nil {
		t.Fatal(e)
	}
	got, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || !bytes.Equal(got, contents) {
		t.Fatal("signed GET failed")
	}
	unsigned := *signed
	unsigned.RawQuery = ""
	response, e = http.Get(unsigned.String())
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatalf("private bucket allows unsigned access: %d", response.StatusCode)
	}
	time.Sleep(2100 * time.Millisecond)
	response, e = http.Get(signed.String())
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatalf("expired signature still accepted: %d", response.StatusCode)
	}
	os.WriteFile(file, []byte("different"), 0600)
	if e = s.PutFile(ctx, key, file, "text/plain", "changed", sum([]byte("different"))); e == nil {
		t.Fatal("immutable key overwritten")
	}
	config := &cors.Config{CORSRules: []cors.Rule{{AllowedOrigin: []string{"http://localhost:5174"}, AllowedMethod: []string{"GET", "PUT", "HEAD"}, AllowedHeader: []string{"Content-Type"}, ExposeHeader: []string{"ETag"}, MaxAgeSeconds: 300}}}
	if e = s.Client.SetBucketCors(ctx, s.Bucket, config); e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("OPTIONS", unsigned.String(), nil)
	req.Header.Set("Origin", "http://localhost:5174")
	req.Header.Set("Access-Control-Request-Method", "GET")
	response, e = http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if response.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5174" {
		t.Fatalf("CORS allowlist not returned: %d %v", response.StatusCode, response.Header)
	}
}
func TestSeaweedMultipartCompleteRetryAbortAndPresignedPut(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	core := minio.Core{Client: s.Client}
	first := bytes.Repeat([]byte{0x2a}, 5*1024*1024)
	last := bytes.Repeat([]byte{0x77}, 128*1024)
	full := append(append([]byte{}, first...), last...)
	key := "uploads/multipart-fixture"
	upload, e := core.NewMultipartUpload(ctx, s.Bucket, key, minio.PutObjectOptions{ContentType: "application/octet-stream", UserMetadata: map[string]string{"sha256": sum(full)}})
	if e != nil {
		t.Fatal(e)
	}
	p1, e := core.PutObjectPart(ctx, s.Bucket, key, upload, 1, bytes.NewReader(first), int64(len(first)), minio.PutObjectPartOptions{})
	if e != nil {
		t.Fatal(e)
	}
	p1again, e := core.PutObjectPart(ctx, s.Bucket, key, upload, 1, bytes.NewReader(first), int64(len(first)), minio.PutObjectPartOptions{})
	if e != nil || p1.ETag != p1again.ETag {
		t.Fatal("retrying part changed identity")
	}
	p2, e := core.PutObjectPart(ctx, s.Bucket, key, upload, 2, bytes.NewReader(last), int64(len(last)), minio.PutObjectPartOptions{})
	if e != nil {
		t.Fatal(e)
	}
	parts := []minio.CompletePart{{PartNumber: 1, ETag: p1.ETag}, {PartNumber: 2, ETag: p2.ETag}}
	if _, e = s.CompleteMultipart(ctx, key, upload, parts, sum(full), int64(len(full))); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CompleteMultipart(ctx, key, upload, parts, sum(full), int64(len(full))); e != nil {
		t.Fatal("duplicate completion not reconciled", e)
	}
	abortKey := "uploads/abort-fixture"
	abortID, e := core.NewMultipartUpload(ctx, s.Bucket, abortKey, minio.PutObjectOptions{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = core.PutObjectPart(ctx, s.Bucket, abortKey, abortID, 1, bytes.NewReader(last), int64(len(last)), minio.PutObjectPartOptions{}); e != nil {
		t.Fatal(e)
	}
	if e = core.AbortMultipartUpload(ctx, s.Bucket, abortKey, abortID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Client.StatObject(ctx, s.Bucket, abortKey, minio.StatObjectOptions{}); e == nil {
		t.Fatal("aborted object became visible")
	}
	putURL, e := s.Client.PresignedPutObject(ctx, s.Bucket, "uploads/signed-put", time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("PUT", putURL.String(), bytes.NewReader(last))
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("presigned PUT status %d", resp.StatusCode)
	}
	obj, e := s.Client.GetObject(ctx, s.Bucket, "uploads/signed-put", minio.GetObjectOptions{})
	if e != nil {
		t.Fatal(e)
	}
	actual, e := io.ReadAll(obj)
	obj.Close()
	if e != nil || !bytes.Equal(actual, last) {
		t.Fatal("presigned PUT bytes differ")
	}
}
