package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptionLayoutRealFFmpegBoundariesFontsAndManualLines(t *testing.T) {
	if _, e := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg")); e != nil {
		t.Skip("FFmpeg unavailable")
	}
	style := domain.DefaultCaptionStyle()
	text := "把钥匙放在窗边，\n天亮前回来。"
	landscape, e := RenderCaptionLayout(context.Background(), text, 1200, 4000, &style, 1280, 720)
	if e != nil {
		t.Fatal(e)
	}
	if !landscape.CanRender || landscape.Reading.Characters != 14 || landscape.Reading.CharactersPerSecond != 5 || landscape.Bounds.Right <= landscape.Bounds.Left {
		t.Fatalf("bad layout %+v", withoutPNG(landscape))
	}
	portrait, e := RenderCaptionLayout(context.Background(), text, 1200, 4000, &style, 720, 1280)
	if e != nil || !portrait.CanRender {
		t.Fatal(e, withoutPNG(portrait))
	}
	if landscape.FontSizePX != portrait.FontSizePX || landscape.FontSHA256 == "" {
		t.Fatal("font not fixed to short edge")
	}
	plain := style
	plain.OutlineBP = 0
	noOutline, e := RenderCaptionLayout(context.Background(), text, 1200, 4000, &plain, 1280, 720)
	if e != nil {
		t.Fatal(e)
	}
	if noOutline.Bounds.Left <= landscape.Bounds.Left || noOutline.Bounds.Right >= landscape.Bounds.Right {
		t.Fatal("outline excluded from bounds", landscape.Bounds, noOutline.Bounds)
	}
	long := "请在这里检查这段较长字幕是否真的能够放进竖版画幅的安全区域并且完整保留原来的人工分行"
	wide, e := RenderCaptionLayout(context.Background(), long, 0, 5000, &style, 1280, 720)
	if e != nil {
		t.Fatal(e)
	}
	narrow, e := RenderCaptionLayout(context.Background(), long, 0, 5000, &style, 720, 1280)
	if e != nil {
		t.Fatal(e)
	}
	if !wide.CanRender || narrow.CanRender {
		t.Fatal("aspect-specific safety not applied", withoutPNG(wide), withoutPNG(narrow))
	}
	unsafe := style
	unsafe.YBP = 9900
	bad, e := RenderCaptionLayout(context.Background(), text, 0, 2800, &unsafe, 1280, 720)
	if e != nil || bad.CanRender {
		t.Fatal("unsafe layout accepted", e, withoutPNG(bad))
	}
	unsafe.EnforceSafeArea = false
	warning, e := RenderCaptionLayout(context.Background(), text, 0, 2800, &unsafe, 1280, 720)
	if e != nil {
		t.Fatal(e)
	}
	// The safety guide may be advisory, while an actual frame-edge clip stays blocking.
	if !warning.CanRender {
		t.Fatal("non-clipped advisory safe rule still blocked", withoutPNG(warning))
	}
	clipped := style
	clipped.Anchor, clipped.YBP, clipped.EnforceSafeArea = 5, 0, false
	clipped.SafeLeftBP, clipped.SafeRightBP, clipped.SafeTopBP, clipped.SafeBottomBP = 0, 0, 0, 0
	outside, e := RenderCaptionLayout(context.Background(), "上\n下", 0, 2000, &clipped, 1280, 720)
	if e != nil || outside.CanRender || outside.Bounds.Top >= 0 {
		t.Fatal("off-frame line hidden by transparent edge", e, withoutPNG(outside))
	}
	if _, e = RenderCaptionLayout(context.Background(), "不可用表情🙂", 0, 1000, &style, 1280, 720); e == nil {
		t.Fatal("missing glyph silently fell back")
	}
	escaped, e := RenderCaptionLayout(context.Background(), `{\pos(0,0)}普通文字`, 0, 2000, &style, 1280, 720)
	if e != nil || escaped.Bounds.Left < 100 || escaped.Bounds.Top < 400 {
		t.Fatal("subtitle tag injection", e, withoutPNG(escaped))
	}
	t.Setenv("ORAFO_CAPTION_FONTS_DIR", t.TempDir())
	if _, e = RenderCaptionLayout(context.Background(), text, 0, 1000, &style, 1280, 720); e == nil {
		t.Fatal("missing fixed font silently fell back")
	}
	if out := os.Getenv("ORAFO_CAPTION_EVIDENCE_DIR"); out != "" {
		if e = os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]CaptionLayout{"landscape": landscape, "portrait": portrait, "wide-line": wide, "narrow-overflow": narrow, "outline-zero": noOutline, "tag-literal": escaped, "outside-frame-measured": outside} {
			b, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(v.PNG, "data:image/png;base64,"))
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(out, name+".png"), b, 0600); e != nil {
				t.Fatal(e)
			}
			body, _ := json.MarshalIndent(withoutPNG(v), "", "  ")
			if e = os.WriteFile(filepath.Join(out, name+".json"), body, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
func withoutPNG(v CaptionLayout) CaptionLayout { v.PNG = ""; return v }

func TestCaptionStyledFinalMatchesPreviewAndFrozenSnapshot(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("FFmpeg unavailable")
	}
	snap, paths := fixture(t)
	st := domain.DefaultCaptionStyle()
	st.FontSizeBP = 700
	st.Fill = "#FFFFFF"
	st.Anchor = 7
	st.XBP = 1000
	st.YBP = 1200
	snap.Captions = []domain.Row{{"id": "fixed", "startTick": 0, "endTick": 400, "timebase": 1000, "text": `标点：\N {原文}` + "\n第二行。", "style": st}}
	frozenBytes, _ := json.Marshal(snap)
	var frozen domain.Snapshot
	json.Unmarshal(frozenBytes, &frozen)
	snap.Captions[0]["text"] = "后来的修改不应进入固定导出"
	out := t.TempDir()
	if dir := os.Getenv("ORAFO_CAPTION_EVIDENCE_DIR"); dir != "" {
		out = dir
		os.MkdirAll(out, 0700)
	}
	results := []domain.Row{}
	for _, size := range [][2]int{{1280, 720}, {720, 1280}} {
		w, h := size[0], size[1]
		name := fmt.Sprintf("final-%dx%d", w, h)
		target := filepath.Join(out, name+".mp4")
		report, e := Render(context.Background(), frozen, func(_ context.Context, id string) (string, error) { return paths[id], nil }, target, Options{"final", w, h})
		if e != nil {
			t.Fatal(e)
		}
		raw, e := exec.Command("ffmpeg", "-v", "error", "-ss", "0.16", "-i", target, "-frames:v", "1", "-f", "image2pipe", "-c:v", "png", "-").Output()
		if e != nil {
			t.Fatal(e)
		}
		actual, e := png.Decode(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		layout, e := RenderCaptionLayout(context.Background(), domain.String(frozen.Captions[0], "text"), 0, 400, &st, w, h)
		if e != nil {
			t.Fatal(e)
		}
		previewBytes, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(layout.PNG, "data:image/png;base64,"))
		preview, e := png.Decode(bytes.NewReader(previewBytes))
		if e != nil {
			t.Fatal(e)
		}
		a, p := whiteBounds(actual), whiteBounds(preview)
		for _, delta := range []int{a.Left - p.Left, a.Top - p.Top, a.Right - p.Right, a.Bottom - p.Bottom} {
			if delta < -2 || delta > 2 {
				t.Fatalf("preview/formal glyph mismatch: %+v %+v", a, p)
			}
		}
		os.WriteFile(filepath.Join(out, name+".png"), raw, 0600)
		results = append(results, domain.Row{"width": w, "height": h, "previewWhiteBounds": p, "formalWhiteBounds": a, "report": report, "fontSha256": layout.FontSHA256, "frozenText": domain.String(frozen.Captions[0], "text")})
	}
	unsafe := domain.DefaultCaptionStyle()
	unsafe.YBP = 10000
	frozen.Captions[0]["style"] = unsafe
	if _, e := Render(context.Background(), frozen, func(_ context.Context, id string) (string, error) { return paths[id], nil }, filepath.Join(out, "blocked.mp4"), Options{"final", 1280, 720}); e == nil {
		t.Fatal("unsafe frozen formal render accepted")
	}
	body, _ := json.MarshalIndent(results, "", "  ")
	os.WriteFile(filepath.Join(out, "formal-comparison.json"), body, 0600)
}
func whiteBounds(img image.Image) CaptionBounds {
	b := img.Bounds()
	v := CaptionBounds{b.Max.X, b.Max.Y, 0, 0}
	for y := 0; y < b.Max.Y; y++ {
		for x := 0; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a > 60000 && r > 60000 && g > 60000 && bl > 60000 {
				v.Left = min(v.Left, x)
				v.Top = min(v.Top, y)
				v.Right = max(v.Right, x+1)
				v.Bottom = max(v.Bottom, y+1)
			}
		}
	}
	return v
}
