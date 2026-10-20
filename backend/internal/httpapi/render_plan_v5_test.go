package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func motionPlanHTTPFixture(t *testing.T) (assetSearchHTTPFixture, domain.Snapshot, domain.RenderPlanV5) {
	t.Helper()
	f, c := motionHTTPFixture(t)
	base := "/api/v1/projects/" + f.project.ID
	asRow(t, request(f.api, "POST", base+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	captionID := domain.ID()
	captionStyle := domain.DefaultCaptionStyle()
	captionStyle.FontSizeBP = 537
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "caption.upsert", domain.Row{"id": captionID, "text": "固定排版字幕", "startTick": 40, "endTick": 960, "timebase": 1000, "style": captionStyle}, map[string]int64{captionID: 0}, nil, nil))
	w := request(f.api, "GET", base+"/render-plan/v5?branchId="+f.project.BranchID+"&width=160&height=160", nil, f.cookie, "")
	asRow(t, w, 200)
	var response domain.RenderPlanResponseV5
	if e := json.Unmarshal(w.Body.Bytes(), &response); e != nil {
		t.Fatal(e)
	}
	if e := domain.ValidateRenderPlanIdentityV5(response.Plan); e != nil {
		t.Fatal(e)
	}
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	return f, snap, response.Plan
}
func motionIdentity(p domain.RenderPlanV5) data.RenderRequestIdentity {
	return data.RenderRequestIdentity{BranchID: p.Scope.BranchID, Mode: p.Output.Mode, Width: p.Output.Width, Height: p.Output.Height, ExpectedPlanDigest: p.PlanDigest}
}
func TestPictureMotionV5HTTPPreviewIsolationCancelAndFixedAdmission(t *testing.T) {
	f, snap, p := motionPlanHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID
	q := "?branchId=" + f.project.BranchID
	for _, route := range []string{"/render-plan", "/render-plan/v3", "/render-plan/v4"} {
		asRow(t, request(f.api, "GET", base+route+q, nil, f.cookie, ""), 422)
	}
	before := programHTTPState(t, f)
	rid := domain.ID()
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": p.PlanDigest, "requestId": rid}
	route := base + "/render-preview/program-v5"
	w := request(f.api, "POST", route+"/prepare", body, f.cookie, f.csrf)
	if w.Code != 200 && w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var v domain.ProgramPreviewResponse
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	deadline := time.Now().Add(20 * time.Second)
	for v.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		w = request(f.api, "GET", v.StatusURL, nil, f.cookie, "")
		asRow(t, w, 200)
		_ = json.Unmarshal(w.Body.Bytes(), &v)
	}
	if v.Status != "ready" || v.Proxy == nil || v.SchemaVersion != 5 || v.Kind != domain.ProgramPreviewKindV5 || v.Rendition != domain.ProgramPreviewRenditionV5 || v.Plan.PlanDigest != p.PlanDigest {
		t.Fatal(v)
	}
	if domain.RenderDigest(before) != domain.RenderDigest(programHTTPState(t, f)) {
		t.Fatal("preview wrote business data")
	}
	proxy := request(f.api, "GET", v.Proxy.URL, nil, f.cookie, "")
	if proxy.Code != 200 {
		t.Fatal(proxy.Code)
	}
	if programRangeRequest(f, v.Proxy.URL, f.cookie, map[string]string{"Range": "bytes=0-15"}).Code != 206 {
		t.Fatal("range failed")
	}
	for _, version := range []string{"program", "program-v3", "program-v4"} {
		asRow(t, request(f.api, "GET", base+"/render-preview/"+version+"/requests/"+rid+q, nil, f.cookie, ""), 404)
	}
	id := domain.ID()
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, p, motionIdentity(p)); e != nil {
		t.Fatal(e)
	}
	loaded, opt, principal, state, e := f.store.LoadRenderPlanExecutionV5(ctx, id)
	if e != nil || state != "queued" || principal.UserID != f.actor.UserID || opt.RenderPlan.PlanDigest != p.PlanDigest || domain.RenderDigest(loaded) != domain.RenderDigest(snap) {
		t.Fatal("fixed execution load", e)
	}
	cancel := domain.Row{"actorId": f.actor.UserID, "workspaceId": f.actor.WorkspaceID, "branchId": f.project.BranchID, "expectedPlanDigest": p.PlanDigest}
	cancelRoute := base + "/render/" + id + "/cancel"
	r := asRow(t, request(f.api, "POST", cancelRoute, cancel, f.cookie, f.csrf), 200)
	if r["status"] != "cancelled" {
		t.Fatal(r)
	}
	if ok, e := f.store.ClaimRenderAttemptV5(ctx, id, domain.ID()); e != nil || ok {
		t.Fatal("cancelled claimed", e)
	}
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, p, motionIdentity(p)); e != nil {
		t.Fatal("cancelled original retry lost", e)
	}
	asRow(t, request(f.api, "DELETE", route+"/requests/"+rid+q, nil, f.cookie, f.csrf), 200)
}
func TestPictureMotionV5FixedProjectionAndAttemptPublication(t *testing.T) {
	f, snap, p := motionPlanHTTPFixture(t)
	ctx := context.Background()
	// Rehashed metadata substitutions cannot be smuggled past fixed snapshot CAS.
	for _, which := range []string{"source-sha", "usage-gain", "track", "missing-usage"} {
		t.Run(which, func(t *testing.T) {
			b, _ := json.Marshal(p)
			var bad domain.RenderPlanV5
			_ = json.Unmarshal(b, &bad)
			switch which {
			case "source-sha":
				bad.Sources[0].SHA256 = strings.Repeat("f", 64)
			case "usage-gain":
				bad.Usages[0].GainLinear = .25
			case "track":
				bad.Tracks[0].Revision++
			case "missing-usage":
				bad.Usages = []domain.RenderUsage{}
			}
			bad.PlanDigest = domain.RenderPlanDigestV5(bad)
			if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, domain.ID(), snap, bad, motionIdentity(bad)); e == nil {
				t.Fatal("forged projection admitted")
			}
		})
	}
	id, first, second := domain.ID(), domain.ID(), domain.ID()
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, p, motionIdentity(p)); e != nil {
		t.Fatal(e)
	}
	for _, attempt := range []string{first, second} {
		if ok, e := f.store.ClaimRenderAttemptV5(ctx, id, attempt); e != nil || !ok {
			t.Fatal(e)
		}
	}
	if e := f.store.FinalizeRenderAttemptV5(ctx, id, first, "failed", "late failure"); e != nil {
		t.Fatal(e)
	}
	if active, e := f.store.RenderAttemptActiveV5(ctx, id, second); e != nil || !active {
		t.Fatal("late failure replaced retry", e)
	}
	file := filepath.Join(t.TempDir(), "motion.mp4")
	report, e := media.RenderFromPlanV5(ctx, p, f.api.Media.Resolver(f.actor), file, f.api.Media.Compiler)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(report)
	if e = data.ValidateRenderReportV5(p, raw, report.Output.SHA256, report.Output.Size); e != nil {
		t.Fatal("real report rejected", e)
	}
	proof := data.RenderPublicationV5{ExportID: id, AttemptID: second, Plan: p, Report: raw, SHA256: report.Output.SHA256, Size: report.Output.Size}
	register := func(ctx context.Context) (domain.Asset, error) {
		r, e := os.Open(file)
		if e != nil {
			return domain.Asset{}, e
		}
		defer r.Close()
		a, _, e := f.api.Assets.RegisterOperationInBranch(ctx, f.actor, f.project.ID, f.project.BranchID, "", "media-export:"+id, "图片运动成品.mp4", "video/mp4", r)
		return a, e
	}
	stateBefore := programHTTPState(t, f)
	stale := proof
	stale.AttemptID = first
	if _, e = register(data.WithRenderPublicationV5(ctx, stale)); e == nil {
		t.Fatal("stale attempt published")
	}
	old := data.RenderPublication{ExportID: id, AttemptID: second, PlanDigest: p.PlanDigest, SHA256: proof.SHA256, Size: proof.Size, Report: raw}
	if _, e = register(data.WithRenderPublication(ctx, old)); e == nil {
		t.Fatal("legacy capability published V5")
	}
	if domain.RenderDigest(stateBefore) != domain.RenderDigest(programHTTPState(t, f)) {
		t.Fatal("failed publication wrote domain data")
	}
	asset, e := register(data.WithRenderPublicationV5(ctx, proof))
	if e != nil {
		t.Fatal("valid publication", e)
	}
	receipt, e := f.store.RenderReceiptV5(ctx, f.actor, f.project.ID, id)
	if e != nil || receipt["status"] != "succeeded" || receipt["assetId"] != asset.ID {
		t.Fatal(receipt, e)
	}
	downloaded := request(f.api, "GET", domain.String(receipt, "url"), nil, f.cookie, "")
	bytesOnDisk, _ := os.ReadFile(file)
	if downloaded.Code != 200 || !bytes.Equal(downloaded.Body.Bytes(), bytesOnDisk) {
		t.Fatal("same origin download mismatch")
	}
	if e = f.store.FinalizeRenderAttemptV5(ctx, id, second, "cancelled", "late cancel"); e != nil {
		t.Fatal(e)
	}
	r, e := f.store.CancelRenderV5(ctx, f.actor, f.project.ID, id, data.RenderCancelRequestV5{ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, ExpectedPlanDigest: p.PlanDigest})
	if e != nil || r["status"] != "succeeded" {
		t.Fatal("terminal result overwritten", e, r)
	}
}

func TestPictureMotionV5ConcurrentAdmissionCancelWinsPublication(t *testing.T) {
	f, snap, p := motionPlanHTTPFixture(t)
	ctx := context.Background()
	id := domain.ID()
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, p, motionIdentity(p))
			errors <- e
		}()
	}
	wg.Wait()
	close(errors)
	for e := range errors {
		if e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM media_exports WHERE id=$1`, id).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	alias := strings.ToUpper(id)
	if alias == id {
		alias = "{" + id + "}"
	}
	if _, e := f.store.FindRenderRequestV5(ctx, f.actor, f.project.ID, alias, motionIdentity(p)); e == nil {
		t.Fatal("noncanonical alias accepted")
	}
	attempt := domain.ID()
	if ok, e := f.store.ClaimRenderAttemptV5(ctx, id, attempt); e != nil || !ok {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "cancelled.mp4")
	report, e := media.RenderFromPlanV5(ctx, p, f.api.Media.Resolver(f.actor), file, f.api.Media.Compiler)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(report)
	cancel := data.RenderCancelRequestV5{ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, ExpectedPlanDigest: p.PlanDigest}
	if r, e := f.store.CancelRenderV5(ctx, f.actor, f.project.ID, id, cancel); e != nil || r["status"] != "cancelled" {
		t.Fatal(r, e)
	}
	before := programHTTPState(t, f)
	proof := data.RenderPublicationV5{ExportID: id, AttemptID: attempt, Plan: p, Report: raw, SHA256: report.Output.SHA256, Size: report.Output.Size}
	r, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if _, _, e = f.api.Assets.RegisterOperationInBranch(data.WithRenderPublicationV5(ctx, proof), f.actor, f.project.ID, f.project.BranchID, "", "media-export:"+id, "取消竞争.mp4", "video/mp4", r); e == nil {
		t.Fatal("cancelled attempt published")
	}
	if e = f.store.FinalizeRenderAttemptV5(ctx, id, attempt, "failed", "late failure"); e != nil {
		t.Fatal(e)
	}
	after, e := f.store.RenderReceiptV5(ctx, f.actor, f.project.ID, id)
	if e != nil || after["status"] != "cancelled" || after["report"] != nil {
		t.Fatal(after, e)
	}
	if domain.RenderDigest(before) != domain.RenderDigest(programHTTPState(t, f)) {
		t.Fatal("late publication wrote assets or commands")
	}
	// A fresh viewer can read its own accepted receipt; revocation cannot.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := f.actor
	viewer.Role = "viewer"
	if _, e = f.store.RenderReceiptV5(ctx, viewer, f.project.ID, id); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.CancelRenderV5(ctx, viewer, f.project.ID, id, cancel); e == nil {
		t.Fatal("viewer cancelled")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.RenderReceiptV5(ctx, viewer, f.project.ID, id); e == nil {
		t.Fatal("revoked receipt")
	}
}

func TestPictureMotionV5AnimaticClaimWithRealPlaceholder(t *testing.T) {
	f, snap, _ := motionPlanHTTPFixture(t)
	ctx := context.Background()
	clip := snap.Clips[0]
	usage := domain.ID()
	c := httpDetachCommand(t, f, clip)
	c.Type = "clip.upsert"
	c.Scope.UsageIDs = []string{usage}
	c.ExpectedRevisions = map[string]int64{usage: 0}
	c.Payload, _ = json.Marshal(domain.Row{"id": usage, "entityId": clip["entityId"], "kind": "placeholder", "trackId": clip["trackId"], "startTick": 1000, "sourceInTick": 0, "durationTick": 1000, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1})
	base := "/api/v1/projects/" + f.project.ID
	asRow(t, request(f.api, "POST", base+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	asRow(t, request(f.api, "GET", base+"/render-plan/v5?branchId="+f.project.BranchID+"&mode=final&width=160&height=160", nil, f.cookie, ""), 422)
	snap, p, e := f.api.Media.CompileV5(ctx, f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "animatic", Width: 160, Height: 160})
	if e != nil {
		t.Fatal(e)
	}
	id, attempt := domain.ID(), domain.ID()
	if _, e = f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, p, motionIdentity(p)); e != nil {
		t.Fatal(e)
	}
	if ok, e := f.store.ClaimRenderAttemptV5(ctx, id, attempt); e != nil || !ok {
		t.Fatal("animatic not claimed", e)
	}
	file := filepath.Join(t.TempDir(), "animatic.mp4")
	report, e := media.RenderFromPlanV5(ctx, p, f.api.Media.Resolver(f.actor), file, f.api.Media.Compiler)
	if e != nil {
		t.Fatal(e)
	}
	if report.PlaceholderCount != 1 || report.Frames != 50 {
		t.Fatal(report.PlaceholderCount, report.Frames)
	}
	raw, _ := json.Marshal(report)
	proof := data.RenderPublicationV5{ExportID: id, AttemptID: attempt, Plan: p, Report: raw, SHA256: report.Output.SHA256, Size: report.Output.Size}
	r, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if _, _, e = f.api.Assets.RegisterOperationInBranch(data.WithRenderPublicationV5(ctx, proof), f.actor, f.project.ID, f.project.BranchID, "", "media-export:"+id, "图片运动分镜.mp4", "video/mp4", r); e != nil {
		t.Fatal("animatic publication", e)
	}
}
