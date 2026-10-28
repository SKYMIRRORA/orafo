package harness

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/domain"
)

type interviewActualCanvas struct {
	renderer     artboard.Renderer
	calls        atomic.Int32
	profileFault error
}

func (r *interviewActualCanvas) Profile(ctx context.Context) (artboard.Profile, error) {
	if r.profileFault != nil {
		return artboard.Profile{}, r.profileFault
	}
	return r.renderer.Profile(ctx)
}
func (r *interviewActualCanvas) Render(ctx context.Context, in artboard.Request) (artboard.Result, error) {
	r.calls.Add(1)
	return r.renderer.Render(ctx, in)
}
func interviewCoverFixture(t *testing.T) (interviewFixture, *InterviewLocal, *interviewActualCanvas, InterviewCoverPlanV1) {
	t.Helper()
	v, _, _ := interviewAudioFixture(t)
	directory := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if directory == "" {
		t.Fatal("actual fixed Canvas test requires ORAFO_ARTBOARD_RENDERER_DIR")
	}
	fixed, err := artboard.FixedNodeRenderer(directory)
	if err != nil {
		t.Fatal(err)
	}
	renderer := &interviewActualCanvas{renderer: fixed}
	local := &InterviewLocal{Repo: v.f.a.Repo, Store: v.f.s, Assets: v.files, Renderer: renderer}
	v.f.a.InterviewLocal = local
	preview, e := local.PreviewCover(v.ctx, v.f.scope, InterviewCoverRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID()})
	if e != nil {
		t.Fatal(e)
	}
	return v, local, renderer, preview
}
func TestInterviewCoverActualCanvasOriginalProductionConcurrentAdmissionAndIndependentReview(t *testing.T) {
	v, local, renderer, plan := interviewCoverFixture(t)
	f, ctx := v.f, v.ctx
	var wg sync.WaitGroup
	results := make([]InterviewCoverReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = local.CreateCover(ctx, f.scope, plan) }(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "accepted" || results[i].JobState != "queued" {
			t.Fatal("original concurrent admission", e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("same original cover returned divergent receipts")
	}
	before := interviewBusinessHashes(t, f)
	savedRenderer := local.Renderer
	local.Renderer = nil
	replay, e := local.CreateCover(ctx, f.scope, plan)
	local.Renderer = savedRenderer
	if e != nil || !reflect.DeepEqual(replay, results[0]) || !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("read-only original cover recovery changed state", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Done || tick.Dispatch[0].ExecutionKind != "local-recipe" {
		t.Fatal("original Production omitted actual Canvas task", e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.ProductionExecuteLocal(ctx, d); e != nil {
		t.Fatal("actual fixed Canvas", e)
	}
	if finished, e := f.a.ProductionFinish(ctx, d); e != nil || !finished.Done {
		t.Fatal("original local task completion bridge", e, finished)
	}
	out, e := local.Cover(ctx, f.scope, v.input.InvocationID, plan.Request.OperationID)
	if e != nil || out.JobState != "delivered" || out.Candidate == nil || renderer.calls.Load() != 1 {
		t.Fatal("actual PNG missing", e, out)
	}
	file, e := v.files.Resolve(ctx, f.p, out.Candidate.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	fp, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	pixels, format, e := image.Decode(fp)
	fp.Close()
	if e != nil || format != "png" || pixels.Bounds().Dx() != 1080 || pixels.Bounds().Dy() != 1080 {
		t.Fatal("actual complete PNG decode", e)
	}
	colors := map[[4]uint32]bool{}
	for y := 100; y < 950; y += 7 {
		for x := 75; x < 1000; x += 7 {
			r, g, b, a := pixels.At(x, y).RGBA()
			colors[[4]uint32{r, g, b, a}] = true
		}
	}
	if len(colors) < 8 {
		t.Fatal("actual Canvas output has no text pixels", len(colors))
	}
	textPixels := actualCanvasTextPixels(t, pixels, plan.Render)
	if len(textPixels) != 3 {
		t.Fatal("actual interview cover must render label, title and subtitle independently", len(textPixels))
	}
	interviewTestWire(t, "actual-canvas-text-pixels", textPixels)
	if root := os.Getenv("ORAFO_INTERVIEW_WIRE"); root != "" {
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		dest := filepath.Join(root, t.Name())
		if e = os.MkdirAll(dest, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dest, "actual-canvas-cover.png"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	before = interviewBusinessHashes(t, f)
	if _, e = f.a.ProductionExecuteLocal(ctx, d); e != nil || renderer.calls.Load() != 1 || !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("completed original worker rendered or wrote twice", e)
	}
	review, e := local.PreviewCoverReview(ctx, f.scope, InterviewCoverReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID(), CoverOperationID: plan.Request.OperationID})
	if e != nil {
		t.Fatal(e)
	}
	request := InterviewCoverReviewRequestV1{Plan: review, ViewedActualImage: false, AcknowledgedCheckIDs: []string{"copy-complete", "legibility", "appearance"}}
	if _, e = local.ReviewCover(ctx, f.scope, request); e == nil {
		t.Fatal("unviewed actual image became human approval")
	}
	request.ViewedActualImage = true
	missing := request
	missing.AcknowledgedCheckIDs = []string{"copy-complete"}
	if _, e = local.ReviewCover(ctx, f.scope, missing); e == nil {
		t.Fatal("partial independent cover review accepted")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("invalid review mutated domain state")
	}
	approved, e := local.ReviewCover(ctx, f.scope, request)
	if e != nil || approved.State != "applied" {
		t.Fatal("synthetic explicit declaration", e)
	}
	before = interviewBusinessHashes(t, f)
	local.Renderer = nil
	again, e := local.ReviewCover(ctx, f.scope, request)
	local.Renderer = savedRenderer
	if e != nil || !reflect.DeepEqual(again, approved) || !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("original cover review replay", e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || tick.Done {
		t.Fatal("cover alone falsely completed parent package", e, tick)
	}
	interviewTestWire(t, "original-cover-admission", results[0])
	interviewTestWire(t, "actual-cover-result", out)
	interviewTestWire(t, "synthetic-cover-review", domain.Row{"syntheticDeclaration": true, "actualHumanVisualReview": false, "receipt": approved})
	staleQuery := review.Request
	staleQuery.OperationID = domain.ID()
	stale, e := local.PreviewCoverReview(ctx, f.scope, staleQuery)
	if e != nil {
		t.Fatal(e)
	}
	staleAck := InterviewCoverReviewRequestV1{Plan: stale, ViewedActualImage: true, AcknowledgedCheckIDs: []string{"copy-complete", "legibility", "appearance"}}
	local.Renderer = nil
	_, unavailableErr := local.ReviewCover(ctx, f.scope, staleAck)
	local.Renderer = savedRenderer
	if unavailableErr == nil {
		t.Fatal("unavailable Canvas silently reviewed image")
	}
	renderer.profileFault = errors.Join(invocationError("INTERVIEW_COVER_CHANGED", "synthetic incomplete verification"), context.DeadlineExceeded)
	_, unavailableErr = local.ReviewCover(ctx, f.scope, staleAck)
	renderer.profileFault = nil
	if !errors.Is(unavailableErr, context.DeadlineExceeded) {
		t.Fatal("incomplete Canvas verification became a rejection", unavailableErr)
	}
	storageFault := errors.New("synthetic Canvas verifier storage unavailable")
	renderer.profileFault = errors.Join(invocationError("INTERVIEW_COVER_CHANGED", "synthetic incomplete verification"), storageFault)
	_, unavailableErr = local.ReviewCover(ctx, f.scope, staleAck)
	renderer.profileFault = nil
	if !errors.Is(unavailableErr, storageFault) {
		t.Fatal("incomplete Canvas file verification became a rejection", unavailableErr)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = local.ReviewCover(cancelled, f.scope, staleAck); e == nil {
		t.Fatal("cancelled cover review became known")
	}
	preEdit, e := local.CoverReview(ctx, f.scope, v.input.InvocationID, staleQuery.OperationID)
	if e != nil || preEdit.State != "not_found" {
		t.Fatal("renderer failure became terminal rejection", e, preEdit)
	}
	// Real original author command changes the saved layer, so the old PNG
	// remains historical evidence and cannot satisfy a fresh image review.
	snap, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.ProgramBranchID)
	if e != nil {
		t.Fatal(e)
	}
	var entity domain.Row
	for _, row := range snap.Entities {
		if domain.String(row, "id") == plan.DesignID {
			entity = row
		}
	}
	if entity == nil {
		t.Fatal("original cover design missing")
	}
	var props domain.Row
	if e = json.Unmarshal(marshal(entity["properties"]), &props); e != nil {
		t.Fatal(e)
	}
	var layers []domain.Row
	if e = json.Unmarshal(marshal(props["elements"]), &layers); e != nil {
		t.Fatal(e)
	}
	for _, layer := range layers {
		if domain.String(layer, "id") == domain.InterviewMethodID(v.input.InvocationID, "cover-title") {
			layer["text"] = "真实改稿后需要重新制作"
		}
	}
	props["elements"] = layers
	edit := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: plan.ProgramBranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.update", Scope: domain.Scope{EntityIDs: []string{plan.DesignID}}, ExpectedRevisions: map[string]int64{plan.DesignID: int64(domain.Number(entity, "revision"))}, Payload: marshal(domain.Row{"id": plan.DesignID, "properties": props})}
	needs, e := f.s.RequiredEditLeases(ctx, f.p, edit)
	if e != nil {
		t.Fatal(e)
	}
	child := &promptFixture{a: f.a, s: f.s, p: f.p, project: f.project, scope: f.scope, svc: f.svc}
	child.scope.BranchID = plan.ProgramBranchID
	edit.EditLeases = storyEditLeaseProofs(t, child, edit.CommandID, needs.Required)
	if _, e = f.s.Execute(ctx, f.p, edit); e != nil {
		t.Fatal("original saved design edit", e)
	}
	nextReview := review.Request
	nextReview.OperationID = domain.ID()
	before = interviewBusinessHashes(t, f)
	if _, e = f.s.Pool.Exec(ctx, `CREATE FUNCTION interview_cover_review_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic cover review write unavailable'; END $$; CREATE TRIGGER interview_cover_review_fault BEFORE INSERT ON interview_method_cover_review_rejections FOR EACH ROW EXECUTE FUNCTION interview_cover_review_fault()`); e != nil {
		t.Fatal(e)
	}
	if _, e = local.ReviewCover(ctx, f.scope, staleAck); e == nil {
		t.Fatal("failed rejection storage became terminal")
	}
	unknown, e := local.CoverReview(ctx, f.scope, v.input.InvocationID, staleQuery.OperationID)
	if e != nil || unknown.State != "not_found" {
		t.Fatal("failed rejection commit returned known outcome", e, unknown)
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER interview_cover_review_fault ON interview_method_cover_review_rejections;DROP FUNCTION interview_cover_review_fault()`); e != nil {
		t.Fatal(e)
	}
	rejections := make([]InterviewCoverReviewReceiptV1, 2)
	errs = make([]error, 2)
	for i := range rejections {
		wg.Add(1)
		go func(i int) { defer wg.Done(); rejections[i], errs[i] = local.ReviewCover(ctx, f.scope, staleAck) }(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil || rejections[i].State != "rejected" || rejections[i].Code != "INTERVIEW_COVER_CHANGED" || rejections[i].Request == nil || !reflect.DeepEqual(*rejections[i].Request, staleAck) || rejections[i].RecordedAt == nil || rejections[i].Revision != 0 {
			t.Fatal("changed Canvas gained approval or lost rejection", err, rejections[i])
		}
	}
	if !reflect.DeepEqual(rejections[0], rejections[1]) {
		t.Fatal("concurrent cover rejection differs")
	}
	retained, e := local.CoverReview(ctx, f.scope, v.input.InvocationID, staleQuery.OperationID)
	if e != nil || !reflect.DeepEqual(retained, rejections[0]) {
		t.Fatal("original cover rejection GET differs", e)
	}
	local.Renderer = nil
	rejectedReplay, e := local.ReviewCover(ctx, f.scope, staleAck)
	local.Renderer = savedRenderer
	if e != nil || !reflect.DeepEqual(rejectedReplay, retained) {
		t.Fatal("exact rejected review cannot reopen without renderer", e)
	}
	otherBody := staleAck
	otherBody.AcknowledgedCheckIDs = []string{"appearance", "legibility", "copy-complete"}
	if _, e = local.ReviewCover(ctx, f.scope, otherBody); e == nil {
		t.Fatal("rejected cover identity replaced full declaration")
	}
	var rejectionRows int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM interview_method_cover_review_rejections WHERE operation_id=$1`, staleQuery.OperationID).Scan(&rejectionRows); e != nil || rejectionRows != 1 {
		t.Fatal("rejection rows", e, rejectionRows)
	}
	if _, e = local.PreviewCoverReview(ctx, f.scope, nextReview); e == nil {
		t.Fatal("old image passed after saved text edit")
	}
	historical, e := local.CoverReview(ctx, f.scope, v.input.InvocationID, approved.OperationID)
	if e != nil || !reflect.DeepEqual(historical, approved) || !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("actual design edit destroyed original review", e)
	}
	interviewTestWire(t, "stale-design-review-rejection", retained)
}
func TestInterviewCoverOriginalAdmissionAtomicFailureAndUnknown(t *testing.T) {
	v, local, renderer, plan := interviewCoverFixture(t)
	f, ctx := v.f, v.ctx
	if _, e := f.s.Pool.Exec(ctx, `CREATE FUNCTION interview_cover_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic cover admission write unavailable'; END $$; CREATE TRIGGER interview_cover_fault BEFORE INSERT ON interview_method_cover_jobs FOR EACH ROW EXECUTE FUNCTION interview_cover_fault()`); e != nil {
		t.Fatal(e)
	}
	before := interviewBusinessHashes(t, f)
	if _, e := local.CreateCover(ctx, f.scope, plan); e == nil {
		t.Fatal("original cover admission failure hidden")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("cover failure left orphan original Run")
	}
	if _, e := f.s.Pool.Exec(ctx, `DROP TRIGGER interview_cover_fault ON interview_method_cover_jobs;DROP FUNCTION interview_cover_fault()`); e != nil {
		t.Fatal(e)
	}
	receipt, e := local.CreateCover(ctx, f.scope, plan)
	if e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	if e = f.a.ProductionChildFailed(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	unknown, e := local.Cover(ctx, f.scope, v.input.InvocationID, receipt.OperationID)
	if e != nil || unknown.JobState != "unknown" || unknown.Candidate != nil {
		t.Fatal("interrupted local result falsely completed", e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || tick.Done || renderer.calls.Load() != 0 {
		t.Fatal("unknown original cover silently replaced", e, tick)
	}
	next := plan.Request
	next.OperationID = domain.ID()
	replacement, e := local.PreviewCover(ctx, f.scope, next)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = local.CreateCover(ctx, f.scope, replacement); e == nil {
		t.Fatal("unknown cover admitted unrelated replacement")
	}
	foreign := f.scope
	foreign.ActorID = domain.ID()
	if _, e = local.Cover(ctx, foreign, v.input.InvocationID, receipt.OperationID); e == nil {
		t.Fatal("foreign actor read cover")
	}
	interviewTestWire(t, "unknown-original-cover", unknown)
}
func TestInterviewCoverQueuedOriginalCancellationPreservesAdmission(t *testing.T) {
	v, local, renderer, plan := interviewCoverFixture(t)
	f, ctx := v.f, v.ctx
	accepted, e := local.CreateCover(ctx, f.scope, plan)
	if e != nil {
		t.Fatal(e)
	}
	action := interviewAction(interviewCurrent(t, v), "cancel")
	if _, e = f.s.InterviewMethodAction(ctx, f.p, f.project.ID, action); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 || renderer.calls.Load() != 0 {
		t.Fatal("queued cancellation dispatched Canvas", e, tick)
	}
	retained, e := local.Cover(ctx, f.scope, v.input.InvocationID, accepted.OperationID)
	if e != nil || retained.JobState != "cancelled" || retained.Candidate != nil || retained.CanonicalRequest != accepted.CanonicalRequest {
		t.Fatal("cancel lost original admission", e)
	}
	before := interviewBusinessHashes(t, f)
	if _, e = f.a.ProductionExecuteLocal(ctx, interviewCoverDispatch(plan)); e == nil {
		t.Fatal("cancelled original cover executed")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) || renderer.calls.Load() != 0 {
		t.Fatal("cancelled original worker modified state")
	}
	interviewTestWire(t, "cancelled-original-cover", retained)
}
