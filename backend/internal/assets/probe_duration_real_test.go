package assets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func durationRealStore(t *testing.T) (*Service, data.Principal, domain.Project) {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("real duration tests require their own ORAFO_TEST_DATABASE_URL")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "duration_" + strings.ReplaceAll(domain.ID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	session, err := store.Setup(ctx, "Duration probe", "duration-private-test-password")
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.CreateProject(ctx, session.Principal, "Container duration", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	return &Service{Store: store, Root: t.TempDir()}, session.Principal, project
}

func durationFFmpeg(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	bin := os.Getenv("FFMPEG_PATH")
	if bin == "" {
		bin = "ffmpeg"
	}
	if b, err := exec.CommandContext(ctx, bin, append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, b)
	}
}

func TestProbeDurationRealMedia(t *testing.T) {
	if os.Getenv("ORAFO_MEDIA_DURATION_REAL") != "1" {
		t.Skip("set ORAFO_MEDIA_DURATION_REAL=1 for real FFmpeg and private PostgreSQL")
	}
	svc, principal, project := durationRealStore(t)
	root := t.TempDir()
	audio := []string{"-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo"}
	video := []string{"-f", "lavfi", "-i", "color=c=red:s=32x24:r=25:d=1"}
	for _, tc := range []struct {
		name, ext, mime string
		args            []string
		want            int64
		video           bool
	}{
		{"wav-1001", ".wav", "audio/wav", append(append([]string{}, audio...), "-af", "atrim=end_sample=48048", "-c:a", "pcm_s24le"), 1001, false},
		{"wav-fractional-sample", ".wav", "audio/wav", append(append([]string{}, audio...), "-af", "atrim=end_sample=48049", "-c:a", "pcm_s16le"), 1001, false},
		{"flac-1001", ".flac", "audio/flac", append(append([]string{}, audio...), "-af", "atrim=end_sample=48048", "-c:a", "flac"), 1001, false},
		{"mp3-padding", ".mp3", "audio/mpeg", append(append([]string{}, audio...), "-af", "atrim=end_sample=48048", "-c:a", "libmp3lame"), -1, false},
		{"ogg-1001", ".ogg", "audio/ogg", append(append([]string{}, audio...), "-af", "atrim=end_sample=48048", "-c:a", "libvorbis"), 1001, false},
		{"webm-opus-padding", ".webm", "audio/webm", append(append([]string{}, audio...), "-af", "atrim=end_sample=48048", "-c:a", "libopus"), -1, false},
		{"video-ntsc-timebase", ".mp4", "video/mp4", []string{"-f", "lavfi", "-i", "color=c=red:s=32x24:r=30000/1001", "-frames:v", "30", "-c:v", "mpeg4", "-video_track_timescale", "30000"}, 1001, true},
		{"video-vfr", ".mp4", "video/mp4", []string{"-f", "lavfi", "-i", "color=c=red:s=32x24:r=1000:d=0.501", "-vf", "select='eq(n,0)+eq(n,41)+eq(n,102)+eq(n,250)+eq(n,500)'", "-fps_mode", "vfr", "-c:v", "libx264", "-bf", "0", "-video_track_timescale", "1000"}, 501, true},
		{"av-audio-tail", ".mp4", "video/mp4", append(append(append([]string{}, video...), audio...), "-af", "atrim=end_sample=60096", "-c:v", "mpeg4", "-c:a", "aac"), 1252, true},
		{"av-video-tail", ".mp4", "video/mp4", []string{"-f", "lavfi", "-i", "color=c=red:s=32x24:r=25:d=1.2", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-af", "atrim=end_sample=48048", "-c:v", "mpeg4", "-c:a", "aac"}, 1200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(root, tc.name+tc.ext)
			durationFFmpeg(t, append(tc.args, file)...)
			info, err := probe(context.Background(), file)
			if err != nil {
				t.Fatal(err)
			}
			doc := info.metadata["probe"].(map[string]any)
			format := doc["format"].(map[string]any)
			raw := format["duration"].(string)
			// Independent exact rational oracle for real ffprobe's decimal string.
			seconds, ok := new(big.Rat).SetString(raw)
			if !ok || seconds.Sign() <= 0 {
				t.Fatalf("unknown real duration %q", raw)
			}
			millis := new(big.Rat).Mul(seconds, big.NewRat(1000, 1))
			want := new(big.Int).Quo(millis.Num(), millis.Denom()).Int64()
			if tc.want >= 0 && want != tc.want {
				t.Fatalf("fixture changed: format=%s exact=%d want=%d", raw, want, tc.want)
			}
			if info.duration != want {
				t.Fatalf("container duration got=%d want=%d from %s", info.duration, want, raw)
			}
			if info.mime != tc.mime || tc.video && (info.width != 32 || info.height != 24) || !tc.video && (info.width != 0 || info.height != 0) {
				t.Fatalf("MIME/geometry changed: %+v", info)
			}
			if _, ok := format["filename"]; ok {
				t.Fatal("private probe path leaked into metadata")
			}
			if tc.name == "video-vfr" {
				bin := os.Getenv("FFPROBE_PATH")
				if bin == "" {
					bin = "ffprobe"
				}
				frames, err := exec.Command(bin, "-v", "error", "-select_streams", "v:0", "-show_frames", "-show_entries", "frame=best_effort_timestamp_time", "-of", "json", file).Output()
				if err != nil {
					t.Fatal(err)
				}
				var times struct {
					Frames []struct {
						Time string `json:"best_effort_timestamp_time"`
					} `json:"frames"`
				}
				if err = json.Unmarshal(frames, &times); err != nil {
					t.Fatal(err)
				}
				wantTimes := []string{"0.000000", "0.041000", "0.102000", "0.250000", "0.500000"}
				if len(times.Frames) != len(wantTimes) {
					t.Fatalf("VFR frames changed: %s", frames)
				}
				for i, frame := range times.Frames {
					if frame.Time != wantTimes[i] {
						t.Fatalf("VFR timestamps changed: %s", frames)
					}
				}
				t.Logf("verified variable frame timestamps: %s", frames)
			}
			f, err := os.Open(file)
			if err != nil {
				t.Fatal(err)
			}
			asset, _, err := svc.Register(context.Background(), principal, project.ID, "", filepath.Base(file), tc.mime, f)
			f.Close()
			if tc.mime == "audio/ogg" {
				// Existing generic sniffing rejects application/ogg before probe.
				// This duration fix preserves that admission rule; probe still has
				// its existing audio/ogg metadata policy when called directly.
				var rejected *domain.Error
				if !errors.As(err, &rejected) || rejected.Code != "unsupported_format" {
					t.Fatalf("OGG admission unexpectedly changed: %+v %v", asset, err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				stored, err := svc.Store.Asset(context.Background(), principal, asset.ID)
				if err != nil || asset.DurationMs != want || int64(domain.Number(stored, "duration_ms")) != want || asset.MimeType != tc.mime {
					t.Fatalf("registered duration/MIME mismatch: asset=%+v stored=%v err=%v", asset, stored, err)
				}
			}
			proof, _ := json.Marshal(domain.Row{"name": tc.name, "durationMs": want, "metadata": info.metadata})
			t.Log(string(proof))
			if out := os.Getenv("ORAFO_MEDIA_DURATION_EVIDENCE_DIR"); out != "" {
				if err = os.WriteFile(filepath.Join(out, tc.name+".json"), proof, 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	// Images keep their own decoder path and zero duration, even when ffprobe
	// cannot be started. This also covers the real asset registration boundary.
	t.Run("image-bypasses-probe", func(t *testing.T) {
		t.Setenv("FFPROBE_PATH", filepath.Join(root, "must-not-run"))
		var body bytes.Buffer
		if err := png.Encode(&body, image.NewRGBA(image.Rect(0, 0, 8, 6))); err != nil {
			t.Fatal(err)
		}
		asset, _, err := svc.Register(context.Background(), principal, project.ID, "", "image.png", "image/png", &body)
		if err != nil || asset.DurationMs != 0 || asset.MimeType != "image/png" || asset.Width != 8 || asset.Height != 6 {
			t.Fatalf("image import changed: %+v %v", asset, err)
		}
	})
}
