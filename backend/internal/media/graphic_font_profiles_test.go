package media

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphicFontProfilesOldV6ReplayAfterNewDefaultAndNewV6Selection(t *testing.T) {
	if os.Getenv("ORAFO_GRAPHIC_RENDERER_DIR") == "" || os.Getenv("ORAFO_GRAPHIC_RENDERER_V2_DIR") == "" {
		t.Skip("both fixed Canvas runtimes required")
	}
	root := t.TempDir()
	if dir := os.Getenv("ORAFO_GRAPHIC_V6_EVIDENCE"); dir != "" {
		root = filepath.Join(dir, t.Name())
		if e := os.Mkdir(root, 0700); e != nil {
			t.Fatal(e)
		}
	}
	snap, resolve, c := graphicV6Fixture(t, root)
	// This explicit synthetic media fixture exercises original compiler and
	// export routing. The separate Node proof uses Root's actual saved Design.
	for i := range snap.Clips {
		if snap.Clips[i]["kind"] == "graphic" {
			var g domain.GraphicClipV1
			b, _ := json.Marshal(snap.Clips[i]["graphic"])
			if e := json.Unmarshal(b, &g); e != nil {
				t.Fatal(e)
			}
			weight := 600
			g.Design.Document.Elements[1].FontWeight = &weight
			g.Design.DocumentDigest = domain.RenderDigest(g.Design.Document)
			snap.Clips[i]["graphic"] = g
			for j := range snap.Entities {
				if snap.Entities[j]["id"] == g.Design.EntityID {
					snap.Entities[j]["properties"] = g.Design.Document
				}
			}
		}
	}
	ctx := context.Background()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	t.Setenv("ORAFO_GRAPHIC_RENDERER_DEFAULT_VERSION", "v1")
	old, e := c.CompileV6(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	oldJSON, _ := json.Marshal(old)
	if old.ExecutionProfile.GraphicCanvas.RendererVersion != "orafo-graphic-canvas-v1" {
		t.Fatal("old compile selected new renderer")
	}
	oldFile := filepath.Join(root, "old-before-default-change.mp4")
	before, e := RenderFromPlanV6(ctx, old, resolve, oldFile, c)
	if e != nil {
		t.Fatal(e)
	}
	beforeSHA, beforeSize, e := objectstore.HashFile(oldFile)
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("ORAFO_GRAPHIC_RENDERER_DEFAULT_VERSION", "v2")
	next, e := c.CompileV6(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if next.ExecutionProfile.GraphicCanvas.RendererVersion != "orafo-graphic-canvas-v2" || next.ExecutionProfile.GraphicCanvas.Digest == old.ExecutionProfile.GraphicCanvas.Digest || next.Graphics[0].Raster.SHA256 == old.Graphics[0].Raster.SHA256 {
		t.Fatal("new compile did not use the fixed bold renderer")
	}
	if e = validatePlanV6ForExecution(ctx, old, c); e != nil {
		t.Fatal("old accepted profile cannot replay under new default", e)
	}
	replayFile := filepath.Join(root, "old-replay-with-new-default.mp4")
	replay, e := RenderFromPlanV6(ctx, old, resolve, replayFile, c)
	if e != nil {
		t.Fatal(e)
	}
	replaySHA, replaySize, e := objectstore.HashFile(replayFile)
	if e != nil || beforeSHA != replaySHA || beforeSize != replaySize {
		t.Fatal("old output bytes changed", e, beforeSHA, replaySHA)
	}
	if domain.RenderDigest(before.Toolchain) != domain.RenderDigest(replay.Toolchain) || replay.Toolchain.GraphicCanvas.RendererVersion != "orafo-graphic-canvas-v1" {
		t.Fatal("old output was relabelled with new profile")
	}
	afterJSON, _ := json.Marshal(old)
	if !bytes.Equal(oldJSON, afterJSON) {
		t.Fatal("old accepted plan was mutated")
	}
	newFile := filepath.Join(root, "new-v2.mp4")
	if _, e = RenderFromPlanV6(ctx, next, resolve, newFile, c); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"unknown-version", "changed-digest"} {
		bad := next
		bad.ExecutionProfile.GraphicCanvas = next.ExecutionProfile.GraphicCanvas
		if kind == "unknown-version" {
			bad.ExecutionProfile.GraphicCanvas.RendererVersion = "orafo-graphic-canvas-v3"
		} else {
			bad.ExecutionProfile.GraphicCanvas.Digest = strings.Repeat("f", 64)
		}
		bad.ExecutionProfile.Digest = domain.RenderProfileDigestV6(bad.ExecutionProfile)
		bad.PlanDigest = domain.RenderPlanDigestV6(bad)
		if e = validatePlanV6ForExecution(ctx, bad, c); e == nil {
			t.Fatal("unknown or changed accepted profile allowed", kind)
		}
	}
	t.Setenv("ORAFO_GRAPHIC_RENDERER_V2_PROFILE_DIGEST", strings.Repeat("0", 64))
	if _, e = c.ProfileV6(ctx); e == nil {
		t.Fatal("changed deployed v2 digest accepted")
	}
	if e = validatePlanV6ForExecution(ctx, old, c); e != nil {
		t.Fatal("unavailable v2 poisoned old fixed profile", e)
	}
	t.Setenv("ORAFO_GRAPHIC_RENDERER_DEFAULT_VERSION", "v3")
	if _, e = c.ProfileV6(ctx); e == nil {
		t.Fatal("unknown default silently fell back")
	}
	if e = validatePlanV6ForExecution(ctx, old, c); e != nil {
		t.Fatal("default changed accepted-profile routing", e)
	}
	for name, value := range map[string]any{"old-plan": old, "new-plan": next, "replay-proof": domain.Row{"sameMP4Bytes": true, "sha256": beforeSHA, "bytes": beforeSize, "oldProfile": old.ExecutionProfile.GraphicCanvas, "newProfile": next.ExecutionProfile.GraphicCanvas, "actualRenderer": true, "syntheticFixture": true}} {
		raw, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(root, name+".json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
