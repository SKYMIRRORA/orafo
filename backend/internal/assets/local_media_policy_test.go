package assets

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func localMediaPolicyTools(t *testing.T) {
	t.Helper()
	for _, name := range []string{"FFMPEG_PATH", "FFPROBE_PATH"} {
		binary := os.Getenv(name)
		if binary == "" {
			binary = strings.ToLower(strings.TrimSuffix(name, "_PATH"))
		}
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("real local-media policy requires %s: %v", name, err)
		}
	}
	for _, name := range []string{"http_proxy", "https_proxy", "all_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
		t.Setenv(name, "")
	}
}

func TestLocalMediaInputRejectsNonFiles(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"", root, filepath.Join(root, "absent"), "http://127.0.0.1/media.mp4", "https://example.invalid/source", "pipe:0"} {
		if args, err := LocalMediaInputArgs(file, false); err == nil || args != nil {
			t.Fatalf("non-file accepted: %q %v %v", file, args, err)
		}
	}
}

func TestLocalMediaProbeOutputIsBounded(t *testing.T) {
	for _, limit := range []int{32 << 10, 1 << 20} {
		out := &mediaProbeOutput{limit: limit}
		if n, err := out.Write(make([]byte, limit)); err != nil || n != limit {
			t.Fatalf("bounded output failed at exact limit: %d %v", n, err)
		}
		if _, err := out.Write([]byte("private overflow")); err == nil || out.Len() != limit {
			t.Fatal("probe output exceeded its fixed budget")
		}
	}
}

func TestLocalMediaProbeRealFormats(t *testing.T) {
	localMediaPolicyTools(t)
	root := t.TempDir()
	video := []string{"-f", "lavfi", "-i", "color=c=red:s=32x24:r=10:d=0.2"}
	audio := []string{"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.2"}
	for _, tc := range []struct {
		ext, encoder, format string
		input                []string
	}{
		{"webp", "libwebp", "webp_pipe", video},
		{"avif", "libaom-av1", "mov", video},
		{"mp4", "mpeg4", "mov", video},
		{"webm", "libvpx-vp9", "matroska", video},
		{"wav", "pcm_s16le", "wav", audio},
		{"mp3", "libmp3lame", "mp3", audio},
		{"m4a", "aac", "mov", audio},
		{"aac", "aac", "aac", audio},
		{"flac", "flac", "flac", audio},
		{"ogg", "libopus", "ogg", audio},
		{"png", "", "png_pipe", nil},
		{"jpeg", "", "jpeg_pipe", nil},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			file := filepath.Join(root, "source."+tc.ext)
			if tc.input == nil {
				f, err := os.Create(file)
				if err != nil {
					t.Fatal(err)
				}
				img := image.NewRGBA(image.Rect(0, 0, 32, 24))
				if tc.ext == "png" {
					err = png.Encode(f, img)
				} else {
					err = jpeg.Encode(f, img, nil)
				}
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			} else {
				args := append([]string{}, tc.input...)
				if tc.input[2] == "-i" && (tc.ext == "webp" || tc.ext == "avif") {
					args = append(args, "-frames:v", "1")
				}
				args = append(args, "-threads", "1", "-c", tc.encoder)
				if tc.ext == "webp" {
					args = append(args, "-update", "1")
				}
				durationFFmpeg(t, append(args, file)...)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			raw, err := ReadLocalMediaProbe(ctx, file, false)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Streams []json.RawMessage `json:"streams"`
				Format  struct {
					Name string `json:"format_name"`
				} `json:"format"`
			}
			if json.Unmarshal(raw, &doc) != nil || len(doc.Streams) == 0 || !strings.Contains(doc.Format.Name, tc.format) {
				t.Fatalf("supported fixed file no longer probes: %s", raw)
			}
			info, err := probe(ctx, file)
			if err != nil {
				t.Fatal(err)
			}
			format := info.metadata["probe"].(map[string]any)["format"].(map[string]any)
			if _, private := format["filename"]; private {
				t.Fatal("private probe path entered public metadata")
			}
		})
	}
}

func TestLocalMediaProbeRejectsExternalPlaylistsWithoutNetwork(t *testing.T) {
	localMediaPolicyTools(t)
	var requests atomic.Int64
	lure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusGone)
	}))
	defer lure.Close()
	for _, tc := range []struct{ name, body string }{
		{"hls", "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\n" + lure.URL + "/segment.ts\n#EXT-X-ENDLIST\n"},
		{"concat", "ffconcat version 1.0\nfile '" + lure.URL + "/source.mp4'\n"},
		{"dash", fmt.Sprintf(`<?xml version="1.0"?><MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT1S"><Period><AdaptationSet><Representation id="v" bandwidth="1000"><BaseURL>%s/source.mp4</BaseURL></Representation></AdaptationSet></Period></MPD>`, lure.URL)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "upload-without-extension")
			if err := os.WriteFile(file, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if raw, err := ReadLocalMediaProbe(ctx, file, false); err == nil || raw != nil {
				t.Fatalf("external-resource container accepted: %s", raw)
			}
			if requests.Load() != 0 {
				t.Fatalf("media probe made %d network requests", requests.Load())
			}
		})
	}
}
