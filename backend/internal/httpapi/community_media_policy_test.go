package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/assets"
)

func communityPolicyTool(t *testing.T, key, fallback string) string {
	t.Helper()
	file := os.Getenv(key)
	if file == "" {
		file = fallback
	}
	if _, err := exec.LookPath(file); err != nil {
		t.Skipf("real community media policy requires %s: %v", key, err)
	}
	return file
}

func TestCommunityMediaPolicyRealMP4CopyAndProbe(t *testing.T) {
	ffmpeg := communityPolicyTool(t, "FFMPEG_PATH", "ffmpeg")
	communityPolicyTool(t, "FFPROBE_PATH", "ffprobe")
	root := t.TempDir()
	input, output := filepath.Join(root, "input.mp4"), filepath.Join(root, "public.mp4")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := []string{"-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=32x24:r=10:d=0.2", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.2", "-c:v", "mpeg4", "-threads", "1", "-c:a", "aac", "-metadata", "title=PRIVATE-SYNTHETIC-TITLE", input}
	if b, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("synthetic MP4: %v %s", err, b)
	}
	if err := remuxCommunityVideo(ctx, input, output); err != nil {
		t.Fatal(err)
	}
	before, err := assets.ReadLocalMediaProbe(ctx, input, true)
	if err != nil {
		t.Fatal(err)
	}
	after, err := assets.ReadLocalMediaProbe(ctx, output, true)
	if err != nil {
		t.Fatal(err)
	}
	var original, copied struct {
		Streams []struct {
			Codec string `json:"codec_name"`
			Type  string `json:"codec_type"`
		} `json:"streams"`
	}
	if json.Unmarshal(before, &original) != nil || json.Unmarshal(after, &copied) != nil || len(original.Streams) != 2 || len(copied.Streams) != 2 {
		t.Fatalf("MP4 streams lost: %s %s", before, after)
	}
	for i := range original.Streams {
		if original.Streams[i] != copied.Streams[i] {
			t.Fatal("public MP4 silently changed codecs")
		}
	}
	if strings.Contains(string(after), "PRIVATE-SYNTHETIC-TITLE") {
		t.Fatal("public copy retained the source title")
	}
}

func TestCommunityMediaPolicyRejectsPlaylistAndURLWithoutNetwork(t *testing.T) {
	communityPolicyTool(t, "FFMPEG_PATH", "ffmpeg")
	communityPolicyTool(t, "FFPROBE_PATH", "ffprobe")
	for _, name := range []string{"http_proxy", "https_proxy", "all_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
		t.Setenv(name, "")
	}
	var requests atomic.Int64
	lure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusGone)
	}))
	defer lure.Close()
	for _, body := range []string{"#EXTM3U\n#EXTINF:1,\n" + lure.URL + "/stream.ts\n", "ffconcat version 1.0\nfile '" + lure.URL + "/source.mp4'\n"} {
		root := t.TempDir()
		input, output := filepath.Join(root, "input.mp4"), filepath.Join(root, "public.mp4")
		if err := os.WriteFile(input, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := remuxCommunityVideo(ctx, input, output); err == nil {
			t.Fatal("playlist disguised as MP4 was accepted")
		}
		if raw, err := assets.ReadLocalMediaProbe(ctx, input, true); err == nil || raw != nil {
			t.Fatal("public-copy probe accepted playlist")
		}
		cancel()
	}
	if err := remuxCommunityVideo(context.Background(), lure.URL+"/source.mp4", filepath.Join(t.TempDir(), "public.mp4")); err == nil {
		t.Fatal("remote input accepted as local media")
	}
	if requests.Load() != 0 {
		t.Fatalf("community preparation made %d network requests", requests.Load())
	}
}
