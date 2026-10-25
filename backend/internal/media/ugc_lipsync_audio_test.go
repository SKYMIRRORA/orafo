package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Real demuxing and encoders, with no model or database substitute. Indirect
// playlists must not read another local file through a fixed audio asset.
func TestUgcLipsyncAudioDemuxersAndIndirectReferences(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bounded local media runner is Linux only")
	}
	ffmpeg, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Skip("ffmpeg required")
	}
	ffprobe, e := exec.LookPath("ffprobe")
	if e != nil {
		t.Fatal(e)
	}
	limiter, e := exec.LookPath("prlimit")
	if e != nil {
		t.Fatal(e)
	}
	p := ugcLipsyncProfile{videoEnhancementProfile: videoEnhancementProfile{FFmpeg: ffmpeg, FFprobe: ffprobe, Limiter: limiter}}
	dir := t.TempDir()
	ctx := context.Background()
	for _, tc := range []struct{ name, mime, codec string }{
		{"tone.wav", "audio/wav", "pcm_s16le"},
		{"tone.mp3", "audio/mpeg", "libmp3lame"},
		{"tone.m4a", "audio/mp4", "aac"},
		{"tone.aac", "audio/aac", "aac"},
		{"tone.ogg", "audio/ogg", "libvorbis"},
	} {
		t.Run(tc.mime, func(t *testing.T) {
			file := filepath.Join(dir, tc.name)
			cmd := exec.Command(ffmpeg, "-v", "error", "-nostdin", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=16000:duration=0.4", "-ac", "1", "-c:a", tc.codec, file)
			if raw, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("real audio fixture %s: %v %s", tc.mime, e, raw)
			}
			facts, e := ugcLipsyncAudioProbe(ctx, p, dir, file, tc.mime)
			if e != nil || facts.Channels != 1 || facts.SampleRate != 16000 || facts.DurationMS < 300 || facts.DurationMS > 600 {
				t.Fatalf("valid %s rejected: %+v %v", tc.mime, facts, e)
			}
		})
	}
	for name, body := range map[string]string{
		"fixed-audio-hls":    "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:1\n#EXTINF:0.4,\ntone.aac\n#EXT-X-ENDLIST\n",
		"fixed-audio-concat": "ffconcat version 1.0\nfile 'tone.wav'\nduration 0.4\n",
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(dir, name)
			if e := os.WriteFile(file, []byte(body), 0600); e != nil {
				t.Fatal(e)
			}
			for _, mime := range []string{"audio/wav", "audio/mpeg", "audio/mp4", "audio/aac", "audio/ogg"} {
				if _, e := ugcLipsyncAudioProbe(ctx, p, dir, file, mime); e == nil {
					t.Fatalf("indirect %s read another file as %s", name, mime)
				}
			}
		})
	}
}
