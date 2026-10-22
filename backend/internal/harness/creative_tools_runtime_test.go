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
