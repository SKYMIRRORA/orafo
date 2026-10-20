package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
)

func TestRenderCaptionStyleProjectionStrictSemanticEquality(t *testing.T) {
	style := domain.DefaultCaptionStyle()
	style.FontSizeBP = 537
	row := domain.DecodeRow(style)
	if domain.RenderDigest(row) == domain.RenderDigest(style) {
		t.Fatal("fixture must reproduce map/struct JSON order difference")
	}
	if !renderCaptionStyleMatches(row, &style) || !renderCaptionStyleMatches(style, &style) {
		t.Fatal("equivalent complete style rejected")
	}
	fallback := domain.DefaultCaptionStyle()
	if !renderCaptionStyleMatches(nil, &fallback) || renderCaptionStyleMatches(nil, &style) || renderCaptionStyleMatches(row, nil) {
		t.Fatal("default or missing plan style not checked exactly")
	}
	for _, name := range []string{"changed", "missing", "unknown", "null-field", "fractional", "invalid"} {
		t.Run(name, func(t *testing.T) {
			bad := domain.DecodeRow(style)
			switch name {
			case "changed":
				bad["fontSizeBP"] = 538
			case "missing":
				delete(bad, "fill")
			case "unknown":
				bad["extra"] = true
			case "null-field":
				bad["fill"] = nil
			case "fractional":
				bad["fontSizeBP"] = 537.5
			case "invalid":
				bad["fontId"] = "unfixed-font"
			}
			if renderCaptionStyleMatches(bad, &style) {
				t.Fatal("invalid or different source style accepted")
			}
		})
	}
}

func TestGraphicV6ActualSavedCaptionProjectionRegression(t *testing.T) {
	root := os.Getenv("ORAFO_REAL_GRAPHIC_REGRESSION_FIXTURE")
	if root == "" {
		t.Skip("requires preserved real UI save snapshot and unchanged rejected render plan")
	}
	load := func(name string, target any) {
		b, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(b, target); e != nil {
			t.Fatal(e)
		}
	}
	var snap domain.Snapshot
	var response domain.RenderPlanResponseV6
	load("snapshot.json", &snap)
	load("plan.json", &response)
	p := response.Plan
	if len(snap.Captions) != 3 || len(p.Graphics) != 1 {
		t.Fatal("real regression fixture differs")
	}
	if e := domain.ValidateRenderPlanIdentityV6(p); e != nil {
		t.Fatal(e)
	}
	if e := domain.ValidateRenderSnapshotV6(snap, p); e != nil {
		t.Fatal(e)
	}
	if e := validateRenderSourceProjectionV6(snap, p); e != nil {
		t.Fatal("actual unchanged caption style rejected", e)
	}
	opt := StoredRenderOptionsV6{Kind: RenderKindV6, SchemaVersion: 6, Mode: p.Output.Mode, Width: p.Output.Width, Height: p.Output.Height, RequestIdentity: RenderRequestIdentity{BranchID: p.Scope.BranchID, ExpectedPlanDigest: p.PlanDigest, Mode: p.Output.Mode, Width: p.Output.Width, Height: p.Output.Height}, RenderPlan: p}
	if e := validateStoredRenderV6(snap, opt); e != nil {
		t.Fatal("unchanged actual final request rejected", e)
	}
	// Keep the accepted digest fixed. A real style change must still fail.
	changed := domain.DecodeRow(snap.Captions[0]["style"])
	changed["fontSizeBP"] = 600
	snap.Captions[0]["style"] = changed
	if validateRenderSourceProjectionV6(snap, p) == nil {
		t.Fatal("modified source subtitle style accepted")
	}
}
