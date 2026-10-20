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

func TestLegacyRenderCancelPublicationOrderingAndTerminalPreservation(t *testing.T) {
	f := planHTTPFixture(t)
	ctx := context.Background()
	snap, plan, e := f.api.Media.Compile(ctx, f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 160, Height: 160})
	if e != nil {
		t.Fatal(e)
	}
	identity := data.RenderRequestIdentity{BranchID: plan.Scope.BranchID, Mode: "final", Width: 160, Height: 160, ExpectedPlanDigest: plan.PlanDigest}
	id, attempt := domain.ID(), domain.ID()
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, plan, identity); e != nil {
		t.Fatal(e)
	}
	if ok, err := f.store.ClaimRenderAttempt(ctx, id, attempt); err != nil || !ok {
		t.Fatal("claim", ok, err)
	}
	file := filepath.Join(t.TempDir(), "synthetic-output.mp4")
	report, e := media.RenderFromPlan(ctx, plan, f.api.Media.Resolver(f.actor), file, f.api.Media.Compiler)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(report)
	base := "/api/v1/projects/" + f.project.ID + "/render-legacy/"
	body := data.RenderCancelRequest{SchemaVersion: 2, ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, ExpectedPlanDigest: plan.PlanDigest}
	wrong := body
	wrong.ExpectedPlanDigest = strings.Repeat("f", 64)
	asRow(t, request(f.api, "POST", base+id+"/cancel", wrong, f.cookie, f.csrf), 409)
	wrong = body
	wrong.SchemaVersion = 4
	asRow(t, request(f.api, "POST", base+id+"/cancel", wrong, f.cookie, f.csrf), 409)
	before := programHTTPState(t, f)
	for range 2 {
		result := asRow(t, request(f.api, "POST", base+id+"/cancel", body, f.cookie, f.csrf), 200)
		if result["status"] != "cancelled" {
			t.Fatal("cancel not durable", result)
		}
	}
	if ok, e := f.store.ClaimRenderAttempt(ctx, id, domain.ID()); e != nil || ok {
		t.Fatal("cancelled export reclaimed", e)
	}
	activities := media.Activities{Store: f.store}
	if e = activities.FinalizeFailure(ctx, id, "failed", "late old worker"); e != nil {
		t.Fatal(e)
	}
	var state, message string
	if e = f.store.Pool.QueryRow(ctx, `SELECT state,error FROM media_exports WHERE id=$1`, id).Scan(&state, &message); e != nil || state != "cancelled" || message != "" {
		t.Fatal("late failure changed terminal cancellation", state, message, e)
	}
	register := func(id, attempt string) (domain.Asset, error) {
		reader, e := os.Open(file)
		if e != nil {
			return domain.Asset{}, e
		}
		defer reader.Close()
		proof := data.RenderPublication{ExportID: id, AttemptID: attempt, PlanDigest: plan.PlanDigest, SHA256: report.Output.SHA256, Size: report.Output.Size, Report: raw}
		asset, _, e := f.api.Assets.RegisterOperationInBranch(data.WithRenderPublication(ctx, proof), f.actor, f.project.ID, f.project.BranchID, "", "media-export:"+id, "synthetic-output.mp4", "video/mp4", reader)
		return asset, e
	}
	if _, e = register(id, attempt); e == nil {
		t.Fatal("cancelled export published output")
	}
	if domain.RenderDigest(before) != domain.RenderDigest(programHTTPState(t, f)) {
		t.Fatal("cancel or rejected publication changed project data")
	}
	// The opposite linearization order: completed publication stays successful.
	second, secondAttempt := domain.ID(), domain.ID()
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, second, snap, plan, identity); e != nil {
		t.Fatal(e)
	}
	if ok, e := f.store.ClaimRenderAttempt(ctx, second, secondAttempt); e != nil || !ok {
		t.Fatal(e)
	}
	asset, e := register(second, secondAttempt)
	if e != nil {
		t.Fatal(e)
	}
	result := asRow(t, request(f.api, "POST", base+second+"/cancel", body, f.cookie, f.csrf), 200)
	if result["status"] != "succeeded" {
		t.Fatal("late cancellation erased successful file", result, asset.ID)
	}
	if e = activities.FinalizeFailure(ctx, second, "failed", "late old failure"); e != nil {
		t.Fatal(e)
	}
	if e = f.store.Pool.QueryRow(ctx, `SELECT state FROM media_exports WHERE id=$1`, second).Scan(&state); e != nil || state != "succeeded" {
		t.Fatal(state, e)
	}
}
