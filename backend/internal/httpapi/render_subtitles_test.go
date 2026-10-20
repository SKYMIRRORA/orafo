package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func TestFixedRenderSubtitlesPreserveOriginalSnapshotAndScope(t *testing.T) {
	f := planHTTPFixture(t)
	ctx := context.Background()
	cueIDs := []string{"00000000-0000-4000-8000-000000190003", "00000000-0000-4000-8000-000000190002", "00000000-0000-4000-8000-000000190001"}
	for i, text := range []string{"固定丙", "固定乙", "固定甲"} {
		start, end := int64(100), int64(400)
		if i == 0 {
			start, end = 600, 900
		}
		graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "caption.upsert", domain.Row{"id": cueIDs[i], "text": text, "startTick": start, "endTick": end, "timebase": 1000}, map[string]int64{cueIDs[i]: 0}, nil, nil))
	}
	snap, plan, e := f.api.Media.Compile(ctx, f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 160, Height: 160})
	if e != nil {
		t.Fatal(e)
	}
	id, attempt := domain.ID(), domain.ID()
	identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, ExpectedPlanDigest: plan.PlanDigest, Mode: "final", Width: 160, Height: 160}
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, plan, identity); e != nil {
		t.Fatal(e)
	}
	base := "/api/v1/projects/" + f.project.ID + "/render/" + id + "/subtitles?branchId=" + f.project.BranchID + "&expectedPlanDigest=" + plan.PlanDigest
	if w := request(f.api, "GET", base, nil, f.cookie, ""); w.Code < 400 {
		t.Fatal("queued export exposed paired subtitles", w.Code)
	}
	if ok, e := f.store.ClaimRenderAttempt(ctx, id, attempt); e != nil || !ok {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "synthetic-fixed.mp4")
	report, e := media.RenderFromPlan(ctx, plan, f.api.Media.Resolver(f.actor), file, f.api.Media.Compiler)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(report)
	reader, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	proof := data.RenderPublication{ExportID: id, AttemptID: attempt, PlanDigest: plan.PlanDigest, Report: raw, SHA256: report.Output.SHA256, Size: report.Output.Size}
	_, _, e = f.api.Assets.RegisterOperationInBranch(data.WithRenderPublication(ctx, proof), f.actor, f.project.ID, f.project.BranchID, "", "media-export:"+id, "synthetic-fixed.mp4", "video/mp4", reader)
	reader.Close()
	if e != nil {
		t.Fatal(e)
	}
	// Mutate current caption without changing cue count; paired output must keep
	// both old text and timing, rather than merely passing a count-only check.
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "caption.upsert", domain.Row{"id": cueIDs[2], "text": "新版本正文", "startTick": 400, "endTick": 800, "timebase": 1000}, map[string]int64{cueIDs[2]: 1}, nil, nil))
	w := request(f.api, "GET", base, nil, f.cookie, "")
	want := "1\n00:00:00,100 --> 00:00:00,400\n固定甲\n\n2\n00:00:00,100 --> 00:00:00,400\n固定乙\n\n3\n00:00:00,600 --> 00:00:00,900\n固定丙\n\n"
	if w.Code != 200 || w.Body.String() != want || w.Header().Get("X-Render-Plan-Digest") != plan.PlanDigest || w.Header().Get("X-Subtitle-Cue-Count") != "3" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("fixed subtitle mismatch", w.Code, w.Body.String())
	}
	if w := request(f.api, "GET", strings.Replace(base, plan.PlanDigest, strings.Repeat("f", 64), 1), nil, f.cookie, ""); w.Code != 409 {
		t.Fatal("wrong digest", w.Code)
	}
	if w := request(f.api, "GET", base+"&branchId="+f.project.BranchID, nil, f.cookie, ""); w.Code != 400 {
		t.Fatal("duplicate query", w.Code)
	}
	other := f.actor
	other.UserID = domain.ID()
	if _, e = f.store.FixedRenderSubtitleSnapshot(ctx, other, f.project.ID, id, f.project.BranchID, plan.PlanDigest); e == nil {
		t.Fatal("different actor read fixed captions")
	}
	if _, e = f.store.FixedRenderSubtitleSnapshot(ctx, f.actor, f.project.ID, id, domain.ID(), plan.PlanDigest); e == nil {
		t.Fatal("different branch read fixed captions")
	}
}

func TestLegacyRenderDeliveryOpenAPI(t *testing.T) {
	paths := OpenAPI()["paths"].(domain.Row)
	for path, method := range map[string]string{"/projects/{projectID}/render-legacy/{exportID}/cancel": "post", "/projects/{projectID}/render/{exportID}/subtitles": "get"} {
		operation := domain.DecodeRow(domain.DecodeRow(paths[path])[method])
		if operation["responses"] == nil {
			t.Fatal("missing delivery contract", path)
		}
	}
}
