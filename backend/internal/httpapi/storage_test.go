package httpapi

import (
	"bytes"
	"context"
	"github.com/minio/minio-go/v7"
	"image"
	"image/color"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"testing"
)

func TestSeaweedAssetCacheRecoveryAndAuthorization(t *testing.T) {
	if os.Getenv("ORAFO_TEST_S3") != "1" {
		t.Skip("set ORAFO_TEST_S3=1 for asset cache recovery integration")
	}
	api, store := testAPI(t)
	remote, e := objectstore.FromEnv()
	if e != nil || remote == nil {
		t.Fatal("missing storage config", e)
	}
	remote.Bucket = "orafo-cache-" + domain.ID()[:8]
	api.Assets.ObjectStore = remote
	t.Cleanup(func() {
		ctx := context.Background()
		for o := range remote.Client.ListObjects(ctx, remote.Bucket, minio.ListObjectsOptions{Recursive: true}) {
			remote.Client.RemoveObject(ctx, remote.Bucket, o.Key, minio.RemoveObjectOptions{})
		}
		remote.Client.RemoveBucket(ctx, remote.Bucket)
	})
	ctx := context.Background()
	ss, e := store.Setup(ctx, "存储验证用户", "storage-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	project, e := store.CreateProject(ctx, p, "原件恢复", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 180, A: 255})
	var original bytes.Buffer
	png.Encode(&original, img)
	asset, take, e := api.Assets.RegisterOperation(ctx, p, project.ID, "", "cache-fixture", "原件.png", "image/png", bytes.NewReader(original.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	if take.Selected {
		t.Fatal("S3 upload auto-adopted candidate")
	}
	path, e := api.Assets.Resolve(ctx, p, asset.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	restored, e := api.Assets.Resolve(ctx, p, asset.ID)
	if e != nil {
		t.Fatal("cache miss did not recover S3 original", e)
	}
	got, e := os.ReadFile(restored)
	if e != nil || !bytes.Equal(got, original.Bytes()) {
		t.Fatal("S3 restored different bytes")
	}
	os.WriteFile(restored, []byte("corrupted cache"), 0600)
	if _, e = api.Assets.Resolve(ctx, p, asset.ID); e != nil {
		t.Fatal("corrupt cache was not quarantined and restored", e)
	}
	got, _ = os.ReadFile(restored)
	if !bytes.Equal(got, original.Bytes()) {
		t.Fatal("cache repair differs")
	}
	forged := data.Principal{WorkspaceID: domain.ID(), UserID: p.UserID, Role: "owner"}
	if _, e = api.Assets.Resolve(ctx, forged, asset.ID); e == nil {
		t.Fatal("unauthorized caller materialized another workspace asset")
	}
	again, _, e := api.Assets.RegisterOperation(ctx, p, project.ID, "", "cache-fixture", "原件.png", "image/png", bytes.NewReader(original.Bytes()))
	if e != nil || again.ID != asset.ID {
		t.Fatal("S3-backed operation retry duplicated asset", e)
	}
}
