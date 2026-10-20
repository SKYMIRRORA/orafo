package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"image/color"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestFilmImageApprovalExactIdentityAndLastDecision(t *testing.T) {
	image := filmReviewedImageV1{TakeID: "take", AssetID: "asset", SHA256: "bytes", SourceDigest: "source"}
	approved := domain.Row{"schemaVersion": 1, "takeId": "take", "assetId": "asset", "sha256": "bytes", "sourceDigest": "source", "decision": "approved"}
	if !filmImageApproved([]domain.Row{approved}, image) {
		t.Fatal("exact approval rejected")
	}
	for _, field := range []string{"takeId", "assetId", "sha256", "sourceDigest", "schemaVersion", "decision"} {
		t.Run(field, func(t *testing.T) {
			copy := domain.Row{}
			for k, v := range approved {
				copy[k] = v
			}
			copy[field] = "wrong"
			if filmImageApproved([]domain.Row{copy}, image) {
				t.Fatal("approval identity bypass", field)
			}
		})
	}
	rejected := domain.Row{}
	for k, v := range approved {
		rejected[k] = v
	}
	rejected["decision"] = "rejected"
	if filmImageApproved([]domain.Row{approved, rejected}, image) {
		t.Fatal("old approval bypassed last rejection")
	}
}

func TestFilmImageReviewHTTPAdmissionAndRevocationFence(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	x := newFilmRuntimeFixture(t)
	f := x.f
	ctx := context.Background()
	*f.a.Gateway = *seedreamLoopbackGateway(f.server)
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.server.URL, Model: "image-01", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	var take string
	var originalProps, originalProof []byte
	if err := f.s.Pool.QueryRow(ctx, `SELECT t.id::text,e.properties,t.provenance FROM takes t JOIN creative_entities e ON e.id=t.entity_id WHERE e.id=$1 AND t.selected`, x.robot).Scan(&take, &originalProps, &originalProof); err != nil {
		t.Fatal(err)
	}
	var props domain.Row
	_ = json.Unmarshal(originalProps, &props)
	for _, tc := range []struct {
		name   string
		mutate func()
	}{
		{"missing-review", func() {
			var current domain.Row
			_ = json.Unmarshal(originalProps, &current)
			current["filmImageReviews"] = []domain.Row{}
			x.command(t, "entity.update", domain.Row{"id": x.robot, "properties": current}, map[string]int64{x.robot: x.revision(t, "creative_entities", x.robot)})
		}},
		{"explicit-rejected", func() { x.reviewTake(t, x.robot, take, "rejected") }},
		{"legacy-review-sha-corruption", func() {
			reviews := filmRows(props["filmImageReviews"])
			reviews[0]["sha256"] = strings.Repeat("0", 64)
			if _, err := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=jsonb_set(properties,'{filmImageReviews}',$2::jsonb),revision=revision+1 WHERE id=$1`, x.robot, marshal(reviews)); err != nil {
				t.Fatal(err)
			}
		}},
		{"legacy-v1-proof", func() {
			if _, err := f.s.Pool.Exec(ctx, `UPDATE takes SET provenance=provenance-'filmProjectionVersion' WHERE id=$1`, take); err != nil {
				t.Fatal(err)
			}
		}},
		{"string-projection-version", func() {
			if _, err := f.s.Pool.Exec(ctx, `UPDATE takes SET provenance=jsonb_set(provenance,'{filmProjectionVersion}','"2"'::jsonb) WHERE id=$1`, take); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Isolated schema fixture restoration, never a product API bypass.
			if _, err := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2,revision=revision+1 WHERE id=$1`, x.robot, originalProps); err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.Pool.Exec(ctx, `UPDATE takes SET provenance=$2 WHERE id=$1`, take, originalProof); err != nil {
				t.Fatal(err)
			}
			tc.mutate()
			req := x.request()
			response := f.send(req)
			if response.Code == 202 || !strings.Contains(response.Body.String(), "FILM_CONTINUITY_INVALID") {
				t.Fatalf("unreviewed reference admitted: %d %s", response.Code, response.Body.String())
			}
			var n int
			if err := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, req.ID).Scan(&n); err != nil || n != 0 || f.calls.Load() != 0 {
				t.Fatalf("negative reached run/provider: %d %d %v", n, f.calls.Load(), err)
			}
		})
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2,revision=revision+1 WHERE id=$1`, x.robot, originalProps); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Pool.Exec(ctx, `UPDATE takes SET provenance=$2 WHERE id=$1`, take, originalProof); err != nil {
		t.Fatal(err)
	}
	run := f.start(t, x.request())
	x.reviewTake(t, x.robot, take, "rejected")
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "blocked" || !strings.Contains(step.Reason, "FILM_CONTINUITY_INVALID") {
		t.Fatalf("revoked review dispatched: %+v %v", step, err)
	}
	var n int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&n); err != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatalf("revocation committed effect: %d %d %v", n, f.calls.Load(), err)
	}
}

func TestFilmVideoRequiresReviewedFrameAndCurrentActualSubjectSHA(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	x := newFilmRuntimeFixture(t)
	f := x.f
	ctx := context.Background()
	*f.a.Gateway = *seedreamLoopbackGateway(f.server)
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.server.URL, Model: "image-01", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Video = gateway.Channel{Endpoint: f.server.URL, Model: "MiniMax-H3", APIKey: "offline-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	subjects := []filmContinuityEntity{}
	var images []filmReviewedImageV1
	for _, id := range []string{x.robot, x.girl, x.scene} {
		var kind, title string
		var raw, proof []byte
		var image filmReviewedImageV1
		if err := f.s.Pool.QueryRow(ctx, `SELECT e.type,e.title,e.properties,t.id::text,t.asset_id::text,a.sha256,t.provenance FROM creative_entities e JOIN takes t ON t.entity_id=e.id AND t.selected JOIN assets a ON a.id=t.asset_id WHERE e.id=$1`, id).Scan(&kind, &title, &raw, &image.TakeID, &image.AssetID, &image.SHA256, &proof); err != nil {
			t.Fatal(err)
		}
		var props, p domain.Row
		_ = json.Unmarshal(raw, &props)
		_ = json.Unmarshal(proof, &p)
		image.EntityID = id
		image.SourceDigest = domain.String(p, "filmStageSourceDigest")
		images = append(images, image)
		subjects = append(subjects, filmContinuityEntity{ID: id, Kind: kind, Title: title, Design: domain.DecodeRow(props["filmContinuity"])})
	}
	material, _, _ := filmStageMaterial(filmContinuityEntity{ID: x.shot, Kind: "shot", Title: "点灯第五镜", Design: x.shotDesign}, subjects, "image")
	addFilmReferenceMaterial(material, images)
	_, frame, err := f.assetStore.RegisterOperationInBranchWithProvenance(ctx, f.p, f.project.ID, f.project.BranchID, x.shot, uuid.NewString(), "technical-keyframe.png", "image/png", bytes.NewReader(coloredPNG(t, 512, 512, color.NRGBA{R: 30, B: 80, A: 255})), domain.Row{"filmStageSourceDigest": filmStageDigest(material), "filmProjectionVersion": 2})
	if err != nil {
		t.Fatal(err)
	}
	x.selectTake(t, x.shot, frame.ID)
	bind := uuid.NewString()
	revision := x.revision(t, "creative_entities", x.shot)
	x.command(t, "reference.bind", domain.Row{"id": bind, "spec": domain.ReferenceSpec{SourceEntityID: x.shot, TargetEntityID: x.shot, Name: "本镜首帧", Role: "firstFrame", VersionPolicy: "fixed", TakeID: frame.ID, SourceRevision: revision, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{x.shot: revision})
	video := x.request()
	video.Modality = "video"
	video.ReferenceAssetIDs = nil
	video.Size = ""
	video.Budget.MaxImages = 0
	video.Budget.MaxVideos = 1
	video.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}
	video.ReferenceInputs = []ReferenceInputSelection{{BindingID: bind, ExpectedRevision: 1}}
	video.ExpectedReferenceModel = "MiniMax-H3"
	refresh := func() {
		brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{x.shot}})
		if err != nil {
			t.Fatal(err)
		}
		video.ExpectedBriefDigest = ReferenceBriefDigest(brief)
		video.ID = uuid.NewString()
	}
	refresh()
	response := f.send(video)
	if response.Code == 202 || !strings.Contains(response.Body.String(), "尚未明确过审") {
		t.Fatalf("unreviewed frame admitted: %s", response.Body.String())
	}
	x.reviewTake(t, x.shot, frame.ID, "approved")
	refresh()
	run := f.start(t, video)
	// Same typed design, but different actual adopted identity image bytes.
	_, replacement, err := f.assetStore.RegisterOperationInBranchWithProvenance(ctx, f.p, f.project.ID, f.project.BranchID, x.robot, uuid.NewString(), "new-reviewed-robot.png", "image/png", bytes.NewReader(coloredPNG(t, 64, 64, color.NRGBA{G: 255, A: 255})), domain.Row{"filmStageSourceDigest": images[0].SourceDigest, "filmProjectionVersion": 2})
	if err != nil {
		t.Fatal(err)
	}
	x.selectTake(t, x.robot, replacement.ID)
	x.reviewTake(t, x.robot, replacement.ID, "approved")
	refresh()
	response = f.send(video)
	if response.Code == 202 || !strings.Contains(response.Body.String(), "已过期") {
		t.Fatalf("old frame survived new actual identity source: %s", response.Body.String())
	}
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "blocked" || !strings.Contains(step.Reason, "FILM_CONTINUITY_INVALID") {
		t.Fatalf("actual-source fence missed change: %+v %v", step, err)
	}
	var n int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&n); err != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatalf("stale frame dispatched: %d %d %v", n, f.calls.Load(), err)
	}
}
