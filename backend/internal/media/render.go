// Package media compiles an immutable timeline snapshot into real, decodable media.
// FFmpeg is a subprocess transport, never the owner of take adoption or task state.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type Options struct {
	Mode   string `json:"mode"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}
type Report struct {
	DurationSeconds  float64  `json:"durationSeconds"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	Frames           int      `json:"frames"`
	PlaceholderCount int      `json:"placeholderCount"`
	ClipIDs          []string `json:"clipIds"`
	AssetIDs         []string `json:"assetIds"`
	SnapshotRevision int64    `json:"snapshotRevision"`
	Format           string   `json:"format"`
}
type fraction struct {
	Numerator   float64 `json:"numerator"`
	Denominator float64 `json:"denominator"`
}
type mediaClip struct {
	ID             string   `json:"id"`
	EntityID       string   `json:"entityId"`
	TakeID         string   `json:"takeId"`
	TrackID        string   `json:"trackId"`
	Kind           string   `json:"kind"`
	StartTick      float64  `json:"startTick"`
	SourceInTick   float64  `json:"sourceInTick"`
	DurationTick   float64  `json:"durationTick"`
	Timebase       float64  `json:"timebase"`
	SourceTimebase float64  `json:"sourceTimebase"`
	PlaybackRate   fraction `json:"playbackRate"`
	Volume         float64  `json:"volume"`
}
type streamInfo struct {
	CodecType string `json:"codec_type"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	NFrames   string `json:"nb_frames"`
}
type probeInfo struct {
	Streams []streamInfo `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func Probe(ctx context.Context, path string) (probeInfo, error) {
	var p probeInfo
	c := exec.CommandContext(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-show_streams", "-show_format", "-of", "json", path)
	b, e := c.Output()
	if e != nil {
		return p, fmt.Errorf("media cannot be decoded: %w", e)
	}
	e = json.Unmarshal(b, &p)
	return p, e
}
func env(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}
func f(n float64) string { return strconv.FormatFloat(n, 'f', 6, 64) }
func rowByID(rows []domain.Row) map[string]domain.Row {
	out := map[string]domain.Row{}
	for _, r := range rows {
		out[domain.String(r, "id")] = r
	}
	return out
}
func Validate(snapshot domain.Snapshot, opt Options) error {
	return validateMediaSnapshot(snapshot, opt, false)
}
func validateMediaSnapshot(snapshot domain.Snapshot, opt Options, allowGraphic bool) error {
	if err := data.ValidateCaptionSources(snapshot); err != nil {
		return err
	}
	if opt.Mode != "animatic" && opt.Mode != "final" {
		return fmt.Errorf("mode must be animatic or final")
	}
	if opt.Width < 160 || opt.Height < 160 || opt.Width > 3840 || opt.Height > 2160 || opt.Width%2 != 0 || opt.Height%2 != 0 {
		return fmt.Errorf("output size must be even and between 160x160 and 3840x2160")
	}
	if len(snapshot.Clips) == 0 {
		return fmt.Errorf("timeline has no clips")
	}
	if len(snapshot.Clips) > 150 {
		return fmt.Errorf("render limit is 150 clips per export")
	}
	takes, assets := rowByID(snapshot.Takes), rowByID(snapshot.Assets)
	for _, r := range snapshot.Clips {
		if domain.Number(r, "timebase") != 1000 || domain.Number(r, "sourceTimebase") != 1000 {
			return fmt.Errorf("unsupported timebase; explicit conversion required")
		}
		if domain.Number(r, "durationTick") <= 0 || domain.Number(r, "startTick") < 0 {
			return fmt.Errorf("invalid clip interval")
		}
		if domain.Number(r, "startTick")+domain.Number(r, "durationTick") > 3600000 {
			return fmt.Errorf("export exceeds one hour local resource budget")
		}
		if domain.String(r, "kind") == "placeholder" {
			if opt.Mode == "final" {
				return fmt.Errorf("final export cannot contain placeholder %s", domain.String(r, "id"))
			}
			continue
		}
		if allowGraphic && domain.String(r, "kind") == "graphic" {
			if e := data.ValidateGraphicSnapshot(snapshot, r); e != nil {
				return e
			}
			continue
		}
		t, ok := takes[domain.String(r, "takeId")]
		if !ok {
			return fmt.Errorf("clip %s has no valid take", domain.String(r, "id"))
		}
		if domain.String(t, "entityId") != domain.String(r, "entityId") {
			return fmt.Errorf("clip take belongs to another object")
		}
		a, ok := assets[domain.String(t, "assetId")]
		if !ok {
			return fmt.Errorf("take asset is missing")
		}
		mime := domain.String(a, "mimeType")
		if !strings.HasPrefix(mime, "image/") && !strings.HasPrefix(mime, "audio/") && !strings.HasPrefix(mime, "video/") {
			return fmt.Errorf("unsupported clip media type")
		}
	}
	return nil
}
func Render(ctx context.Context, snapshot domain.Snapshot, resolve func(context.Context, string) (string, error), output string, opt Options) (Report, error) {
	report := Report{Width: opt.Width, Height: opt.Height, SnapshotRevision: snapshot.Project.Revision, Format: "mp4/h264/aac", ClipIDs: []string{}, AssetIDs: []string{}}
	if err := Validate(snapshot, opt); err != nil {
		return report, err
	}
	if opt.Mode == "final" {
		if err := ValidateStyledCaptionLayouts(ctx, snapshot, opt); err != nil {
			return report, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return report, err
	}
	tmp, err := os.MkdirTemp(parent, "render-*")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(tmp) // task-owned, statically rooted disposable render directory
	var clips []mediaClip
	for _, r := range snapshot.Clips {
		b, _ := json.Marshal(r)
		var c mediaClip
		if err = json.Unmarshal(b, &c); err != nil {
			return report, err
		}
		if c.PlaybackRate.Denominator <= 0 || c.PlaybackRate.Numerator <= 0 {
			return report, fmt.Errorf("invalid playback rate")
		}
		clips = append(clips, c)
		end := (c.StartTick + c.DurationTick) / c.Timebase
		if end > report.DurationSeconds {
			report.DurationSeconds = end
		}
	}
	tracks := rowByID(snapshot.Tracks)
	sort.SliceStable(clips, func(i, j int) bool {
		oi, oj := domain.Number(tracks[clips[i].TrackID], "order"), domain.Number(tracks[clips[j].TrackID], "order")
		if oi != oj {
			return oi < oj
		}
		return clips[i].StartTick < clips[j].StartTick
	})
	takes, assets, entities := rowByID(snapshot.Takes), rowByID(snapshot.Assets), rowByID(snapshot.Entities)
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-filter_complex_threads", "1", "-threads", "2", "-f", "lavfi", "-i", fmt.Sprintf("color=c=0x11151b:s=%dx%d:r=25:d=%s", opt.Width, opt.Height, f(report.DurationSeconds)), "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo"}
	graph := []string{"[0:v]setpts=PTS-STARTPTS[base0]", fmt.Sprintf("[1:a]atrim=duration=%s,asetpts=PTS-STARTPTS[abase]", f(report.DurationSeconds))}
	audioLabels := []string{"[abase]"}
	visualCount, inputIndex := 0, 2
	var placeholderEvents []string
	for _, c := range clips {
		report.ClipIDs = append(report.ClipIDs, c.ID)
		start, duration := c.StartTick/c.Timebase, c.DurationTick/c.Timebase
		if c.Kind == "placeholder" {
			report.PlaceholderCount++
			title := domain.String(entities[c.EntityID], "title")
			placeholderEvents = append(placeholderEvents, fmt.Sprintf("Dialogue: 0,%s,%s,Placeholder,,0,0,0,,ANIMATIC / PLACEHOLDER\\N%s", assTime(start), assTime(start+duration), assText(title)))
			continue
		}
		a := assets[domain.String(takes[c.TakeID], "assetId")]
		id := domain.String(a, "id")
		source, er := resolve(ctx, id)
		if er != nil {
			return report, er
		}
		report.AssetIDs = append(report.AssetIDs, id)
		mime := domain.String(a, "mimeType")
		rate := c.PlaybackRate.Numerator / c.PlaybackRate.Denominator
		if rate < .125 || rate > 8 {
			return report, fmt.Errorf("playback rate outside supported range")
		}
		sourceStart := c.SourceInTick / c.SourceTimebase
		sourceDuration := duration * rate
		if strings.HasPrefix(mime, "image/") {
			args = append(args, "-loop", "1", "-framerate", "25", "-t", f(sourceDuration+.2), "-i", source)
		} else {
			if max := domain.Number(a, "durationMs") / 1000; max > 0 && sourceStart+sourceDuration > max+.06 {
				return report, fmt.Errorf("clip %s source interval exceeds asset duration", c.ID)
			}
			args = append(args, "-i", source)
		}
		probe, er := Probe(ctx, source)
		if er != nil {
			return report, er
		}
		hasVideo, hasAudio := false, false
		for _, s := range probe.Streams {
			hasVideo = hasVideo || s.CodecType == "video"
			hasAudio = hasAudio || s.CodecType == "audio"
		}
		if hasVideo {
			vlabel := fmt.Sprintf("v%d", inputIndex)
			graph = append(graph, fmt.Sprintf("[%d:v]trim=start=%s:duration=%s,setpts=(PTS-STARTPTS)/%s+%s/TB,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=25[%s]", inputIndex, f(sourceStart), f(sourceDuration), f(rate), f(start), opt.Width, opt.Height, opt.Width, opt.Height, vlabel))
			graph = append(graph, fmt.Sprintf("[base%d][%s]overlay=eof_action=pass:repeatlast=0:enable='gte(t,%s)*lt(t,%s)'[base%d]", visualCount, vlabel, f(start), f(start+duration), visualCount+1))
			visualCount++
		}
		muted, _ := tracks[c.TrackID]["muted"].(bool)
		if hasAudio && !muted {
			label := fmt.Sprintf("a%d", inputIndex)
			tempo := tempoFilter(rate)
			graph = append(graph, fmt.Sprintf("[%d:a]atrim=start=%s:duration=%s,asetpts=PTS-STARTPTS,%s,volume=%s,aresample=48000,adelay=%d|%d[%s]", inputIndex, f(sourceStart), f(sourceDuration), tempo, f(c.Volume), int(start*1000), int(start*1000), label))
			audioLabels = append(audioLabels, "["+label+"]")
		}
		inputIndex++
	}
	subtitlePath := filepath.Join(tmp, "captions.ass")
	var ass strings.Builder
	fmt.Fprintf(&ass, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Microsoft YaHei,%d,&H00FFFFFF,&H00FFFFFF,&H00111111,&H80000000,0,0,0,0,100,100,0,0,1,2,1,2,40,40,40,1\nStyle: Placeholder,Microsoft YaHei,%d,&H00B4C2CE,&H00FFFFFF,&H00111111,&H80000000,0,0,0,0,100,100,0,0,1,1,0,5,40,40,0,1\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n", opt.Width, opt.Height, opt.Height/24, opt.Height/25)
	for _, event := range placeholderEvents {
		ass.WriteString(event + "\n")
	}
	for _, c := range snapshot.Captions {
		fmt.Fprintf(&ass, "Dialogue: 1,%s,%s,Default,,0,0,0,,%s\n", assTime(domain.Number(c, "startTick")/1000), assTime(domain.Number(c, "endTick")/1000), assText(domain.String(c, "text")))
	}
	assBody, fontOption := ass.String(), ""
	if HasCaptionStyles(snapshot.Captions) {
		var fontIDs []string
		assBody, fontIDs, err = CaptionASS(opt.Width, opt.Height, snapshot.Captions, placeholderEvents)
		if err != nil {
			return report, err
		}
		if err = copyCaptionFonts(filepath.Join(tmp, "fonts"), fontIDs); err != nil {
			return report, err
		}
		fontOption = ":fontsdir=fonts"
	}
	if err = os.WriteFile(subtitlePath, []byte(assBody), 0600); err != nil {
		return report, err
	}
	graph = append(graph, fmt.Sprintf("[base%d]subtitles=filename=captions.ass:charenc=UTF-8%s,format=yuv420p[vout]", visualCount, fontOption))
	graph = append(graph, fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0,alimiter=limit=0.95:level=false[aout]", strings.Join(audioLabels, ""), len(audioLabels)))
	script := filepath.Join(tmp, "filter.txt")
	if err = os.WriteFile(script, []byte(strings.Join(graph, ";\n")), 0600); err != nil {
		return report, err
	}
	target, err := filepath.Abs(output)
	if err != nil {
		return report, err
	}
	filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, "filter.txt")
	if filterFileErr != nil {
		return report, filterFileErr
	}
	args = append(args, filterFileArgs...)
	args = append(args, "-map", "[vout]", "-map", "[aout]", "-t", f(report.DurationSeconds), "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", target)
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Dir = tmp
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		return report, fmt.Errorf("FFmpeg render failed: %w: %s", err, stderr.String())
	}
	info, err := Probe(ctx, target)
	if err != nil {
		return report, err
	}
	d, _ := strconv.ParseFloat(info.Format.Duration, 64)
	if d < report.DurationSeconds-.1 || d > report.DurationSeconds+.2 {
		return report, fmt.Errorf("render duration verification failed")
	}
	for _, s := range info.Streams {
		if s.CodecType == "video" {
			if s.Width != opt.Width || s.Height != opt.Height {
				return report, fmt.Errorf("render dimensions mismatch")
			}
			report.Frames, _ = strconv.Atoi(s.NFrames)
		}
	}
	return report, nil
}
func tempoFilter(rate float64) string {
	var parts []string
	for rate > 2 {
		parts = append(parts, "atempo=2")
		rate /= 2
	}
	for rate < .5 {
		parts = append(parts, "atempo=0.5")
		rate /= .5
	}
	return strings.Join(append(parts, "atempo="+f(rate)), ",")
}
func assTime(s float64) string {
	cs := int(s*100 + .5)
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}
func assText(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "{", "\\{")
	s = strings.ReplaceAll(s, "}", "\\}")
	s = strings.ReplaceAll(s, "\r", "")
	return strings.ReplaceAll(s, "\n", "\\N")
}

type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := 12000 - b.Len()
	if remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		b.Buffer.Write(p)
	}
	return n, nil
}
