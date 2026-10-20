package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"orafo/internal/captionfonts"
	"orafo/internal/domain"
)

type CaptionBounds struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
}
type CaptionIssue struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Blocking  bool   `json:"blocking"`
	CaptionID string `json:"captionId,omitempty"`
}
type CaptionLayout struct {
	Width      int                   `json:"width"`
	Height     int                   `json:"height"`
	InputHash  string                `json:"inputHash"`
	PNG        string                `json:"png"`
	Bounds     CaptionBounds         `json:"bounds"`
	SafeBounds CaptionBounds         `json:"safeBounds"`
	FontSizePX float64               `json:"fontSizePx"`
	OutlinePX  float64               `json:"outlinePx"`
	FontSHA256 string                `json:"fontSha256,omitempty"`
	Reading    domain.CaptionReading `json:"reading"`
	Issues     []CaptionIssue        `json:"issues"`
	CanRender  bool                  `json:"canRender"`
	Legacy     bool                  `json:"legacy"`
}

func captionDimensions(w, h int) error {
	if w < 160 || h < 160 || w > 3840 || h > 2160 || w%2 != 0 || h%2 != 0 {
		return domain.E("invalid_caption_size", "字幕预览需为160至3840×2160范围内的偶数画幅")
	}
	return nil
}
func captionPX(bp, axis int) float64 { return float64(bp) * float64(axis) / 10000 }
func captionColor(hex string) string { return "&H00" + hex[5:7] + hex[3:5] + hex[1:3] }
func captionStyle(c domain.Row) (*domain.CaptionStyle, error) {
	return domain.CaptionStyleFrom(c["style"])
}
func HasCaptionStyles(captions []domain.Row) bool {
	for _, c := range captions {
		if c["style"] != nil {
			return true
		}
	}
	return false
}
func CaptionASS(width, height int, captions []domain.Row, placeholders []string) (string, []string, error) {
	var ass strings.Builder
	fmt.Fprintf(&ass, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Microsoft YaHei,%d,&H00FFFFFF,&H00FFFFFF,&H00111111,&H80000000,0,0,0,0,100,100,0,0,1,2,1,2,40,40,40,1\nStyle: Placeholder,Microsoft YaHei,%d,&H00B4C2CE,&H00FFFFFF,&H00111111,&H80000000,0,0,0,0,100,100,0,0,1,1,0,5,40,40,0,1\n", width, height, height/24, height/25)
	fonts := map[string]bool{}
	styles := make([]*domain.CaptionStyle, len(captions))
	for i, c := range captions {
		st, e := captionStyle(c)
		if e != nil {
			return "", nil, e
		}
		styles[i] = st
		if st == nil {
			continue
		}
		if e = domain.ValidateStyledCaption(domain.String(c, "text"), int64(domain.Number(c, "startTick")), int64(domain.Number(c, "endTick"))); e != nil {
			return "", nil, e
		}
		if e = captionfonts.CheckText(st.FontID, domain.String(c, "text")); e != nil {
			return "", nil, e
		}
		font, e := captionfonts.Lookup(st.FontID)
		if e != nil {
			return "", nil, e
		}
		fonts[st.FontID] = true
		fmt.Fprintf(&ass, "Style: C%d,%s,%.4f,%s,%s,%s,&H00000000,0,0,0,0,100,100,0,0,1,%.4f,0,%d,0,0,0,1\n", i, font.Family, captionPX(st.FontSizeBP, min(width, height)), captionColor(st.Fill), captionColor(st.Fill), captionColor(st.Outline), captionPX(st.OutlineBP, min(width, height)), st.Anchor)
	}
	ass.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for _, event := range placeholders {
		ass.WriteString(event + "\n")
	}
	for i, c := range captions {
		style, prefix := "Default", ""
		text := assText(domain.String(c, "text"))
		if st := styles[i]; st != nil {
			style = fmt.Sprintf("C%d", i)
			prefix = fmt.Sprintf(`{\q2\an%d\pos(%.4f,%.4f)}`, st.Anchor, captionPX(st.XBP, width), captionPX(st.YBP, height))
			text = styledCaptionText(domain.String(c, "text"))
		}
		fmt.Fprintf(&ass, "Dialogue: 1,%s,%s,%s,,0,0,0,,%s%s\n", assTime(domain.Number(c, "startTick")/1000), assTime(domain.Number(c, "endTick")/1000), style, prefix, text)
	}
	ids := []string{}
	for id := range fonts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ass.String(), ids, nil
}

func styledCaptionText(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var b strings.Builder
	for _, r := range text {
		switch r {
		case '\\':
			b.WriteString("\\\u2060") // A zero-width word joiner separates literal \ from ASS escapes.
		case '{':
			b.WriteString(`\{`)
		case '}':
			b.WriteString(`\}`)
		case '\n':
			b.WriteString(`\N`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
func copyCaptionFonts(dir string, ids []string) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	for _, id := range ids {
		font, source, e := captionfonts.Resolve(id)
		if e != nil {
			return e
		}
		target := filepath.Join(dir, font.File)
		if e = os.Link(source, target); e == nil {
			continue
		}
		b, e := os.ReadFile(source)
		if e != nil {
			return e
		}
		if e = os.WriteFile(target, b, 0600); e != nil {
			return e
		}
	}
	return nil
}

// RenderCaptionLayout is a disposable computation. It creates no application
// Asset, Take, command or persistent project record.
func RenderCaptionLayout(ctx context.Context, text string, start, end int64, style *domain.CaptionStyle, width, height int) (CaptionLayout, error) {
	v := CaptionLayout{Width: width, Height: height, CanRender: true, Legacy: style == nil, Issues: []CaptionIssue{}, Reading: domain.CaptionReadingStats(text, start, end)}
	if e := captionDimensions(width, height); e != nil {
		return v, e
	}
	if e := domain.ValidateStyledCaption(text, start, end); e != nil {
		return v, e
	}
	if style != nil {
		if e := style.Validate(); e != nil {
			return v, e
		}
	}
	key, _ := json.Marshal(domain.Row{"text": text, "startTick": start, "endTick": end, "style": style, "width": width, "height": height})
	v.InputHash = domain.ScriptHash(string(key))
	row := domain.Row{"text": text, "startTick": 0, "endTick": 1000, "style": style}
	ass, fonts, e := CaptionASS(width, height, []domain.Row{row}, nil)
	if e != nil {
		return v, e
	}
	if style != nil {
		font, e := captionfonts.Lookup(style.FontID)
		if e != nil {
			return v, e
		}
		v.FontSHA256 = font.SHA256
		v.FontSizePX = captionPX(style.FontSizeBP, min(width, height))
		v.OutlinePX = captionPX(style.OutlineBP, min(width, height))
		v.SafeBounds = CaptionBounds{int(math.Round(captionPX(style.SafeLeftBP, width))), int(math.Round(captionPX(style.SafeTopBP, height))), width - int(math.Round(captionPX(style.SafeRightBP, width))), height - int(math.Round(captionPX(style.SafeBottomBP, height)))}
	} else {
		v.FontSizePX = float64(height / 24)
		v.OutlinePX = 2
		v.SafeBounds = CaptionBounds{0, 0, width, height}
	}
	// Measure outside the target frame too: a clipped line can leave transparent
	// pixels at the frame edge, so scanning only the returned crop is insufficient.
	// Fixed padding bounds memory even for the largest supported output.
	pad := 0
	if style != nil {
		pad = 512
	}
	rasterWidth, rasterHeight := width+2*pad, height+2*pad
	if pad > 0 {
		ass = strings.Replace(ass, fmt.Sprintf("PlayResX: %d\nPlayResY: %d\n", width, height), fmt.Sprintf("PlayResX: %d\nPlayResY: %d\n", rasterWidth, rasterHeight), 1)
		oldPos := fmt.Sprintf(`\pos(%.4f,%.4f)`, captionPX(style.XBP, width), captionPX(style.YBP, height))
		newPos := fmt.Sprintf(`\pos(%.4f,%.4f)`, captionPX(style.XBP, width)+float64(pad), captionPX(style.YBP, height)+float64(pad))
		ass = strings.Replace(ass, oldPos, newPos, 1)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "orafo-caption-preview-*")
	if e != nil {
		return v, e
	}
	defer os.RemoveAll(dir) // private directory returned by MkdirTemp
	if e = copyCaptionFonts(filepath.Join(dir, "fonts"), fonts); e != nil {
		return v, e
	}
	if e = os.WriteFile(filepath.Join(dir, "captions.ass"), []byte(ass), 0600); e != nil {
		return v, e
	}
	args := []string{"-hide_banner", "-loglevel", "warning", "-y", "-threads", "1", "-f", "lavfi", "-i", fmt.Sprintf("color=c=black@0:s=%dx%d:r=25:d=0.04,format=rgba", rasterWidth, rasterHeight), "-vf", "subtitles=filename=captions.ass:charenc=UTF-8:fontsdir=fonts:alpha=1", "-frames:v", "1", "-threads", "1", "-c:v", "png", "-pix_fmt", "rgba", "layer.png"}
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Dir = dir
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Run(); e != nil {
		return v, domain.E("caption_preview_failed", "字幕渲染未完成，请保留草稿后重试")
	}
	body, e := os.ReadFile(filepath.Join(dir, "layer.png"))
	if e != nil {
		return v, e
	}
	img, e := png.Decode(bytes.NewReader(body))
	if e != nil {
		return v, e
	}
	b := CaptionBounds{rasterWidth, rasterHeight, 0, 0}
	found := false
	for y := 0; y < rasterHeight; y++ {
		for x := 0; x < rasterWidth; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a > 0 {
				found = true
				b.Left = min(b.Left, x)
				b.Top = min(b.Top, y)
				b.Right = max(b.Right, x+1)
				b.Bottom = max(b.Bottom, y+1)
			}
		}
	}
	measurementEdge := b.Left == 0 || b.Top == 0 || b.Right == rasterWidth || b.Bottom == rasterHeight
	b = CaptionBounds{b.Left - pad, b.Top - pad, b.Right - pad, b.Bottom - pad}
	v.Bounds = b
	if pad > 0 {
		crop := image.NewNRGBA(image.Rect(0, 0, width, height))
		draw.Draw(crop, crop.Bounds(), img, image.Pt(pad, pad), draw.Src)
		var buf bytes.Buffer
		if e = png.Encode(&buf, crop); e != nil {
			return v, e
		}
		body = buf.Bytes()
	}
	v.PNG = "data:image/png;base64," + base64.StdEncoding.EncodeToString(body)
	issue := func(code, message string, block bool) {
		v.Issues = append(v.Issues, CaptionIssue{Code: code, Message: message, Blocking: block})
		if block {
			v.CanRender = false
		}
	}
	if !found {
		issue("caption_invisible", "字幕字形不可见或完全位于画幅外，请检查坐标", true)
	} else {
		if b.Left < 0 || b.Top < 0 || b.Right > width || b.Bottom > height || measurementEdge {
			issue("caption_frame_clipped", "字幕字形或描边超出实际画幅，或超过可测量区域；正式渲染前需修正", true)
		}
		safe := v.SafeBounds
		if style != nil && (b.Left < safe.Left || b.Top < safe.Top || b.Right > safe.Right || b.Bottom > safe.Bottom) {
			issue("caption_outside_safe_area", "字幕字形或描边超出当前安全区域；这是用户设置的边界规则", style.EnforceSafeArea)
		}
	}
	if v.Reading.Fast {
		issue("caption_reading_fast", "阅读速度超过当前20字符/秒提醒阈值，请回听并核对", false)
	}
	if v.Reading.Short {
		issue("caption_duration_short", "显示少于0.80秒，请核对是否留足阅读时间", false)
	}
	if v.Reading.Lines > 2 {
		issue("caption_many_lines", "当前手工换行超过两行，请结合画面核对；没有自动删行或改写", false)
	}
	return v, nil
}
func ValidateStyledCaptionLayouts(ctx context.Context, snapshot domain.Snapshot, opt Options) error {
	type measurement struct {
		caption domain.Row
		style   *domain.CaptionStyle
	}
	type result struct {
		layout CaptionLayout
		err    error
	}
	type check struct {
		caption domain.Row
		task    int
		err     error
	}
	cache := map[string]int{}
	tasks := []measurement{}
	checks := []check{}
	for _, c := range snapshot.Captions {
		st, e := captionStyle(c)
		if e != nil {
			checks = append(checks, check{err: e})
			break
		}
		if st == nil {
			continue
		}
		key, _ := json.Marshal(domain.Row{"text": c["text"], "style": st, "width": opt.Width, "height": opt.Height})
		id := string(key)
		index, ok := cache[id]
		if !ok {
			index = len(tasks)
			cache[id] = index
			tasks = append(tasks, measurement{caption: c, style: st})
		}
		checks = append(checks, check{caption: c, task: index})
	}
	// Each distinct layout is still measured by the real renderer. Bounded
	// workers share the caller's deadline; errors are selected in source order.
	results := make([]result, len(tasks))
	jobs := make(chan int, len(tasks))
	for i := range tasks {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for i := 0; i < min(4, len(tasks)); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					results[index].err = domain.E("caption_preview_failed", "字幕渲染未完成，请保留草稿后重试")
					continue
				}
				task := tasks[index]
				layout, e := RenderCaptionLayout(ctx, domain.String(task.caption, "text"), int64(domain.Number(task.caption, "startTick")), int64(domain.Number(task.caption, "endTick")), task.style, opt.Width, opt.Height)
				layout.PNG = ""
				results[index] = result{layout: layout, err: e}
			}
		}()
	}
	workers.Wait()
	for _, c := range checks {
		if c.err != nil {
			return c.err
		}
		layout, e := results[c.task].layout, results[c.task].err
		if e != nil {
			return e
		}
		if !layout.CanRender {
			e := domain.E("caption_layout_blocked", "字幕排版未通过当前画幅边界检查，请到字幕排版核对后再正式渲染")
			e.Details = domain.Row{"captionId": c.caption["id"], "width": opt.Width, "height": opt.Height, "issues": layout.Issues}
			return e
		}
	}
	return nil
}
