package harness

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestStoryMethodPGMediaDurableRejectionOwnsOriginalRunID(t *testing.T) {
	f, in, request := storyDirectionReadyFixture(t)
	ctx := context.Background()
	preview, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	create := CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: strings.Repeat("0", 64)}
	rejected, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, create)
	if e != nil || rejected.State != "rejected" || rejected.Request == nil || rejected.Preview != nil || rejected.RequestHash != imageHash([]byte(rejected.CanonicalRequest)) {
		t.Fatal(rejected, e)
	}
	for i := 0; i < 2; i++ {
		got, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
		if e != nil || !reflect.DeepEqual(got, rejected) {
			t.Fatal("original GET mismatch", e)
		}
	}
	retry, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, create)
	if e != nil || !reflect.DeepEqual(retry, rejected) {
		t.Fatal("retry changed rejected proof", e)
	}
	create.ExpectedPreviewDigest = preview.Digest
	if _, e = f.svc.CreateStoryMethodMedia(ctx, f.scope, create); e == nil || !strings.Contains(e.Error(), "IDEMPOTENCY_CONFLICT") {
		t.Fatal("same ID replaced original request", e)
	}
	run, e := f.svc.prepareStoryMethodMedia(ctx, f.scope, request, preview.Selection.Source)
	if e != nil {
		t.Fatal(e)
	}
	run.ProductionDomain = nil
	run.StoryMethodMedia = nil
	if e = f.a.Repo.Create(ctx, run); e == nil || !strings.Contains(e.Error(), "IDEMPOTENCY_CONFLICT") {
		t.Fatal("ordinary Run reused rejected identity", e)
	}
	var runs, ops int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM story_method_operations WHERE run_id=$1)`, preview.RunID).Scan(&runs, &ops); e != nil || runs != 0 || ops != 0 || f.calls.Load() != 0 {
		t.Fatal("rejection produced side effect", runs, ops, e)
	}
}
