package media

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func graphicV6Fixture(t *testing.T, root string) (domain.Snapshot, PlanResolver, *PlanCompiler) {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			im.SetNRGBA(x, y, color.NRGBA{20, 40, 180, 255})
		}
	}
	file := filepath.Join(root, "original-blue.png")
	f, e := os.Create(file)
	if e != nil {
		t.Fatal(e)
	}
	e = png.Encode(f, im)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	sum, size, e := objectstore.HashFile(file)
	if e != nil {
		t.Fatal(e)
	}
	sources := map[string]paritySource{"original": {Name: "original", ID: parityID(980), Entity: parityID(981), Take: parityID(982), Path: file, MIME: "image/png", SHA: sum, Size: size}}
	snap := paritySnapshot(sources, []parityClip{{Source: "original", Start: 0, Duration: 1900, Rate: integerRat(1), Gain: 1}})
	entityID, clipID, trackID := parityID(983), parityID(984), parityID(985)
	title, subtitle, font, white, accent := "包装标题", "独立文字层", "noto-sans-sc-v1", "#ffffff", "#f0dc50"
	size1, size2, spacing := 18.0, 12.0, 1.25
	board := domain.DesignDocumentV1{Width: 320, Height: 180, Background: "transparent", Elements: []domain.DesignLayerV1{{ID: "shape", Type: "rect", X: 10, Y: 15, Width: 80, Height: 40, Opacity: 1, Color: &accent}, {ID: "title", Type: "text", X: 100, Y: 105, Width: 200, Height: 30, Opacity: 1, Text: &title, FontFamily: &font, FontSize: &size1, Color: &white, LineHeight: &spacing}, {ID: "subtitle", Type: "text", X: 100, Y: 140, Width: 200, Height: 25, Opacity: 1, Text: &subtitle, FontFamily: &font, FontSize: &size2, Color: &white, LineHeight: &spacing}}}
	g := domain.GraphicClipV1{Version: 1, MotionModel: domain.GraphicMotionModelV1, Design: domain.GraphicDesignReferenceV1{EntityID: entityID, Revision: 1, DocumentDigest: domain.RenderDigest(board), Document: board}, TitleLayerID: "title", SubtitleLayerID: "subtitle", Timing: domain.GraphicTimingV1{Version: 1, Timebase: 1000, DurationTick: 1700, EntryTick: 400, ExitTick: 300, MinimumHoldTick: 1000}, Anchor: domain.GraphicAnchorV1{Absolute: &domain.GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: 17}}, Resolution: domain.GraphicAnchorResolutionV1{State: "resolved", StartTick: 17}}
	if e = g.Validate(); e != nil {
		t.Fatal(e)
	}
	row := func(id string) domain.Row {
		return domain.Row{"id": id, "workspaceId": snap.Project.WorkspaceID, "projectId": snap.Project.ID, "branchId": snap.Project.BranchID, "revision": int64(1)}
	}
	ent := row(entityID)
	ent["type"], ent["title"], ent["properties"] = "design", "动态包装", board
	snap.Entities = append(snap.Entities, ent)
	track := row(trackID)
	track["timelineId"], track["kind"], track["order"], track["muted"], track["locked"] = snap.Project.TimelineID, "video", int64(99), false, false
	snap.Tracks = append(snap.Tracks, track)
	clip := row(clipID)
	for key, value := range (domain.Row{"timelineId": snap.Project.TimelineID, "entityId": entityID, "takeId": nil, "kind": "graphic", "trackId": trackID, "startTick": int64(17), "durationTick": int64(1700), "sourceInTick": 0, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.RenderRational{Numerator: 1, Denominator: 1}, "volume": 0, "graphic": g}) {
		clip[key] = value
	}
	snap.Clips = append(snap.Clips, clip)
	resolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		if s.AssetID != sources["original"].ID {
			return "", domain.E("source_changed", "test identity mismatch")
		}
		return file, ctx.Err()
	}
	return snap, resolve, NewPlanCompiler()
}

func TestGraphicV6ActualCanvasFadePreviewExportAndLegacyGuard(t *testing.T) {
	if os.Getenv("ORAFO_GRAPHIC_RENDERER_DIR") == "" {
		t.Skip("fixed Graphic Canvas runtime required")
	}
	root := t.TempDir()
	if dir := os.Getenv("ORAFO_GRAPHIC_V6_EVIDENCE"); dir != "" {
		root = filepath.Join(dir, t.Name())
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatal(err)
		}
	}
	snap, resolve, c := graphicV6Fixture(t, root)
	ctx := context.Background()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	p, err := c.CompileV6(ctx, snap, opt, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Graphics) != 1 || len(p.Layers) != 2 || p.Layers[1].Kind != "graphic" || p.Output.FrameCount != 48 {
		t.Fatalf("plan shape %+v", p.Output)
	}
	badSnapshot := snap
	badSnapshot.Clips = append([]domain.Row{}, snap.Clips...)
	badGraphic := domain.Row{}
	for k, v := range badSnapshot.Clips[len(badSnapshot.Clips)-1] {
		badGraphic[k] = v
	}
	badGraphic["playbackRate"] = domain.RenderRational{Numerator: 2, Denominator: 1}
	badSnapshot.Clips[len(badSnapshot.Clips)-1] = badGraphic
	badPlan := p
	badPlan.Scope.SnapshotDigest, err = domain.RenderSnapshotDigest(badSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	badPlan.PlanDigest = domain.RenderPlanDigestV6(badPlan)
	if err = domain.ValidateRenderSnapshotV6(badSnapshot, badPlan); err == nil {
		t.Fatal("V6 snapshot proof silently ignored a graphic playback rate")
	}
	for _, version := range []int{2, 3, 4, 5} {
		var e error
		switch version {
		case 2:
			_, e = c.Compile(ctx, snap, opt, resolve)
		case 3:
			_, e = c.CompileV3(ctx, snap, opt, resolve)
		case 4:
			_, e = c.CompileV4(ctx, snap, opt, resolve)
		case 5:
			_, e = c.CompileV5(ctx, snap, opt, resolve)
		}
		if e == nil {
			t.Fatalf("v%d silently accepted graphic", version)
		}
	}
	final, preview := filepath.Join(root, "final.mp4"), filepath.Join(root, "preview.mp4")
	fr, err := RenderFromPlanV6(ctx, p, resolve, final, c)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := renderPreviewPlanV6(ctx, p, resolve, preview, c)
	if err != nil {
		t.Fatal(err)
	}
	decode := func(file, format string) []byte {
		t.Helper()
		args := []string{"-v", "error", "-threads", "1", "-i", file}
		if format == "rgb24" {
			args = append(args, "-map", "0:v:0", "-pix_fmt", format, "-f", "rawvideo", "-")
		} else {
			args = append(args, "-map", "0:a:0", "-acodec", "pcm_s16le", "-f", "s16le", "-")
		}
		raw, e := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...).Output()
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	rgb := decode(final, "rgb24")
	if len(rgb) != 48*320*180*3 || !bytes.Equal(rgb, decode(preview, "rgb24")) {
		t.Fatal("full actual preview/export video frames differ")
	}
	pcm := decode(final, "s16le")
	if !bytes.Equal(pcm, decode(preview, "s16le")) {
		t.Fatal("full actual preview/export PCM differs")
	}
	// Independent integer-tick oracle at an interior solid-color pixel, before,
	// during and after the non-frame-aligned graphic window. H264 permits a small
	// channel error; alpha time and protected phase boundaries do not move.
	for _, frame := range []int{0, 1, 5, 10, 11, 25, 36, 39, 42, 43, 47} {
		tick := int64(frame*40 - 17)
		alpha := 0.0
		if tick >= 0 && tick < 1700 {
			alpha = 1
			if tick < 400 {
				alpha = float64(tick) / 400
			} else if tick >= 1400 {
				alpha = float64(1700-tick) / 300
			}
		}
		for channel, pair := range [][2]float64{{20, 240}, {40, 220}, {180, 80}} {
			actual := float64(rgb[(frame*320*180+30*320+30)*3+channel])
			want := pair[0]*(1-alpha) + pair[1]*alpha
			if math.Abs(actual-want) > 6 {
				t.Fatalf("frame %d channel %d got %.0f want %.3f", frame, channel, actual, want)
			}
		}
	}
	for name, value := range map[string]any{"plan": p, "final-report": fr, "preview-report": pr} {
		raw, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(root, name+".json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestGraphicV6ActualSameTrackPackagingStaysAboveLaterFootage(t *testing.T) {
	if os.Getenv("ORAFO_GRAPHIC_RENDERER_DIR") == "" {
		t.Skip("fixed Graphic Canvas runtime required")
	}
	for _, tc := range []struct {
		name       string
		mediaStart int64
		sameTrack  bool
	}{
		{"later_footage_same_track", 800, true},
		{"same_start_same_track", 17, true},
		{"explicit_higher_media_track", 800, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if dir := os.Getenv("ORAFO_GRAPHIC_V6_EVIDENCE"); dir != "" {
				root = filepath.Join(dir, t.Name())
				if err := os.MkdirAll(root, 0700); err != nil {
					t.Fatal(err)
				}
			}
			snap, resolve, compiler := graphicV6Fixture(t, root)
			mediaClip, graphicClip := snap.Clips[0], snap.Clips[len(snap.Clips)-1]
			mediaClip["id"] = "ffffffff-ffff-4fff-8fff-ffffffffffff"
			mediaClip["startTick"], mediaClip["durationTick"] = tc.mediaStart, int64(1900)-tc.mediaStart
			if tc.sameTrack {
				graphicClip["trackId"] = mediaClip["trackId"]
			} else {
				for _, track := range snap.Tracks {
					if domain.String(track, "id") == domain.String(mediaClip, "trackId") {
						track["order"] = int64(100)
					}
				}
			}
			ctx := context.Background()
			plan, err := compiler.CompileV6(ctx, snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
			if err != nil {
				t.Fatal(err)
			}
			wantTop := "graphic"
			if !tc.sameTrack {
				wantTop = "media"
			}
			if len(plan.Layers) != 2 || plan.Layers[1].Kind != wantTop {
				t.Fatalf("wrong compositing order: %+v", plan.Layers)
			}
			if err = domain.ValidateRenderPlanIdentityV6(plan); err != nil {
				t.Fatal(err)
			}
			bad := plan
			bad.Layers = []domain.RenderLayerV6{plan.Layers[1], plan.Layers[0]}
			bad.PlanDigest = domain.RenderPlanDigestV6(bad)
			if domain.ValidateRenderPlanIdentityV6(bad) == nil {
				t.Fatal("swapped same-track/explicit-track order was accepted")
			}
			final, preview := filepath.Join(root, "final.mp4"), filepath.Join(root, "preview.mp4")
			if _, err = RenderFromPlanV6(ctx, plan, resolve, final, compiler); err != nil {
				t.Fatal(err)
			}
			if _, err = renderPreviewPlanV6(ctx, plan, resolve, preview, compiler); err != nil {
				t.Fatal(err)
			}
			decode := func(file, kind string) []byte {
				t.Helper()
				args := []string{"-v", "error", "-threads", "1", "-i", file}
				if kind == "video" {
					args = append(args, "-map", "0:v:0", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
				} else {
					args = append(args, "-map", "0:a:0", "-acodec", "pcm_s16le", "-f", "s16le", "-")
				}
				raw, e := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...).Output()
				if e != nil {
					t.Fatal(e)
				}
				return raw
			}
			rgb := decode(final, "video")
			if len(rgb) != 48*320*180*3 || !bytes.Equal(rgb, decode(preview, "video")) || !bytes.Equal(decode(final, "audio"), decode(preview, "audio")) {
				t.Fatal("complete preview/final frame or PCM parity failed")
			}
			want := []int{240, 220, 80}
			if !tc.sameTrack {
				want = []int{20, 40, 180}
			}
			// At 1 second both clips are visible, and the graphic is on hold.
			for channel, expected := range want {
				got := int(rgb[(25*320*180+30*320+30)*3+channel])
				if math.Abs(float64(got-expected)) > 6 {
					t.Fatalf("channel %d got %d want %d", channel, got, expected)
				}
			}
			raw, err := json.MarshalIndent(plan, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(root, "plan.json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
}
