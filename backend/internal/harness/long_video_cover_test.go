package harness

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/domain"
)

type longVideoActualCanvas struct {
	renderer artboard.Renderer
	calls    atomic.Int32
}

func (r *longVideoActualCanvas) Profile(ctx context.Context) (artboard.Profile, error) {
	return r.renderer.Profile(ctx)
}
func (r *longVideoActualCanvas) Render(ctx context.Context, in artboard.Request) (artboard.Result, error) {
	r.calls.Add(1)
	return r.renderer.Render(ctx, in)
}
func TestLongVideoCoverActualCanvasOriginalProductionIndependentRatiosAndImmutableFrames(t *testing.T) {
	v := newLongVideoFixture(t)
	directory := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if directory == "" {
		t.Fatal("actual Canvas test requires fixed renderer directory")
	}
	adopt := longVideoAdoptFixture(t, v)
	f, ctx := v.f, v.ctx
	fixed, err := artboard.FixedNodeRenderer(directory)
	if err != nil {
		t.Fatal(err)
	}
	renderer := &longVideoActualCanvas{renderer: fixed}
	local := &LongVideoLocal{Repo: f.a.Repo, Store: f.s, Assets: v.files, Renderer: renderer}
	f.a.LongVideoLocal = local
	var finished []LongVideoCoverReceiptV1
	formats := map[string]bool{}
	for _, output := range adopt.LongVideo.Outputs {
		plan, e := local.PreviewCover(ctx, f.scope, LongVideoCoverRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: f.scope.BranchID, VariantBranchID: output.BranchID, OperationID: domain.ID(), UsageID: output.UsageIDs[1], SourceTick: output.CoverSourceTick, Title: "保留完整条件，再采用结论"})
		if e != nil {
			t.Fatal(e)
		}
		width, height := 1920, 1080
		if output.Format == "vertical" {
			width, height = 1080, 1920
		} else if output.Format != "horizontal" {
			t.Fatal("fixture gained an unverified cover format", output.Format)
		}
		if formats[output.Format] || plan.Width != width || plan.Height != height {
			t.Fatal("cover ratio must independently match the requested format", output.Format, plan.Width, plan.Height)
		}
		formats[output.Format] = true
		var wg sync.WaitGroup
		results := make([]LongVideoCoverReceiptV1, 2)
		errs := make([]error, 2)
		for i := range results {
			wg.Add(1)
			go func(i int) { defer wg.Done(); results[i], errs[i] = local.CreateCover(ctx, f.scope, plan) }(i)
		}
		wg.Wait()
		for i, e := range errs {
			if e != nil || results[i].JobState != "queued" {
				t.Fatal("concurrent original cover admission", e, results[i])
			}
		}
		if !reflect.DeepEqual(results[0], results[1]) {
			t.Fatal("concurrent admission duplicated original identity")
		}
		saved := local.Renderer
		local.Renderer = nil
		again, e := local.CreateCover(ctx, f.scope, plan)
		local.Renderer = saved
		if e != nil || !reflect.DeepEqual(again, results[0]) {
			t.Fatal("same ID recovery requires rendering", e)
		}
		changed := plan
		changed.Request.Title = "不同标题"
		changed.Digest = LongVideoCoverPlanDigest(changed)
		if _, e = local.CreateCover(ctx, f.scope, changed); e == nil {
			t.Fatal("same operation replaced full request")
		}
		pending := plan.Request
		pending.OperationID = domain.ID()
		another, e := local.PreviewCover(ctx, f.scope, pending)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = local.CreateCover(ctx, f.scope, another); e == nil {
			t.Fatal("unknown/pending cover replaced by a fresh ID")
		}
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
		if e != nil || len(tick.Dispatch) != 1 || tick.Done || tick.Dispatch[0].ExecutionKind != "local-recipe" {
			t.Fatal("original Production cover dispatch", e, tick)
		}
		d := tick.Dispatch[0]
		if _, e = f.a.ProductionExecuteLocal(ctx, d); e != nil {
			t.Fatal("actual frame, crop, Canvas, original assets", e)
		}
		if result, e := f.a.ProductionFinish(ctx, d); e != nil || !result.Done {
			t.Fatal("local cover completion bridge", e, result)
		}
		result, e := local.Cover(ctx, f.scope, v.input.InvocationID, plan.Request.OperationID)
		if e != nil || result.Candidate == nil || result.JobState != "delivered" {
			t.Fatal("actual original cover missing", e, result)
		}
		calls := renderer.calls.Load()
		if _, e = f.a.ProductionExecuteLocal(ctx, d); e != nil || renderer.calls.Load() != calls {
			t.Fatal("completed cover rerendered", e)
		}
		c := result.Candidate
		spool, found, e := f.a.readLongVideoCoverSpool(d.RunID, plan)
		if e != nil || !found || c.Frame.SourceSHA256 != plan.Media.SHA256 || c.Crop.SourceFrameSHA256 != c.Frame.SHA256 {
			t.Fatal("source frame proof lost", e)
		}
		tampered := spool
		tampered.FramePNG = append([]byte(nil), spool.FramePNG...)
		tampered.FramePNG[30] ^= 1
		if validateLongVideoCoverSpool(plan, tampered) == nil {
			t.Fatal("tampered full source frame accepted")
		}
		tampered = spool
		tampered.Frame.ActualFramePTS++
		if validateLongVideoCoverSpool(plan, tampered) == nil {
			t.Fatal("tampered real frame time accepted")
		}
		for label, asset := range map[string]string{"actual-cover": c.AssetID, "actual-source-frame": c.FrameAssetID, "actual-crop": c.CropAssetID} {
			file, e := v.files.Resolve(ctx, f.p, asset)
			if e != nil {
				t.Fatal(e)
			}
			fp, e := os.Open(file)
			if e != nil {
				t.Fatal(e)
			}
			pixels, e := png.Decode(fp)
			fp.Close()
			if e != nil {
				t.Fatal("full saved PNG decode", e)
			}
			if label == "actual-cover" && (pixels.Bounds().Dx() != plan.Width || pixels.Bounds().Dy() != plan.Height) {
				t.Fatal("actual cover dimensions changed")
			}
			if label == "actual-source-frame" && (pixels.Bounds().Dx() != plan.Proof.Width || pixels.Bounds().Dy() != plan.Proof.Height) {
				t.Fatal("saved original frame was replaced by its format crop")
			}
			if label == "actual-crop" && (pixels.Bounds().Dx() != c.Crop.Geometry.CropPixels.Width || pixels.Bounds().Dy() != c.Crop.Geometry.CropPixels.Height) {
				t.Fatal("saved independent format crop dimensions changed")
			}
			if label == "actual-cover" {
				colors := map[[4]uint32]bool{}
				for y := 0; y < plan.Height; y += 11 {
					for x := 0; x < plan.Width; x += 11 {
						r, g, b, a := pixels.At(x, y).RGBA()
						colors[[4]uint32{r, g, b, a}] = true
					}
				}
				if len(colors) < 8 {
					t.Fatal("cover output lacks actual title pixels", len(colors))
				}
				textPixels := actualCanvasTextPixels(t, pixels, spool.Render)
				if len(textPixels) != 1 {
					t.Fatal("actual long-video cover must retain one measured title foreground layer", textPixels)
				}
				if textPixels[0].RequestedText != plan.Request.Title {
					t.Fatal("Canvas request changed the original title input", textPixels[0].RequestedText, plan.Request.Title)
				}
				longVideoWire(t, output.Format+"-actual-canvas-text-pixels", textPixels)
			}
			if root := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); root != "" {
				dir := filepath.Join(root, t.Name())
				if e = os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				raw, e := os.ReadFile(file)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(dir, output.Format+"-"+label+".png"), raw, 0600); e != nil {
					t.Fatal(e)
				}
			}
		}
		snapshot, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, output.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		var design domain.Row
		for _, row := range snapshot.Entities {
			if domain.String(row, "id") == plan.DesignID {
				if e = json.Unmarshal(marshal(row["properties"]), &design); e != nil {
					t.Fatal(e)
				}
			}
		}
		if !reflect.DeepEqual(design, spool.Design) {
			t.Fatal("saved editable design differs from Canvas input")
		}
		longVideoWire(t, output.Format+"-actual-cover", result)
		longVideoWire(t, output.Format+"-editable-design", design)
		finished = append(finished, result)
		review, e := local.PreviewCoverReview(ctx, f.scope, LongVideoCoverReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: f.scope.BranchID, CoverOperationID: plan.Request.OperationID, OperationID: domain.ID()})
		if e != nil {
			t.Fatal(e)
		}
		request := LongVideoCoverReviewRequestV1{Plan: review, ViewedActualImage: false, AcknowledgedCheckIDs: append([]string(nil), longVideoCoverCheckIDs...)}
		if _, e = local.ReviewCover(ctx, f.scope, request); e == nil {
			t.Fatal("unviewed actual image became review")
		}
		request.ViewedActualImage = true
		partial := request
		partial.AcknowledgedCheckIDs = partial.AcknowledgedCheckIDs[:1]
		if _, e = local.ReviewCover(ctx, f.scope, partial); e == nil {
			t.Fatal("partial source/crop/title declaration accepted")
		}
		reviewed, e := local.ReviewCover(ctx, f.scope, request)
		if e != nil || reviewed.State != "applied" {
			t.Fatal("synthetic explicit review declaration", e)
		}
		againReview, e := local.ReviewCover(ctx, f.scope, request)
		if e != nil || !reflect.DeepEqual(againReview, reviewed) {
			t.Fatal("review replay differs", e)
		}
		longVideoWire(t, output.Format+"-synthetic-review", domain.Row{"syntheticDeclaration": true, "actualHumanVisualReview": false, "receipt": reviewed})
		staleRequest := review.Request
		staleRequest.OperationID = domain.ID()
		stalePlan, e := local.PreviewCoverReview(ctx, f.scope, staleRequest)
		if e != nil {
			t.Fatal(e)
		}
		staleDeclaration := LongVideoCoverReviewRequestV1{Plan: stalePlan, ViewedActualImage: true, AcknowledgedCheckIDs: append([]string(nil), longVideoCoverCheckIDs...)}
		// Editing the native Design is allowed, but the previous PNG cannot then
		// satisfy a fresh independent review. The historical receipt remains exact.
		var entity domain.Row
		for _, row := range snapshot.Entities {
			if domain.String(row, "id") == plan.DesignID {
				entity = row
			}
		}
		var changedDesign domain.Row
		if e = json.Unmarshal(marshal(design), &changedDesign); e != nil {
			t.Fatal(e)
		}
		for _, raw := range changedDesign["elements"].([]any) {
			layer := raw.(map[string]any)
			if layer["type"] == "text" {
				layer["text"] = "真实改稿后，需要重新制作"
			}
		}
		edit := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: output.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.update", Scope: domain.Scope{EntityIDs: []string{plan.DesignID}}, ExpectedRevisions: map[string]int64{plan.DesignID: int64(domain.Number(entity, "revision"))}, Payload: marshal(domain.Row{"id": plan.DesignID, "properties": changedDesign})}
		needs, e := f.s.RequiredEditLeases(ctx, f.p, edit)
		if e != nil {
			t.Fatal(e)
		}
		branchFixture := &promptFixture{a: f.a, s: f.s, p: f.p, project: f.project, scope: f.scope, svc: f.svc}
		branchFixture.scope.BranchID = output.BranchID
		edit.EditLeases = storyEditLeaseProofs(t, branchFixture, edit.CommandID, needs.Required)
		if _, e = f.s.Execute(ctx, f.p, edit); e != nil {
			t.Fatal("native design edit", e)
		}
		longVideoCoverRejectedAfterActualEdit(t, &v, local, staleDeclaration)
		freshReview := review.Request
		freshReview.OperationID = domain.ID()
		if _, e = local.PreviewCoverReview(ctx, f.scope, freshReview); e == nil {
			t.Fatal("old PNG accepted after actual editable title changed")
		}
		history, e := local.CoverReview(ctx, f.scope, v.input.InvocationID, review.Request.OperationID)
		if e != nil || !reflect.DeepEqual(history, reviewed) {
			t.Fatal("original review receipt changed after native edit", e)
		}
	}
	if len(finished) != 2 || !formats["horizontal"] || !formats["vertical"] || finished[0].Candidate.AssetID == finished[1].Candidate.AssetID || finished[0].Candidate.CropAssetID == finished[1].Candidate.CropAssetID || finished[0].Plan.DesignID == finished[1].Plan.DesignID || renderer.calls.Load() != 2 || v.calls.Load() != 1 {
		t.Fatal("independent aspect cover identities or provider call count lost")
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.input.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("covers falsely completed the full delivery", e, tick)
	}
}
