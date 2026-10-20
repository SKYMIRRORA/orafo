package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/assets"
	"orafo/internal/domain"
	"orafo/internal/uploads"
)

func batchResponse(t *testing.T, w *httptest.ResponseRecorder) uploads.ImportBatch {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("batch HTTP %d: %s", w.Code, w.Body.String())
	}
	var v uploads.ImportBatch
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func inspectionResponse(t *testing.T, w *httptest.ResponseRecorder) uploads.ImportInspection {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("inspect HTTP %d: %s", w.Code, w.Body.String())
	}
	var v uploads.ImportInspection
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func importManifest(p domain.Project, names ...string) uploads.ImportBatchInput {
	v := uploads.ImportBatchInput{ID: domain.ID(), ProjectID: p.ID, BranchID: p.BranchID, Name: "混合目录批次"}
	for _, name := range names {
		parts := strings.Split(name, "/")
		v.Items = append(v.Items, uploads.ImportItemInput{ID: domain.ID(), RelativePath: name, Name: parts[len(parts)-1], Size: 5, MIME: "text/plain", Kind: "text"})
	}
	return v
}
func importSessionInput(b uploads.ImportBatch, item uploads.ImportItem) uploads.Input {
	return uploads.Input{ID: item.UploadID, ProjectID: b.ProjectID, BranchID: b.BranchID, Name: item.Name, Size: item.Size, MIME: item.MIME, Kind: item.Kind, SHA256: item.SHA256, RelativePath: item.RelativePath, ImportBatchID: b.ID, ImportBatchItemID: item.ID}
}

func TestImportBatchManifest100PathsIdempotencyAndAuthority(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	input := importManifest(p)
	for i := 0; i < 100; i++ {
		input.Items = append(input.Items, uploads.ImportItemInput{ID: domain.ID(), Name: fmt.Sprintf("文件-%03d.txt", i), RelativePath: fmt.Sprintf("目录/次级/文件-%03d.txt", i), Size: 5, MIME: "text/plain", Kind: "text"})
	}
	input.Items[0].Kind = "unknown"
	input.Items[1].RelativePath = `C:\Users\private\文件-001.txt`
	input.Items[2].Size = 0
	input.Items[3].RelativePath = "../文件-003.txt"
	batch := batchResponse(t, request(api, "POST", "/api/v1/import-batches", input, cookie, ss.CSRFToken))
	if len(batch.Items) != 100 {
		t.Fatal("manifest truncated on first invalid input")
	}
	for i, item := range batch.Items {
		if item.ID != input.Items[i].ID || item.Ordinal != i || item.SHA256 != "" || item.UploadID != "" {
			t.Fatalf("manifest hash/identity/order changed at %d", i)
		}
		if i < 4 && item.State != "failed" || i >= 4 && item.State != "pending" {
			t.Fatalf("per-item validation wrong at %d: %s", i, item.State)
		}
	}
	if batch.Items[1].RelativePath != "" || batch.Items[3].RelativePath != "" {
		t.Fatal("unsafe path persisted")
	}
	replay := batchResponse(t, request(api, "POST", "/api/v1/import-batches", input, cookie, ss.CSRFToken))
	if replay.ID != batch.ID || replay.Revision != 1 {
		t.Fatal("same manifest not idempotent")
	}
	changed := input
	changed.Items = append([]uploads.ImportItemInput(nil), input.Items...)
	changed.Items[5].Size++
	if request(api, "POST", "/api/v1/import-batches", changed, cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("frozen manifest overwritten")
	}
	if request(api, "POST", "/api/v1/import-batches", input, cookie, "").Code != 403 {
		t.Fatal("CSRF bypass")
	}
	wrong := ss.Principal
	wrong.UserID = domain.ID()
	if _, err := api.Uploads.GetImportBatch(ctx, wrong, batch.ID); err == nil {
		t.Fatal("another user read manifest")
	}
	item := batch.Items[4]
	inspect := uploads.InspectImportInput{ExpectedRevision: item.Revision, SHA256: uploadSum([]byte("hello"))}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := api.Uploads.InspectImportItem(ctx, ss.Principal, batch.ID, item.ID, inspect); err == nil {
		t.Fatal("stale principal bypassed role")
	}
	if _, err := api.Uploads.GetImportBatch(ctx, ss.Principal, batch.ID); err != nil {
		t.Fatal("viewer lost own read receipt", err)
	}
	store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID)
	store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, p.ID)
	if _, err := api.Uploads.InspectImportItem(ctx, ss.Principal, batch.ID, item.ID, inspect); err == nil {
		t.Fatal("archived project accepted batch write")
	}
	if _, err := api.Uploads.GetImportBatch(ctx, ss.Principal, batch.ID); err != nil {
		t.Fatal("archived receipt unreadable", err)
	}
}

func TestImportBatchSameBytesSkipKeepAndIndependentNameCase(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	input := importManifest(p, "目录/a.txt", "目录/b.txt", "另目录/a.txt", "目录/c.txt")
	batch := batchResponse(t, request(api, "POST", "/api/v1/import-batches", input, cookie, ss.CSRFToken))
	sum := uploadSum([]byte("hello"))
	inspect := func(item uploads.ImportItem, hash string) uploads.ImportInspection {
		t.Helper()
		return inspectionResponse(t, request(api, "POST", fmt.Sprintf("/api/v1/import-batches/%s/items/%s/inspect", batch.ID, item.ID), uploads.InspectImportInput{ExpectedRevision: item.Revision, SHA256: hash}, cookie, ss.CSRFToken))
	}
	first := inspect(batch.Items[0], sum)
	if first.Item.State != "ready" || len(first.Exact) != 0 {
		t.Fatal("first item unexpectedly duplicate")
	}
	second := inspect(batch.Items[1], sum)
	if second.Item.State != "needs_review" || len(second.Exact) != 1 || second.Exact[0].Kind != "item" {
		t.Fatal("same batch duplicate missing", second)
	}
	if request(api, "POST", "/api/v1/uploads", importSessionInput(batch, second.Item), cookie, ss.CSRFToken).Code == 200 {
		t.Fatal("unreviewed duplicate uploaded")
	}
	skipped, err := api.Uploads.DecideImportItem(ctx, ss.Principal, batch.ID, second.Item.ID, uploads.DecideImportInput{ExpectedRevision: second.Item.Revision, Action: "skip", DuplicateItemID: first.Item.ID})
	if err != nil {
		t.Fatal(err)
	}
	if skipped.Item.State != "skipped" {
		t.Fatal("skip not distinct")
	}
	in := importSessionInput(batch, first.Item)
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", in, cookie, ss.CSRFToken))
	uploadResponse(t, putPart(api, in, 0, []byte("hello"), cookie, ss.CSRFToken))
	done := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+in.ID+"/complete", nil, cookie, ss.CSRFToken))
	if done.State != "completed" {
		t.Fatal("first incomplete")
	}
	third := inspect(batch.Items[2], uploadSum([]byte("world")))
	if len(third.Exact) != 0 || len(third.SameName) < 1 || third.Item.State != "ready" {
		t.Fatal("name-only case incorrectly exact", third)
	}
	fourth := inspect(batch.Items[3], sum)
	if fourth.Item.State != "needs_review" {
		t.Fatal("asset duplicate missing")
	}
	var assetID string
	for _, match := range fourth.Exact {
		if match.Kind == "asset" {
			assetID = match.ID
		}
	}
	if assetID != done.Result.Asset.ID {
		t.Fatal("wrong duplicate asset")
	}
	kept, err := api.Uploads.DecideImportItem(ctx, ss.Principal, batch.ID, fourth.Item.ID, uploads.DecideImportInput{ExpectedRevision: fourth.Item.Revision, Action: "keep", DuplicateAssetID: assetID})
	if err != nil {
		t.Fatal(err)
	}
	other := importSessionInput(batch, kept.Item)
	if other.ID == in.ID {
		t.Fatal("keep reused original upload identity")
	}
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", other, cookie, ss.CSRFToken))
	uploadResponse(t, putPart(api, other, 0, []byte("hello"), cookie, ss.CSRFToken))
	duplicate := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+other.ID+"/complete", nil, cookie, ss.CSRFToken))
	if duplicate.Result.Asset.ID == done.Result.Asset.ID || duplicate.Result.Take.ID == done.Result.Take.ID {
		t.Fatal("keep aliased original identity")
	}
	// Lost completion response / process restart preserves deterministic result.
	store.Pool.Exec(ctx, `UPDATE upload_sessions SET state='checking',result=NULL,expires_at=now()-interval '1 second' WHERE id=$1`, other.ID)
	store.Pool.Exec(ctx, `UPDATE import_batch_items SET state='checking',result=NULL WHERE id=$1`, fourth.Item.ID)
	beforeReconcile, err := api.Uploads.GetImportBatch(ctx, ss.Principal, batch.ID)
	if err != nil || beforeReconcile.Items[3].State != "expired" {
		t.Fatal("crash+expiry fixture not established", err)
	}
	api = New(store, &assets.Service{Store: store, Root: api.Assets.Root})
	again, err := api.Uploads.Get(ctx, ss.Principal, other.ID)
	if err != nil || again.State != "completed" || again.Result.Asset.ID != duplicate.Result.Asset.ID {
		t.Fatal("unknown completion failed to reconcile", err)
	}
	afterReconcile, err := api.Uploads.GetImportBatch(ctx, ss.Principal, batch.ID)
	if err != nil || afterReconcile.Items[3].State != "completed" {
		t.Fatal("expired committed result not restored into batch", err)
	}
	if _, err = api.Uploads.DecideImportItem(ctx, ss.Principal, batch.ID, fourth.Item.ID, uploads.DecideImportInput{ExpectedRevision: kept.Item.Revision, Action: "skip", DuplicateAssetID: assetID}); err == nil {
		t.Fatal("stale skip won after completion")
	}
	changed := in
	changed.SHA256 = uploadSum([]byte("world"))
	if _, err = api.Uploads.Create(ctx, ss.Principal, changed); err == nil {
		t.Fatal("same upload ID accepted another file")
	}
	var count int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, p.ID).Scan(&count)
	if count != 2 {
		t.Fatalf("skip created asset or recovery duplicated: %d", count)
	}
	final, err := api.Uploads.GetImportBatch(ctx, ss.Principal, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if final.Items[1].State != "skipped" || final.Items[0].State != "completed" || final.Items[3].State != "completed" {
		t.Fatal("batch lost individual outcomes")
	}
}

func TestImportBatchFinalDuplicateGuardAndInvalidDecisionAtomic(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	body := []byte("hello")
	sum := uploadSum(body)
	// Independent manifests inspect before either has registered an asset.
	prepare := func(name string) (uploads.ImportBatch, uploads.ImportItem, uploads.Input) {
		t.Helper()
		batch := batchResponse(t, request(api, "POST", "/api/v1/import-batches", importManifest(p, "目录/"+name), cookie, ss.CSRFToken))
		item, err := api.Uploads.InspectImportItem(ctx, ss.Principal, batch.ID, batch.Items[0].ID, uploads.InspectImportInput{ExpectedRevision: 1, SHA256: sum})
		if err != nil {
			t.Fatal(err)
		}
		in := importSessionInput(batch, item.Item)
		if _, err = api.Uploads.Create(ctx, ss.Principal, in); err != nil {
			t.Fatal(err)
		}
		if _, err = api.Uploads.Put(ctx, ss.Principal, in.ID, 0, sum, bytes.NewReader(body)); err != nil {
			t.Fatal(err)
		}
		return batch, item.Item, in
	}
	first, _, one := prepare("one.txt")
	second, _, two := prepare("two.txt")
	completed, err := api.Uploads.Complete(ctx, ss.Principal, one.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = api.Uploads.Complete(ctx, ss.Principal, two.ID); err == nil {
		t.Fatal("final transaction allowed unreviewed concurrent duplicate")
	}
	batch, err := api.Uploads.GetImportBatch(ctx, ss.Principal, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	item := batch.Items[0]
	if item.State != "needs_review" {
		t.Fatal("race not converted to review", item.State)
	}
	for _, action := range []string{"skip", "keep"} {
		if _, err = api.Uploads.DecideImportItem(ctx, ss.Principal, batch.ID, item.ID, uploads.DecideImportInput{ExpectedRevision: item.Revision, Action: action, DuplicateAssetID: domain.ID()}); err == nil {
			t.Fatal("invalid duplicate source accepted")
		}
	}
	session, err := api.Uploads.Get(ctx, ss.Principal, two.ID)
	if err != nil || session.State != "checking" || session.ReceivedBytes != 5 {
		t.Fatal("invalid decision cancelled upload or lost bytes", err)
	}
	kept, err := api.Uploads.DecideImportItem(ctx, ss.Principal, batch.ID, item.ID, uploads.DecideImportInput{ExpectedRevision: item.Revision, Action: "keep", DuplicateAssetID: completed.Result.Asset.ID})
	if err != nil {
		t.Fatal(err)
	}
	if kept.Item.UploadID != two.ID {
		t.Fatal("decision replaced upload identity")
	}
	if _, err = api.Uploads.Complete(ctx, ss.Principal, two.ID); err != nil {
		t.Fatal("could not retry existing bytes after review", err)
	}
	var count int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, first.ProjectID).Scan(&count)
	if count != 2 {
		t.Fatal("race duplicated or lost original", count)
	}
}

func TestImportBatchFailedAndExpiredSourcesDoNotBlockRemainingFiles(t *testing.T) {
	api, store, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	body := []byte("hello")
	sum := uploadSum(body)
	input := importManifest(p, "目录/bad.mp4", "目录/good.txt")
	input.Items[0].Kind = "video"
	input.Items[0].MIME = "video/mp4"
	batch := batchResponse(t, request(api, "POST", "/api/v1/import-batches", input, cookie, ss.CSRFToken))
	first, err := api.Uploads.InspectImportItem(ctx, ss.Principal, batch.ID, batch.Items[0].ID, uploads.InspectImportInput{ExpectedRevision: 1, SHA256: sum})
	if err != nil {
		t.Fatal(err)
	}
	in := importSessionInput(batch, first.Item)
	if _, err = api.Uploads.Create(ctx, ss.Principal, in); err != nil {
		t.Fatal(err)
	}
	if _, err = api.Uploads.Put(ctx, ss.Principal, in.ID, 0, sum, bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	if _, err = api.Uploads.Complete(ctx, ss.Principal, in.ID); err == nil {
		t.Fatal("invalid movie registered")
	}
	final, err := api.Uploads.GetImportBatch(ctx, ss.Principal, batch.ID)
	if err != nil || final.Items[0].State != "failed" {
		t.Fatal("failed upload not mirrored into batch", err)
	}
	second, err := api.Uploads.InspectImportItem(ctx, ss.Principal, batch.ID, batch.Items[1].ID, uploads.InspectImportInput{ExpectedRevision: 1, SHA256: sum})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Exact) != 0 || second.Item.State != "ready" {
		t.Fatal("failed earlier item falsely offered as reusable duplicate")
	}
	next := importSessionInput(batch, second.Item)
	if _, err = api.Uploads.Create(ctx, ss.Principal, next); err != nil {
		t.Fatal(err)
	}
	if _, err = api.Uploads.Put(ctx, ss.Principal, next.ID, 0, sum, bytes.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	if _, err = api.Uploads.Complete(ctx, ss.Principal, next.ID); err != nil {
		t.Fatal("valid remaining file did not continue", err)
	}
	// An expired earlier upload is ineligible even before the cleanup tick has
	// mirrored its expiry to import_batch_items.
	expired := batchResponse(t, request(api, "POST", "/api/v1/import-batches", importManifest(p, "目录/old.txt", "目录/new.txt"), cookie, ss.CSRFToken))
	otherSum := uploadSum([]byte("world"))
	old, err := api.Uploads.InspectImportItem(ctx, ss.Principal, expired.ID, expired.Items[0].ID, uploads.InspectImportInput{ExpectedRevision: 1, SHA256: otherSum})
	if err != nil {
		t.Fatal(err)
	}
	oldIn := importSessionInput(expired, old.Item)
	if _, err = api.Uploads.Create(ctx, ss.Principal, oldIn); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE upload_sessions SET expires_at=now()-interval '1 second' WHERE id=$1`, oldIn.ID); err != nil {
		t.Fatal(err)
	}
	expiredRead, err := api.Uploads.GetImportBatch(ctx, ss.Principal, expired.ID)
	if err != nil || expiredRead.Items[0].State != "expired" {
		t.Fatal("batch presented expired upload as pending", err)
	}
	latest, err := api.Uploads.InspectImportItem(ctx, ss.Principal, expired.ID, expired.Items[1].ID, uploads.InspectImportInput{ExpectedRevision: 1, SHA256: otherSum})
	if err != nil || latest.Item.State != "ready" || len(latest.Exact) != 0 {
		t.Fatal("expired source blocked new file", err)
	}
	if _, err = api.Uploads.DecideImportItem(ctx, ss.Principal, expired.ID, latest.Item.ID, uploads.DecideImportInput{ExpectedRevision: latest.Item.Revision, Action: "skip", DuplicateItemID: old.Item.ID}); err == nil {
		t.Fatal("expired source allowed skip")
	}
}

func TestImportBatchFilenameValidationMatchesUploadSession(t *testing.T) {
	api, _, ss, p, cookie := uploadFixture(t)
	long := strings.Repeat("字", 110) + ".txt"
	input := importManifest(p, "目录/"+long, "目录/  ", "目录/可上传.txt")
	batch := batchResponse(t, request(api, "POST", "/api/v1/import-batches", input, cookie, ss.CSRFToken))
	for _, item := range batch.Items[:2] {
		if item.State != "failed" || item.ErrorCode != "invalid_name" {
			t.Fatalf("manifest accepted filename that upload Create will reject: %s %s", item.State, item.ErrorCode)
		}
	}
	if batch.Items[2].State != "pending" {
		t.Fatal("bad filename discarded a later valid item")
	}
}
