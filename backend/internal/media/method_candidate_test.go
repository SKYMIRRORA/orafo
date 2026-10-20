package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMethodVideoActualDecodeRejectsWrongFactsAndTruncation(t *testing.T) {
	if _, e := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg")); e != nil {
		t.Skip("FFmpeg is required for actual video decoding")
	}
	if _, e := exec.LookPath(env("ORAFO_FFPROBE", "ffprobe")); e != nil {
		t.Skip("FFprobe is required for actual video decoding")
	}
	path := filepath.Join(t.TempDir(), "actual-test.mp4")
	cmd := exec.Command(env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x192:rate=25:duration=4", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=4", "-map", "0:v:0", "-map", "1:a:0", "-c:v", "libx264", "-threads", "1", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", path)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	got, e := CheckMethodVideoBytes(context.Background(), raw, 320, 192, 4000, 4)
	if e != nil || got.Width != 320 || got.Height != 192 || got.DurationMS != 4000 || got.DecodedFrames != 100 || got.AudioStreams != 1 {
		t.Fatal(got, e)
	}
	cases := []struct {
		name          string
		raw           []byte
		width, height int
		ms            int64
		seconds       int
	}{
		{"metadata size differs", raw, 640, 384, 4000, 4},
		{"metadata duration differs", raw, 320, 192, 3999, 4},
		{"requested duration differs", raw, 320, 192, 4000, 5},
		{"truncated media", raw[:len(raw)/2], 320, 192, 4000, 4},
	}
	for _, v := range cases {
		t.Run(v.name, func(t *testing.T) {
			if _, e := CheckMethodVideoBytes(context.Background(), v.raw, v.width, v.height, v.ms, v.seconds); e == nil {
				t.Fatal("invalid actual candidate passed")
			}
		})
	}
}
