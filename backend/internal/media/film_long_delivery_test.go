package media

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// Opt-in technical acceptance, not a generated story: 60 video usages, 60
// independent speech usages and 60 captions travel through the real compiler
// and renderer. The output is 600 seconds, rather than a short loop labelled
// ten minutes. Local colour cards and test tones are explicitly synthetic.
func TestFilmDeliveryRealTenMinutes(t *testing.T) {
	if testing.Short() || os.Getenv("ORAFO_TEST_FILM_TEN_MINUTES") != "true" {
		t.Skip("requires explicit ORAFO_TEST_FILM_TEN_MINUTES=true; real 600-second FFmpeg delivery")
	}
	for _, bin := range []string{env("ORAFO_FFMPEG", "ffmpeg"), env("ORAFO_FFPROBE", "ffprobe")} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Fatal("explicitly requested FFmpeg acceptance requires", bin, e)
		}
	}
	root := os.Getenv("ORAFO_FILM_LONG_DELIVERY_EVIDENCE")
	if root == "" {
		root = t.TempDir()
	} else {
		var e error
		root, e = filepath.Abs(root)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("evidence directory must be new; refusing overwrite")
		}
		if e = os.MkdirAll(root, 0700); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	started := time.Now()
	files := make([]string, 6)
	for i, color := range []string{"red", "green", "blue", "yellow", "magenta", "cyan"} {
		files[i] = filepath.Join(root, fmt.Sprintf("synthetic-colour-%d.mp4", i+1))
		parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color="+color+":s=320x180:r=25:d=10", "-an", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", files[i])
	}
	wav := filepath.Join(root, "synthetic-speech-tone.wav")
	parityWAV(t, wav, 2, func(n int) float64 { return .04 * math.Sin(2*math.Pi*440*float64(n)/48000) })
	sources := map[string]paritySource{}
	clips := make([]parityClip, 0, 120)
	add := func(name, file, mime string, number int) {
		sha, size, e := objectstore.HashFile(file)
		if e != nil {
			t.Fatal(e)
		}
		sources[name] = paritySource{Name: name, Path: file, MIME: mime, ID: parityID(10000 + number*3), Entity: parityID(10001 + number*3), Take: parityID(10002 + number*3), SHA: sha, Size: size}
	}
	for i := 0; i < 60; i++ {
		name := fmt.Sprintf("synthetic-video-%02d", i+1)
		add(name, files[i%len(files)], "video/mp4", i)
		clips = append(clips, parityClip{Source: name, Start: int64(i * 10000), Duration: 10000, Rate: integerRat(1), Gain: 0})
	}
	for i := 0; i < 60; i++ {
		name := fmt.Sprintf("synthetic-speech-%02d", i+1)
		add(name, wav, "audio/wav", 60+i)
		clips = append(clips, parityClip{Source: name, Start: int64(i*10000 + 500), Duration: 2000, Rate: integerRat(1), Gain: 1})
	}
	snapshot := paritySnapshot(sources, clips)
	for i := 60; i < 120; i++ {
		snapshot.Tracks[i]["kind"] = "audio"
	}
	for i := 0; i < 60; i++ {
		snapshot.Captions = append(snapshot.Captions, domain.Row{"id": parityID(20000 + i), "timelineId": snapshot.Project.TimelineID, "workspaceId": snapshot.Project.WorkspaceID, "projectId": snapshot.Project.ID, "branchId": snapshot.Project.BranchID, "revision": int64(1), "startTick": int64(i*10000 + 500), "endTick": int64(i*10000 + 2500), "timebase": int64(1000), "text": fmt.Sprintf("第%d镜，十分钟技术验收。", i+1)})
	}
	resolve := func(ctx context.Context, source domain.RenderSource) (string, error) {
		for _, actual := range sources {
			if actual.ID == source.AssetID && actual.SHA == source.SHA256 && actual.Size == source.Size {
				return actual.Path, ctx.Err()
			}
		}
		return "", domain.E("source_changed", "synthetic source identity mismatch")
	}
	compiler := NewPlanCompiler()
	options := Options{Mode: "final", Width: 1920, Height: 1080}
	plan, err := compiler.Compile(ctx, snapshot, options, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Visuals) != 60 || len(plan.Usages) != 120 || len(plan.Sources) != 120 || len(plan.Captions) != 60 || plan.Output.OutputDurationTick != 600000 || plan.Output.FrameCount != 15000 || plan.Output.AudioSampleCount != 28800000 {
		t.Fatal("ten-minute fixed plan lost a shot, source, speech usage, caption or exact duration", plan.Output)
	}
	// Keep established resource boundaries explicit. Supporting 600 seconds does
	// not authorize 120 pictures plus 120 speech usages under the 150-usage plan.
	tooMany := cloneMotionSnapshot(t, snapshot)
	for i := 0; i < 31; i++ {
		row := domain.Row{}
		for key, value := range snapshot.Clips[0] {
			row[key] = value
		}
		row["id"] = parityID(21000 + i)
		tooMany.Clips = append(tooMany.Clips, row)
	}
	if _, e := compiler.Compile(ctx, tooMany, options, resolve); e == nil {
		t.Fatal("151-usage source silently exceeded the existing renderer limit")
	}
	badCaption := cloneMotionSnapshot(t, snapshot)
	badCaption.Captions[59]["endTick"] = int64(600001)
	if _, e := compiler.Compile(ctx, badCaption, options, resolve); e == nil {
		t.Fatal("caption beyond the final timeline end was silently accepted")
	}
	parityWriteJSON(t, filepath.Join(root, "fixed-plan.json"), plan)
	file := filepath.Join(root, "synthetic-600s-60-shots.mp4")
	t.Log("Compiled 60 picture + 60 speech usages; starting real 600s 1080p encode")
	report, err := RenderFromPlan(ctx, plan, resolve, file, compiler)
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Streams []struct {
			CodecType  string `json:"codec_type"`
			CodecName  string `json:"codec_name"`
			Width      int    `json:"width"`
			Height     int    `json:"height"`
			Duration   string `json:"duration"`
			ReadFrames string `json:"nb_read_frames"`
		} `json:"streams"`
	}
	probeBytes := parityCommand(t, ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-count_frames", "-show_streams", "-of", "json", file)
	if err = json.Unmarshal(probeBytes, &probe); err != nil {
		t.Fatal(err)
	}
	videoOK, audioOK := false, false
	for _, stream := range probe.Streams {
		if stream.CodecType == "video" {
			duration, _ := strconv.ParseFloat(stream.Duration, 64)
			videoOK = stream.CodecName == "h264" && stream.Width == 1920 && stream.Height == 1080 && stream.ReadFrames == "15000" && math.Abs(duration-600) < .001
		}
		if stream.CodecType == "audio" {
			audioOK = stream.CodecName == "aac"
		}
	}
	if !videoOK || !audioOK || report.DurationSeconds != 600 || report.Audio.IntendedSamples != 28800000 {
		t.Fatal("actual output is not the complete 600s/15000-frame H264/AAC program", string(probeBytes))
	}
	// The final speech usage must survive near the end, rather than only an
	// empty padded soundtrack. Decode a one-second window, not a 600s PCM buffer.
	tail := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-ss", "590.75", "-i", file, "-t", "1", "-map", "0:a:0", "-vn", "-ar", "48000", "-ac", "1", "-f", "f32le", "-")
	samples := make([]float64, len(tail)/4)
	for i := range samples {
		samples[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(tail[i*4:])))
	}
	if len(samples) != 48000 || parityTone(samples, 0, 1, 440) < .02 {
		t.Fatal("last independent audio usage is absent from the actual final minute")
	}
	captionFile := filepath.Join(root, "last-caption-frame.png")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-ss", "591", "-i", file, "-frames:v", "1", captionFile)
	if !strings.Contains(plan.Captions[59].Text, "第60镜") {
		t.Fatal("last caption not preserved in fixed plan")
	}
	parityWriteJSON(t, filepath.Join(root, "technical-delivery.json"), domain.Row{"syntheticMedia": true, "providerCalls": 0, "businessWrites": 0, "durationSeconds": 600, "pictureUsages": 60, "speechUsages": 60, "sourceIdentities": 120, "captionCount": 60, "actualDecodedVideoFrames": 15000, "lastAudioMeasured440Hz": true, "lastCaptionFrame": captionFile, "elapsedSeconds": time.Since(started).Seconds(), "report": report})
	t.Logf("Real 600-second technical MP4 verified; output=%s elapsed=%s", file, time.Since(started).Round(time.Second))
}
