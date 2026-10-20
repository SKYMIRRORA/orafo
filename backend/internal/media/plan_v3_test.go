package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pictureV3Fixture(t *testing.T, root string) (domain.Snapshot, PlanResolver, *PlanCompiler, map[string]paritySource) {
	t.Helper()
	ctx, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	video := filepath.Join(root, "blue-tone.mov")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=blue:s=160x160:r=25:d=2", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "pcm_s16le", video)
	sources := map[string]paritySource{}
	add := func(name, path, mime string) {
		n := len(sources)
		sha, size, e := objectstore.HashFile(path)
		if e != nil {
			t.Fatal(e)
		}
		sources[name] = paritySource{Name: name, ID: parityID(500 + n*3), Entity: parityID(501 + n*3), Take: parityID(502 + n*3), Path: path, MIME: mime, SHA: sha, Size: size}
	}
	add("blue", video, "video/quicktime")
	for _, spec := range []struct {
		name  string
		w, h  int
		pixel func(int, int) color.NRGBA
	}{
		{"green", 7, 5, func(x, y int) color.NRGBA { return color.NRGBA{0, 255, 0, 128} }},
		{"red", 3, 5, func(x, y int) color.NRGBA { return color.NRGBA{255, 0, 0, 128} }},
		{"corners", 11, 7, func(x, y int) color.NRGBA {
			if x < 5 && y < 3 {
				return color.NRGBA{255, 0, 0, 255}
			}
			if x >= 5 && y < 3 {
				return color.NRGBA{0, 255, 0, 255}
			}
			if x < 5 {
				return color.NRGBA{255, 255, 0, 255}
			}
			return color.NRGBA{0, 0, 255, 255}
		}},
	} {
		im := image.NewNRGBA(image.Rect(0, 0, spec.w, spec.h))
		for y := 0; y < spec.h; y++ {
			for x := 0; x < spec.w; x++ {
				im.SetNRGBA(x, y, spec.pixel(x, y))
			}
		}
		file := filepath.Join(root, spec.name+".png")
		f, e := os.Create(file)
		if e != nil {
			t.Fatal(e)
		}
		e = png.Encode(f, im)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		add(spec.name, file, "image/png")
	}
	clips := []parityClip{{Source: "blue", Duration: 1800, Rate: integerRat(1), Gain: .25}, {Source: "green", Duration: 600, Rate: integerRat(1), Gain: 1}, {Source: "green", Start: 600, Duration: 600, Rate: integerRat(1), Gain: 1}, {Source: "green", Start: 1200, Duration: 600, Rate: integerRat(1), Gain: 1}, {Source: "red", Duration: 1800, Rate: integerRat(1), Gain: 1}, {Source: "corners", Duration: 1800, Rate: integerRat(1), Gain: 1}}
	snap := paritySnapshot(sources, clips)
	for i := 1; i < len(snap.Clips); i++ {
		v := domain.DefaultClipVisual()
		if i == 2 {
			v.OpacityBP = 5000
		}
		if i == 3 {
			v.OpacityBP = 0
		}
		if i == 4 {
			v.ScaleBP = 5000
		}
		if i == 5 {
			v.ScaleBP = 2500
			v.Position = domain.ClipVisualPosition{XBP: -3000, YBP: -3000}
			v.Crop = domain.ClipVisualCrop{LeftBP: 1819, TopBP: 1429, RightBP: 910, BottomBP: 1429}
		}
		snap.Clips[i]["visual"] = v
	}
	resolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		for _, a := range sources {
			if a.ID == s.AssetID {
				sha, size, e := objectstore.HashFileContext(ctx, a.Path)
				if e != nil || sha != s.SHA256 || size != s.Size {
					return "", errors.New("synthetic source integrity mismatch")
				}
				return a.Path, nil
			}
		}
		return "", errors.New("unknown synthetic source")
	}
	return snap, resolve, NewPlanCompiler(), sources
}
func pictureRGB(t *testing.T, ctx context.Context, file string) []byte {
	return parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", file, "-map", "0:v:0", "-an", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
}

func TestPictureV3RealAlphaCropProxyFinalAndUnchangedAudio(t *testing.T) {
	root := t.TempDir()
	if out := os.Getenv("ORAFO_PICTURE_V3_EVIDENCE"); out != "" {
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("new evidence destination required")
		}
		if e := os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		root = out
	}
	snap, resolve, c, sources := pictureV3Fixture(t, root)
	snap.Captions = []domain.Row{{"id": parityID(980), "timelineId": snap.Project.TimelineID, "workspaceId": snap.Project.WorkspaceID, "projectId": snap.Project.ID, "branchId": snap.Project.BranchID, "revision": int64(1), "startTick": int64(200), "endTick": int64(900), "timebase": int64(1000), "text": "V3"}}
	ctx, done := context.WithTimeout(context.Background(), 70*time.Second)
	defer done()
	p, e := c.CompileV3(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Compile(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve); e == nil {
		t.Fatal("V2 silently ignored non-null visual")
	}
	frozen, _ := json.Marshal(p)
	preview, final := filepath.Join(root, "proxy.mp4"), filepath.Join(root, "final.mp4")
	pr, e := renderPreviewPlanV3(ctx, p, resolve, preview, c)
	if e != nil {
		t.Fatal(e)
	}
	fr, e := RenderFromPlanV3(ctx, p, resolve, final, c)
	if e != nil {
		t.Fatal(e)
	}
	rgb, other := pictureRGB(t, ctx, preview), pictureRGB(t, ctx, final)
	if len(rgb) != 45*160*160*3 || !bytes.Equal(rgb, other) {
		t.Fatal("actual fixed v3 frames differ")
	}
	pcm, samples := parityDecode(t, ctx, preview)
	otherPCM, _ := parityDecode(t, ctx, final)
	if !bytes.Equal(pcm, otherPCM) || !bytes.Equal(parityAAC(t, ctx, preview), parityAAC(t, ctx, final)) {
		t.Fatal("actual fixed v3 AAC/PCM differ")
	}
	// At the centre: transparent red over transparent green over opaque blue.
	// Expected source-over alpha math is independent of the FFmpeg graph builder.
	at := func(frame, x, y int) []byte { n := (frame*160*160 + y*160 + x) * 3; return rgb[n : n+3] }
	measured := []domain.Row{}
	for _, check := range []struct {
		frame int
		want  [3]int
	}{{5, [3]int{128, 64, 63}}, {20, [3]int{128, 32, 95}}, {35, [3]int{128, 0, 127}}} {
		actual := at(check.frame, 80, 80)
		for channel, want := range check.want {
			d := int(actual[channel]) - want
			if d < -9 || d > 9 {
				t.Fatalf("source-alpha × opacity composition frame%d got%v want%v", check.frame, actual, check.want)
			}
		}
		measured = append(measured, domain.Row{"frame": check.frame, "rgb": []int{int(actual[0]), int(actual[1]), int(actual[2])}, "expectedRGB": check.want})
	}
	// Crop geometry is 8x5 from the 11x7 original. A red/green/yellow/blue asymmetric
	// pattern remains correctly oriented in its small upper-left result.
	v := p.Visuals[len(p.Visuals)-1]
	if v.Geometry.CropPixels != (domain.ClipVisualRect{X: 2, Y: 1, Width: 8, Height: 5}) {
		t.Fatal("crop boundary differs", v.Geometry)
	}
	g := v.Geometry
	corners := [][2]int{{g.OverlayPixels.X + 4, g.OverlayPixels.Y + 3}, {g.OverlayPixels.X + g.ScaledPixels.Width - 5, g.OverlayPixels.Y + 3}, {g.OverlayPixels.X + 4, g.OverlayPixels.Y + g.ScaledPixels.Height - 4}, {g.OverlayPixels.X + g.ScaledPixels.Width - 5, g.OverlayPixels.Y + g.ScaledPixels.Height - 4}}
	colors := [][3]int{{255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {0, 0, 255}}
	for i, pt := range corners {
		got := at(5, pt[0], pt[1])
		for k, want := range colors[i] {
			d := int(got[k]) - want
			if d < -28 || d > 28 {
				t.Fatalf("asymmetric crop corner%d got%v", i, got)
			}
		}
	}
	legacy := snap
	legacy.Clips = append([]domain.Row{}, snap.Clips...)
	for i, row := range legacy.Clips {
		clone := domain.Row{}
		for k, value := range row {
			if k != "visual" {
				clone[k] = value
			}
		}
		legacy.Clips[i] = clone
	}
	old, e := c.Compile(ctx, legacy, Options{Mode: "final", Width: 160, Height: 160}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.CompileV3(ctx, legacy, Options{Mode: "final", Width: 160, Height: 160}, resolve); e == nil {
		t.Fatal("all-legacy request silently upgraded to V3")
	}
	oldAudio := filepath.Join(root, "v2-audio.m4a")
	if _, e = RenderAudioPlan(ctx, old, resolve, oldAudio, c); e != nil {
		t.Fatal(e)
	}
	oldPCM, _ := parityDecode(t, ctx, oldAudio)
	if !bytes.Equal(oldPCM, pcm) {
		t.Fatal("visual settings changed shared V2 audio bus")
	}
	noCaption := clonePlanV3(p)
	noCaption.Captions = []domain.RenderCaption{}
	noCaption.PlanDigest = domain.RenderPlanDigestV3(noCaption)
	plain := filepath.Join(root, "without-captions.mp4")
	if _, e = RenderFromPlanV3(ctx, noCaption, resolve, plain, c); e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(rgb, pictureRGB(t, ctx, plain)) {
		t.Fatal("v3 fixed captions did not change actual pixels")
	}
	if amp := parityTone(samples, .2, 1.5, 440); amp < .029 || amp > .034 {
		t.Fatal("actual programme tone missing or wrong gain", amp)
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(frozen, after) {
		t.Fatal("fixed plan mutated")
	}
	for _, s := range sources {
		sha, size, e := objectstore.HashFile(s.Path)
		if e != nil || sha != s.SHA || size != s.Size {
			t.Fatal("original changed")
		}
	}
	parityWriteJSON(t, filepath.Join(root, "measurement.json"), domain.Row{"plan": p, "preview": pr, "final": fr, "all45RGBFramesEqual": true, "rgbSHA256": parityHash(rgb), "pcmSHA256": parityHash(pcm), "v2AudioPCMEqual": true, "alphaMeasurements": measured, "sources": sources, "originalsUnchanged": true, "actualCaptionPixelsChanged": true})
}

func TestPictureV3GeometryTamperingBudgetsAndDirection(t *testing.T) {
	root := t.TempDir()
	snap, resolve, c, sources := pictureV3Fixture(t, root)
	ctx := context.Background()
	p, e := c.CompileV3(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"crop", "scale", "position", "mode", "source", "profile"} {
		t.Run(kind, func(t *testing.T) {
			x := clonePlanV3(p)
			switch kind {
			case "crop":
				x.Visuals[1].Geometry.CropPixels.Width++
			case "scale":
				x.Visuals[1].Geometry.ScaledPixels.Height++
			case "position":
				x.Visuals[1].Geometry.OverlayPixels.X++
			case "mode":
				x.Visuals[1].LayerMode = domain.RenderLegacyLayerV3
			case "source":
				x.Sources[0].ProbeDigest = domain.RenderDigest(x.Sources[0])
			case "profile":
				x.ExecutionProfile.RendererVersion = domain.RenderEngineVersion
				x.ExecutionProfile.Digest = domain.RenderProfileDigest(x.ExecutionProfile)
			}
			x.PlanDigest = domain.RenderPlanDigestV3(x)
			if domain.ValidateRenderPlanIdentityV3(x) == nil {
				t.Fatal("rehashed tampering accepted")
			}
		})
	}
	t.Run("raster budget before encoding", func(t *testing.T) {
		large := snap
		v := domain.DefaultClipVisual()
		v.ScaleBP = 40000
		large.Clips[1]["visual"] = v
		_, e := c.CompileV3(ctx, large, Options{Mode: "final", Width: 3840, Height: 2160}, resolve)
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "render_plan_limit" {
			t.Fatal("oversized RGBA layer accepted", e)
		}
	})
	t.Run("legacy source participates in V3 decoder budget", func(t *testing.T) {
		x := clonePlanV3(p)
		for i := range x.Sources {
			if x.Sources[i].AssetID != x.Usages[0].AssetID {
				continue
			}
			for j := range x.Sources[i].Streams {
				if x.Sources[i].Streams[j].Type == "video" {
					x.Sources[i].Streams[j].Width, x.Sources[i].Streams[j].Height = 10240, 10240
				}
			}
			x.Sources[i].ProbeDigest = domain.RenderProbeDigestV3(x.Sources[i])
		}
		x.PlanDigest = domain.RenderPlanDigestV3(x)
		var de *domain.Error
		if e := domain.ValidateRenderPlanIdentityV3(x); !errors.As(e, &de) || de.Code != "render_plan_limit" {
			t.Fatal("mixed V3 oversized legacy source accepted", e)
		}
	})
	t.Run("legacy output participates in V3 total raster budget", func(t *testing.T) {
		clips := make([]parityClip, 10)
		for i := range clips {
			clips[i] = parityClip{Source: "green", Duration: 120, Rate: integerRat(1), Gain: 1}
		}
		many := paritySnapshot(sources, clips)
		v := domain.DefaultClipVisual()
		v.ScaleBP, v.OpacityBP = 2500, 0
		many.Clips[len(many.Clips)-1]["visual"] = v
		_, e := c.CompileV3(ctx, many, Options{Mode: "final", Width: 3840, Height: 2160}, resolve)
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "render_plan_limit" {
			t.Fatal("legacy layers bypassed mixed V3 total raster budget", e)
		}
	})
	t.Run("single inherited deadline", func(t *testing.T) {
		deadline, done := context.WithTimeout(ctx, 40*time.Millisecond)
		defer done()
		blocked := func(ctx context.Context, _ domain.RenderSource) (string, error) { <-ctx.Done(); return "", ctx.Err() }
		_, e := renderPreviewPlanV3(deadline, p, blocked, filepath.Join(root, "timeout.mp4"), c)
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	})
	t.Run("output overshoot rejected", func(t *testing.T) {
		_, e := renderV3(ctx, p, resolve, filepath.Join(root, "bounded.mp4"), c, false, &previewRenderLimits{outputBytes: 1024, workBytes: previewWorkAllowanceV3(p)})
		if e == nil {
			t.Fatal("partial proxy published")
		}
	})
	t.Run("EXIF mirrored image rejected", func(t *testing.T) {
		var data [26]byte
		copy(data[:], "II")
		binary.LittleEndian.PutUint16(data[2:], 42)
		binary.LittleEndian.PutUint32(data[4:], 8)
		binary.LittleEndian.PutUint16(data[8:], 1)
		binary.LittleEndian.PutUint16(data[10:], 0x112)
		binary.LittleEndian.PutUint16(data[12:], 3)
		binary.LittleEndian.PutUint32(data[14:], 1)
		for _, orientation := range []uint16{1, 2, 3, 4, 5, 6, 7, 8} {
			binary.LittleEndian.PutUint16(data[18:], orientation)
			if identityTIFF(data[:]) != (orientation == 1) {
				t.Fatal("EXIF policy", orientation)
			}
		}
	})
	t.Run("real display matrix rejected", func(t *testing.T) {
		file := filepath.Join(root, "rotated.mov")
		parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-display_rotation", "90", "-i", filepath.Join(root, "blue-tone.mov"), "-c", "copy", file)
		if probeIdentityV3(ctx, file, "video/quicktime") == nil {
			t.Fatal("real display matrix accepted")
		}
	})
}

func TestPictureV3MixedLegacyPaddingAndSmallEdgeCrops(t *testing.T) {
	root := t.TempDir()
	_, resolve, c, sources := pictureV3Fixture(t, root)
	ctx := context.Background()
	snap := paritySnapshot(sources, []parityClip{{Source: "blue", Duration: 120, Rate: integerRat(1), Gain: 1}, {Source: "corners", Duration: 120, Rate: integerRat(1), Gain: 1}, {Source: "red", Duration: 120, Rate: integerRat(1), Gain: 1}})
	invisible := domain.DefaultClipVisual()
	invisible.OpacityBP = 0
	snap.Clips[2]["visual"] = invisible
	for _, test := range []struct {
		name   string
		visual *domain.ClipVisual
		border [3]int
	}{
		{"legacy opaque letterbox", nil, [3]int{0, 0, 0}},
		{"explicit transparent letterbox", func() *domain.ClipVisual { v := domain.DefaultClipVisual(); return &v }(), [3]int{0, 0, 254}},
		{"one source pixel completely right", func() *domain.ClipVisual {
			v := domain.DefaultClipVisual()
			v.Crop = domain.ClipVisualCrop{LeftBP: 9900, BottomBP: 9900}
			v.ScaleBP = 2500
			v.Position.XBP = 10000
			return &v
		}(), [3]int{0, 0, 254}},
		{"odd source zoom left boundary", func() *domain.ClipVisual {
			v := domain.DefaultClipVisual()
			v.Crop = domain.ClipVisualCrop{LeftBP: 9900, BottomBP: 9900}
			v.ScaleBP = 40000
			v.Position.XBP = -10000
			return &v
		}(), [3]int{0, 255, 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.visual == nil {
				delete(snap.Clips[1], "visual")
			} else {
				snap.Clips[1]["visual"] = *test.visual
			}
			p, e := c.CompileV3(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
			if e != nil {
				t.Fatal(e)
			}
			file := filepath.Join(t.TempDir(), "edge.mp4")
			if _, e = RenderFromPlanV3(ctx, p, resolve, file, c); e != nil {
				t.Fatal(e)
			}
			rgb := pictureRGB(t, ctx, file)
			if len(rgb) != 3*160*160*3 {
				t.Fatal("wrong actual edge frame count")
			}
			n := (5*160 + 5) * 3
			got := rgb[n : n+3]
			for ch, want := range test.border {
				d := int(got[ch]) - want
				if d < -12 || d > 12 {
					t.Fatalf("actual legacy/transparent/edge pixels got%v want%v", got, test.border)
				}
			}
		})
	}
}
