package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func storyImportFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodCandidateReceiptV1, *atomic.Int32) {
	t.Helper()
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1536, 1024))); e != nil {
		t.Fatal(e)
	}
	calls := &atomic.Int32{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(b.Bytes())}}})
	}))
	t.Cleanup(provider.Close)
	f, in, req := storyDirectionReadyFixture(t, func(f *promptFixture) {
		f.a.Gateway.Image.Endpoint = provider.URL
		f.a.Gateway.Client = provider.Client()
	})
	accepted := storyActualMediaAndAccept(t, f, in.InvocationID, 1, req, "direction")
	storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	return f, in, accepted, calls
}
func storyImportNewPlan(t *testing.T, f *promptFixture, base StoryMethodInvocationRequestV1) StoryMethodInvocationRequestV1 {
	t.Helper()
	ctx := context.Background()
	old, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, base.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	p, e := f.s.PreviewStoryMethodSource(ctx, f.p, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.scope.BranchID, Source: old.Source.Source})
	if e != nil {
		t.Fatal(e)
	}
	source, e := f.s.CaptureStoryMethodSource(ctx, f.p, f.project.ID, domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: f.scope.BranchID, Source: old.Source.Source, ExpectedSnapshotDigest: p.SnapshotDigest})
	if e != nil {
		t.Fatal(e)
	}
	in := base
	in.InvocationID = domain.ID()
	in.Input.Saved = &domain.StoryMethodSourceRefV1{SourceID: source.SourceID, SnapshotDigest: source.SnapshotDigest}
	in.Input.Visual = "still"
	preview, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	a := storyItemAction(t, f, in.InvocationID, 0)
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, a)
	if e != nil || !check.Ready {
		t.Fatal("new plan real structure", check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: check.Digest, Reason: "新计划明确复核同一真实原稿和镜头映射"}); e != nil {
		t.Fatal(e)
	}
	return in
}
func storyImportRequest(t *testing.T, f *promptFixture, parent string, index int, old StoryMethodCandidateReceiptV1) domain.StoryMethodImportRequestV1 {
	return domain.StoryMethodImportRequestV1{Action: storyItemAction(t, f, parent, index), Source: domain.StoryMethodImportSelectionV1{InvocationID: old.InvocationID, ResultID: old.ResultID, RunID: old.Checker.Request.RunID, TakeID: old.Checker.Request.TakeID}}
}
func storyImportCounts(t *testing.T, f *promptFixture) string {
	t.Helper()
	var v string
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('runs',(SELECT count(*) FROM runtime_runs),'outbox',(SELECT count(*) FROM runtime_outbox),'operations',(SELECT count(*) FROM story_method_operations),'budget',(SELECT jsonb_agg(to_jsonb(b) ORDER BY operation_id) FROM story_method_budget_allocations b),'takes',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM takes t),'assets',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM assets a))::text`).Scan(&v); e != nil {
		t.Fatal(e)
	}
	return v
}
func storyImportWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_FILM_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestStoryMethodImportPGNewHumanProofOriginalLineageNoDispatch(t *testing.T) {
	f, old, accepted, calls := storyImportFixture(t)
	ctx := context.Background()
	in := storyImportNewPlan(t, f, old)
	beforeOld, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, old.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	before := storyImportCounts(t, f)
	req := storyImportRequest(t, f, in.InvocationID, 1, accepted)
	options, e := f.svc.StoryMethodImportOptions(ctx, f.scope, domain.StoryMethodImportOptionsRequestV1{Action: req.Action, Limit: 20})
	if e != nil || len(options.Items) != 1 || options.Items[0].Source.ResultID != accepted.ResultID {
		t.Fatal("actual original listing", options, e)
	}
	check, e := f.svc.CheckStoryMethodImport(ctx, f.scope, req)
	if e != nil || !check.Ready || check.Candidate.ImportedFrom == nil {
		t.Fatal("actual bytes check", check, e)
	}
	unreviewed, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, storyGroupAction(t, f, in.InvocationID, 1), false)
	if e != nil || unreviewed.Ready {
		t.Fatal("old acceptance leaked new human review", unreviewed, e)
	}
	command := domain.AcceptStoryMethodImportV1{Request: req, ExpectedCheckerDigest: check.Digest, Reason: "新计划重新查看原图，确认这份方向仍适用 <>&\n新作者结论，不继承旧人审"}
	receipt, e := f.svc.AcceptStoryMethodImport(ctx, f.scope, command)
	if e != nil || receipt.State != "applied" {
		t.Fatal("new acceptance", receipt, e)
	}
	if receipt.ResultID == accepted.ResultID || receipt.Checker.Candidate.Request.Action.InvocationID != in.InvocationID || receipt.Checker.Candidate.ImportedFrom.InvocationID != old.InvocationID {
		t.Fatal("mixed original and new identity")
	}
	replay, e := f.svc.AcceptStoryMethodImport(ctx, f.scope, command)
	if e != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatal("original retry", e)
	}
	read, e := f.a.Repo.StoryMethodImportReceipt(ctx, f.scope, in.InvocationID, req.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, receipt) {
		t.Fatal("exact original GET", e)
	}
	command.Reason += " changed"
	if _, e = f.svc.AcceptStoryMethodImport(ctx, f.scope, command); e == nil {
		t.Fatal("same ID changed body")
	}
	current, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || current.Groups[1].Items[0].RunID != nil || current.Groups[1].Items[0].ImportedFrom == nil || current.Groups[1].State == "accepted" {
		t.Fatal("original Run was new child or group autoaccepted", current, e)
	}
	afterOld, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, old.InvocationID)
	if e != nil || !reflect.DeepEqual(beforeOld, afterOld) || before != storyImportCounts(t, f) || calls.Load() != 1 {
		t.Fatal("old plan/media/budget/dispatch changed", e)
	}
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	records, e := f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, "", 0, 50)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, r := range records.Records {
		found = found || r.Kind == "import" && r.ID == req.Action.MessageID
	}
	if !found {
		t.Fatal("import missing history")
	}
	storyImportWire(t, "import-options", options)
	storyImportWire(t, "import-check", check)
	storyImportWire(t, "import-accepted", receipt)
	storyImportWire(t, "import-projection", current)
	storyImportWire(t, "import-records", records)
}

func TestStoryMethodImportPGConcurrentCASAndStaleTake(t *testing.T) {
	f, old, accepted, _ := storyImportFixture(t)
	ctx := context.Background()
	in := storyImportNewPlan(t, f, old)
	req := storyImportRequest(t, f, in.InvocationID, 1, accepted)
	check, e := f.svc.CheckStoryMethodImport(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	command := domain.AcceptStoryMethodImportV1{Request: req, ExpectedCheckerDigest: check.Digest, Reason: "并发重试仍是同一份人工接收"}
	var wg sync.WaitGroup
	results := make(chan domain.StoryMethodImportReceiptV1, 6)
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.svc.AcceptStoryMethodImport(ctx, f.scope, command)
			results <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal("concurrent original", e)
		}
	}
	var first *domain.StoryMethodImportReceiptV1
	for v := range results {
		if first == nil {
			x := v
			first = &x
		} else if !reflect.DeepEqual(*first, v) {
			t.Fatal("concurrent receipt changed")
		}
	}
	stale := command
	stale.Request.Action.MessageID = domain.ID()
	if _, e = f.svc.AcceptStoryMethodImport(ctx, f.scope, stale); e == nil {
		t.Fatal("new message overwrote already accepted item")
	}
	count := 0
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM story_method_results WHERE invocation_id=$1 AND proof ? 'importedFrom'`, in.InvocationID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}

func TestStoryMethodImportPGRejectsUnknownWrongSourceAndTampering(t *testing.T) {
	f, old, accepted, _ := storyImportFixture(t)
	ctx := context.Background()
	in := storyImportNewPlan(t, f, old)
	req := storyImportRequest(t, f, in.InvocationID, 1, accepted)
	for _, mutate := range []func(*domain.StoryMethodImportRequestV1){func(r *domain.StoryMethodImportRequestV1) { r.Source.RunID = domain.ID() }, func(r *domain.StoryMethodImportRequestV1) { r.Source.TakeID = domain.ID() }, func(r *domain.StoryMethodImportRequestV1) { r.Action.SourceDigest = strings.Repeat("0", 64) }, func(r *domain.StoryMethodImportRequestV1) { r.Action.ExpectedItemRevision++ }, func(r *domain.StoryMethodImportRequestV1) { r.Source.InvocationID = r.Action.InvocationID }} {
		r := req
		mutate(&r)
		if _, e := f.svc.CheckStoryMethodImport(ctx, f.scope, r); e == nil {
			t.Fatal("invalid original accepted", r)
		}
	}
	foreign := f.scope
	foreign.ProjectID = domain.ID()
	if _, e := f.svc.CheckStoryMethodImport(ctx, foreign, req); e == nil {
		t.Fatal("cross project import")
	}
	// Explicit fixture corruption must not be normalized into valid lineage.
	var raw []byte
	if e := f.s.Pool.QueryRow(ctx, `SELECT proof FROM story_method_results WHERE id=$1`, accepted.ResultID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_results SET proof=jsonb_set(proof,'{sha256}',to_jsonb($2::text)) WHERE id=$1`, accepted.ResultID, strings.Repeat("f", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e := f.svc.CheckStoryMethodImport(ctx, f.scope, req); e == nil {
		t.Fatal("tampered original proof")
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_results SET proof=$2 WHERE id=$1`, accepted.ResultID, raw); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='unknown_outcome' WHERE run_id=$1`, req.Source.RunID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.svc.CheckStoryMethodImport(ctx, f.scope, req); e == nil {
		t.Fatal("unknown original accepted")
	}
}

func TestStoryMethodImportPGRechecksAfterBytesAndPreservesOriginalRequest(t *testing.T) {
	f, old, accepted, calls := storyImportFixture(t)
	ctx := context.Background()
	in := storyImportNewPlan(t, f, old)
	req := storyImportRequest(t, f, in.InvocationID, 1, accepted)
	check, e := f.svc.CheckStoryMethodImport(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	command := domain.AcceptStoryMethodImportV1{Request: req, ExpectedCheckerDigest: check.Digest, Reason: "重新查看真实原图 <>&\n不继承原人审"}
	loader := f.svc.loadAsset
	var changed bool
	f.svc.loadAsset = func(ctx context.Context, scope Scope, id string) ([]byte, error) {
		raw, err := loader(ctx, scope, id)
		if err == nil && !changed {
			// A concurrent writer changes the exact dependency after metadata was
			// read, while full bytes are checked outside the transaction.
			_, err = f.s.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, req.Source.TakeID)
			changed = true
		}
		return raw, err
	}
	if _, e = f.svc.AcceptStoryMethodImport(ctx, f.scope, command); e == nil {
		t.Fatal("accepted changed dependency between read and write")
	}
	missing, e := f.a.Repo.StoryMethodImportReceipt(ctx, f.scope, in.InvocationID, req.Action.MessageID)
	if e != nil || missing.State != "not_found" {
		t.Fatal("conflict left terminal receipt", missing, e)
	}
	f.svc.loadAsset = func(ctx context.Context, scope Scope, id string) ([]byte, error) {
		raw, err := loader(ctx, scope, id)
		return append(raw, 0), err
	}
	if _, e = f.svc.CheckStoryMethodImport(ctx, f.scope, req); e == nil {
		t.Fatal("changed actual bytes accepted")
	}
	f.svc.loadAsset = loader
	fresh, e := f.svc.CheckStoryMethodImport(ctx, f.scope, req)
	if e != nil || fresh.Digest == check.Digest || fresh.TakeRevision != check.TakeRevision+1 {
		t.Fatal("fresh dependency identity", fresh, e)
	}
	command.ExpectedCheckerDigest = fresh.Digest
	receipt, e := f.svc.AcceptStoryMethodImport(ctx, f.scope, command)
	if e != nil || receipt.State != "applied" || calls.Load() != 1 {
		t.Fatal(receipt, e)
	}
	if receipt.Request.Reason != command.Reason || !strings.Contains(receipt.CanonicalRequest, `\u003c\u003e\u0026\n`) {
		t.Fatal("canonical author text changed", receipt.CanonicalRequest)
	}
	storyImportWire(t, "import-not-found", missing)
	storyImportWire(t, "import-current-dependency", fresh)
	storyImportWire(t, "import-canonical-special-text", receipt)
}

func storyImportAccept(t *testing.T, f *promptFixture, parent string, index int, old StoryMethodCandidateReceiptV1) domain.StoryMethodImportReceiptV1 {
	t.Helper()
	q := storyImportRequest(t, f, parent, index, old)
	c, e := f.svc.CheckStoryMethodImport(context.Background(), f.scope, q)
	if e != nil {
		t.Fatal(e)
	}
	r, e := f.svc.AcceptStoryMethodImport(context.Background(), f.scope, domain.AcceptStoryMethodImportV1{Request: q, ExpectedCheckerDigest: c.Digest, Reason: "新计划独立查看原图后明确接收，不继承原审核"})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestStoryMethodImportPGEndedSampleNewReviewThenOriginalCoverageReuse(t *testing.T) {
	f, base, direction, calls := storyImportFixture(t)
	ctx := context.Background()
	old := storyImportNewPlan(t, f, base)
	storyImportAccept(t, f, old.InvocationID, 1, direction)
	storyAcceptActualGroup(t, f, old.InvocationID, 1)
	verifyStorySampleChoice(t, f, old.InvocationID)
	view, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, old.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot := view.Source.OrderedShots[0].Entity
	sample := storyActualMediaAndAccept(t, f, old.InvocationID, 2, StoryMethodMediaRequestV1{Action: storyItemAction(t, f, old.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "本镜举起深蓝雨伞，只核对这一画面", Size: "1536x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}, "shot")
	storyAdoptActualResult(t, f, old.InvocationID, 2, sample.ResultID)
	storyAcceptActualGroup(t, f, old.InvocationID, 2)
	if _, e = f.a.Repo.EndStoryMethod(ctx, f.scope, old.InvocationID, storyEndRequest(t, f, old.InvocationID)); e != nil {
		t.Fatal(e)
	}
	if tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: old.InvocationID}); e != nil || !tick.Done {
		t.Fatal("original plan ended", tick, e)
	}
	ended, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, old.InvocationID)
	if e != nil || ended.Lifecycle != "ended" {
		t.Fatal(ended, e)
	}
	next := storyImportNewPlan(t, f, old)
	storyImportAccept(t, f, next.InvocationID, 1, direction)
	storyAcceptActualGroup(t, f, next.InvocationID, 1)
	verifyStorySampleChoice(t, f, next.InvocationID)
	before := storyImportCounts(t, f)
	imported := storyImportAccept(t, f, next.InvocationID, 2, sample)
	current, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, next.InvocationID)
	if e != nil || current.Groups[2].State == "accepted" || current.Groups[2].Items[0].RunID != nil {
		t.Fatal("old accepted sample skipped current group review", e)
	}
	storyAcceptActualGroup(t, f, next.InvocationID, 2)
	reuse := domain.StoryMethodReuseRequestV1{Action: storyItemAction(t, f, next.InvocationID, 3), ResultID: imported.ResultID, Reason: "新计划已独立接收样片，明确用于当前同一镜头"}
	r, e := f.svc.ReuseStoryMethodSample(ctx, f.scope, reuse)
	if e != nil || r.State != "applied" {
		t.Fatal("existing same-plan proof bridge", r, e)
	}
	current, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, next.InvocationID)
	if e != nil || current.Groups[3].Items[0].RunID != nil {
		t.Fatal("old external Run became new coverage child", e)
	}
	if before != storyImportCounts(t, f) || calls.Load() != 2 {
		t.Fatal("import/reuse dispatched or changed actual media/budget")
	}
	again, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, old.InvocationID)
	if e != nil || !reflect.DeepEqual(again, ended) {
		t.Fatal("ended original changed", e)
	}
	storyImportWire(t, "import-ended-sample", imported)
	storyImportWire(t, "import-coverage-reuse", r)
}
