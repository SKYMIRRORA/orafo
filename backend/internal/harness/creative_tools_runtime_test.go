package harness

import (
	"context"
	"encoding/base64"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// The local provider is deliberately a protocol fixture. This verifies that the
// new project workflow reaches the original adapter, original Run and real
// immutable asset sink; it does not assess commercial image quality.
func TestCreativeToolsImagesOriginalRuntimeWireCandidateAndRecovery(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	for _, profile := range []string{"chibi-maker", "image-to-anime"} {
		t.Run(profile, func(t *testing.T) {
			tool := domain.CreativeToolRequest{OperationID: domain.ID(), Profile: profile, Subject: "绿色围巾邮差", Prompt: "保留衣着与姿态", Ratio: "1:1"}
			if profile == "image-to-anime" {
				tool.SourceProjectID, tool.SourceBranchID, tool.SourceEntityID, tool.ReferenceAssetID = f.project.ID, f.project.BranchID, v.x.robot, v.x.assets[0]
			}
			receipt, e := f.s.PrepareCreativeTool(ctx, f.p, tool)
			if e != nil {
				t.Fatal(e)
			}
			in := CreateRunRequest{ID: domain.ID(), SessionID: domain.ID(), ProjectID: receipt.ProjectID, BranchID: receipt.BranchID, TargetObjectID: receipt.TargetEntityID, Goal: receipt.GenerationPrompt, Modality: "image", Mode: "delegate", Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1, MaxDurationSeconds: 600}, ImageCapabilityID: imageGenerateCapability}
			if profile == "image-to-anime" {
				in.ImageCapabilityID = gateway.SeedreamReferenceCapability
				in.ReferenceAssetIDs = []string{tool.ReferenceAssetID}
			}
			run := f.start(t, in)
			for i := 0; i < 2; i++ {
				step, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
				if e != nil || step.Outcome != "completed" {
					t.Fatal(step, e)
				}
			}
			var count, selected int
			var asset, recordedRun string
			if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected),min(asset_id::text),min(provenance->>'runId') FROM takes WHERE entity_id=$1`, receipt.TargetEntityID).Scan(&count, &selected, &asset, &recordedRun); e != nil {
				t.Fatal(e)
			}
			if count != 1 || selected != 0 || !domain.ValidID(asset) || recordedRun != run.ID {
				t.Fatal("not exactly one original unadopted candidate", count, selected, asset, recordedRun)
			}
			if replay := f.send(in); replay.Code != 202 {
				t.Fatal("original run replay", replay.Code, replay.Body.String())
			}
			original, e := f.s.CreativeToolReceipt(ctx, f.p, tool.OperationID)
			if e != nil || original.ProjectID != receipt.ProjectID || original.TargetEntityID != receipt.TargetEntityID {
				t.Fatal(original, e)
			}
			if profile == "image-to-anime" {
				if len(v.bodies) != 1 {
					t.Fatal("reference request dispatched more than once", len(v.bodies))
				}
				refs, ok := v.bodies[0]["image"].([]any)
				raw, e := f.a.LoadAsset(ctx, run.Scope, tool.ReferenceAssetID)
				if e != nil || !ok || len(refs) != 1 || refs[0] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw) {
					t.Fatal("original authorized bytes did not reach adapter", e)
				}
			} else if v.ordinary != 1 {
				t.Fatal("ordinary image dispatched more than once", v.ordinary)
			}
		})
	}
	if v.ordinary != 1 || len(v.bodies) != 1 {
		t.Fatal("provider count", v.ordinary, len(v.bodies))
	}
}

func TestCreativeToolsReferenceWithdrawnAfterAdmissionBlocksOriginalRun(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	receipt, e := f.s.PrepareCreativeTool(ctx, f.p, domain.CreativeToolRequest{OperationID: domain.ID(), Profile: "image-to-anime", SourceProjectID: f.project.ID, SourceBranchID: f.project.BranchID, SourceEntityID: v.x.robot, ReferenceAssetID: v.x.assets[0], Ratio: "1:1"})
	if e != nil {
		t.Fatal(e)
	}
	in := CreateRunRequest{ID: domain.ID(), SessionID: domain.ID(), ProjectID: receipt.ProjectID, BranchID: receipt.BranchID, TargetObjectID: receipt.TargetEntityID, Goal: receipt.GenerationPrompt, Modality: "image", Mode: "delegate", Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1, MaxDurationSeconds: 600}, ImageCapabilityID: gateway.SeedreamReferenceCapability, ReferenceAssetIDs: []string{v.x.assets[0]}}
	run := f.start(t, in)
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by) VALUES($1,$2,true,1,$3)`, v.x.assets[0], f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		step, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if e != nil || step.Outcome != "requires_input" {
			t.Fatal("withdrawn original was used", step, e)
		}
	}
	var attempts, runs int
	if e := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM runtime_runs WHERE id=$1)`, run.ID).Scan(&attempts, &runs); e != nil || attempts != 0 || runs != 1 || v.ordinary != 0 || len(v.bodies) != 0 {
		t.Fatal("withdrawal dispatched or replaced original", attempts, runs, v.ordinary, len(v.bodies), e)
	}
	if current, e := f.a.Repo.Get(ctx, run.ID); e != nil || current.ID != run.ID {
		t.Fatal("original run lost", current, e)
	}
	rejected := in
	rejected.ID = domain.ID()
	if response := f.send(rejected); response.Code < 400 {
		t.Fatal("withdrawn source admitted", response.Code, response.Body.String())
	}
	if v.ordinary != 0 || len(v.bodies) != 0 {
		t.Fatal("admission sent provider request")
	}
}
