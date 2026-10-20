package harness

import (
	"bytes"
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestStoryMediaBudgetPGUnknownAllocationStillBlocksMediaAndText(t *testing.T) {
	ctx := context.Background()
	f, parent, request := storyDirectionReadyFixture(t)
	request.Budget.MaxOutputTokens = 4096
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	r, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: p.Digest})
	if e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	run, e := f.a.Repo.Get(ctx, p.RunID)
	if e != nil || run.Budget != request.Budget {
		t.Fatal("original Run budget changed", e)
	}
	var tokens int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (allocation->>'outputTokens')::int FROM story_method_budget_allocations WHERE operation_id=$1`, p.OperationID).Scan(&tokens); e != nil || tokens != 0 {
		t.Fatal(tokens, e)
	}
	// An old allocation remains counted even when its external outcome is unknown.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE story_method_budget_allocations SET allocation=jsonb_set(allocation,'{outputTokens}','99900'::jsonb),state='unknown' WHERE operation_id=$1`, p.OperationID); e != nil {
		t.Fatal(e)
	}
	read := func() []byte {
		var raw []byte
		if e := f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(b) FROM story_method_budget_allocations b WHERE operation_id=$1`, p.OperationID).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		return raw
	}
	original := read()
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	want, e := reserveStoryMethodMediaBudget(ctx, tx, parent.InvocationID, run)
	if e != nil || want.OutputTokens != 0 || want.Images != 1 || want.ProviderOperations != 1 {
		t.Fatal(want, e)
	}
	if _, e = reserveStoryMethodAllocation(ctx, tx, parent.InvocationID, storyMethodAllocationV1{ProviderOperations: 1, OutputTokens: 101}); e == nil {
		t.Fatal("text allocation bypassed remaining tokens")
	}
	_ = tx.Rollback(ctx)
	if !bytes.Equal(original, read()) {
		t.Fatal("check refunded or mutated old allocation")
	}
	for _, key := range []string{"images", "providerOperations"} {
		tx, e = f.s.Pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		limit := parent.Budget.MaxImages
		if key == "providerOperations" {
			limit = parent.Budget.MaxProviderOperations
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_budget_allocations SET allocation=jsonb_set(allocation,ARRAY[$2::text],to_jsonb($3::int)) WHERE operation_id=$1`, p.OperationID, key, limit); e != nil {
			t.Fatal(e)
		}
		if _, e = reserveStoryMethodMediaBudget(ctx, tx, parent.InvocationID, run); e == nil {
			t.Fatal("unknown " + key + " reservation ignored")
		}
		_ = tx.Rollback(ctx)
	}
	if !bytes.Equal(original, read()) {
		t.Fatal("guard changed original reservation")
	}
	if f.calls.Load() != 0 {
		t.Fatal("budget validation called provider")
	}
	// Invalid/foreign inputs fail before touching a transaction.
	for _, bad := range []Run{{}, {Modality: "text"}, {Modality: "audio"}} {
		if _, e = reserveStoryMethodMediaBudget(ctx, nil, parent.InvocationID, bad); e == nil {
			t.Fatal("non-media run used zero-token allocation")
		}
	}
	if _, e = reserveStoryMethodMediaBudget(ctx, nil, domain.ID(), run); e == nil {
		t.Fatal("foreign parent borrowed allocation")
	}
	for _, kind := range []string{"text", "audio"} {
		bad := request
		bad.Generation.Kind = kind
		if bad.validate(f.scope) == nil {
			t.Fatal("foreign modality accepted")
		}
	}
	bad := request
	bad.Budget.MaxVideos = 1
	if bad.validate(f.scope) == nil {
		t.Fatal("mixed media budget accepted")
	}
}

func TestStoryMediaBudgetPGActualVideoAndImagesReserveOnlyTheirMedia(t *testing.T) {
	storyVisualEditChain(t, "silent", func(f *promptFixture, parent string) {
		var rows, images, videos, tokens int
		e := f.s.Pool.QueryRow(context.Background(), `SELECT count(*),COALESCE(sum((b.allocation->>'images')::int),0),COALESCE(sum((b.allocation->>'videos')::int),0),COALESCE(sum((b.allocation->>'outputTokens')::int),0) FROM story_method_budget_allocations b JOIN story_method_operations o ON o.id=b.operation_id WHERE b.invocation_id=$1 AND o.kind='creative-media'`, parent).Scan(&rows, &images, &videos, &tokens)
		if e != nil || rows < 3 || images < 2 || videos != 1 || tokens != 0 {
			t.Fatal(rows, images, videos, tokens, e)
		}
	})
}
