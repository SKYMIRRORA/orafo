package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const ugcLipsyncEngine = "musetalk-v15-cpu-opencv-v1"

var ugcLipsyncOfficialFiles = map[string]string{
	"musetalk.json":                    "5b6923aee04d71692e0e9846c471e0a4ea07a4f686d39545e472bd4ba17e1b47",
	"unet.pth":                         "7ebf6c98c181e20838e4c0054e96e944ac60d5d692cc01db42839fe11b787007",
	"vae/config.json":                  "92d3dfb746fca211a2c9e019e285f8597412211728dce3c5bcf4eda0f2d62e7e",
	"vae/diffusion_pytorch_model.bin":  "1b4889b6b1d4ce7ae320a02dedaeff1780ad77d415ea0d744b476155c6377ddc",
	"whisper/config.json":              "ffdccec4f3211f4c63310f2b7098f309fe70f3952cedc5e4d11e43f5b2379b98",
	"whisper/pytorch_model.bin":        "9607f98a2b22d9e229ae43c52ecea79dcede9e0c5cfae67e8da6eda86d8aac1d",
	"whisper/preprocessor_config.json": "9b5cd03a36fbb8a627c64d98a5b5b126ead95a77720723944487311f0110b666",
}

type ugcLipsyncProfile struct {
	videoEnhancementProfile
	Python, Script string
}

func UgcLipsyncConfigFromEnv() UgcLipsyncConfig {
	return UgcLipsyncConfig{FFmpeg: os.Getenv("FFMPEG_PATH"), FFprobe: os.Getenv("FFPROBE_PATH"), Limiter: os.Getenv("ORAFO_UGC_LIPSYNC_PRLIMIT"), Python: os.Getenv("ORAFO_UGC_LIPSYNC_PYTHON"), Script: os.Getenv("ORAFO_UGC_LIPSYNC_SCRIPT"), Models: os.Getenv("ORAFO_UGC_LIPSYNC_MODELS")}
}

var ugcLipsyncReadyCache struct {
	sync.Mutex
	digest string
	at     time.Time
	err    error
}

func ugcLipsyncLargeHash(ctx context.Context, path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 4<<30 {
		return "", domain.E("capability_unavailable", "口型引擎文件无效")
	}
	// Reuse the bounded context-aware hasher for files below its 1GiB bound;
	// larger official UNet weights are streamed rather than read into memory.
	if st.Size() <= 1<<30 {
		return videoEnhancementFileHash(ctx, path)
	}
	return ugcLipsyncStreamHash(ctx, f)
}
func (c UgcLipsyncConfig) profile(ctx context.Context) (ugcLipsyncProfile, error) {
	var p ugcLipsyncProfile
	var e error
	p.Engine = ugcLipsyncEngine
	if runtime.GOOS != "linux" {
		return p, domain.E("capability_unavailable", "口型同步需要配置Linux本地MuseTalk CPU引擎")
	}
	if !filepath.IsAbs(c.Script) || !filepath.IsAbs(c.Models) || !filepath.IsAbs(c.Python) {
		return p, domain.E("capability_unavailable", "尚未安装本地MuseTalk口型引擎与官方权重")
	}
	for _, entry := range []struct {
		value, fallback string
		target          *string
	}{{c.FFmpeg, "ffmpeg", &p.FFmpeg}, {c.FFprobe, "ffprobe", &p.FFprobe}, {c.Limiter, "prlimit", &p.Limiter}, {c.Python, "", &p.Python}} {
		if *entry.target, e = videoEnhancementExecutable(entry.value, entry.fallback); e != nil {
			return p, e
		}
	}
	p.Script = c.Script
	p.Models = c.Models
	real, e := filepath.EvalSymlinks(p.Models)
	if e != nil || real != filepath.Clean(p.Models) {
		return p, domain.E("capability_unavailable", "口型权重目录不可用或经过符号链接")
	}
	files := []string{p.Python, p.Script, p.FFmpeg, p.FFprobe, p.Limiter, filepath.Join(filepath.Dir(p.Script), "runtime_manifest.py"), p.Script + ".runtime.json"}
	for _, name := range []string{"musetalk.json", "unet.pth", "vae/config.json", "vae/diffusion_pytorch_model.bin", "whisper/config.json", "whisper/pytorch_model.bin", "whisper/preprocessor_config.json"} {
		path := filepath.Join(p.Models, filepath.FromSlash(name))
		st, er := os.Lstat(path)
		real, resolveErr := filepath.EvalSymlinks(path)
		if er != nil || resolveErr != nil || real != filepath.Clean(path) || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
			return p, domain.E("capability_unavailable", "口型同步缺少完整官方权重")
		}
		files = append(files, path)
	}
	sort.Strings(files)
	parts := []string{p.Engine}
	for _, path := range files {
		sum, er := ugcLipsyncLargeHash(ctx, path)
		if er != nil {
			return p, domain.E("capability_unavailable", "口型引擎或权重SHA无法核对")
		}
		if relative, er := filepath.Rel(p.Models, path); er == nil {
			if want := ugcLipsyncOfficialFiles[filepath.ToSlash(relative)]; want != "" && sum != want {
				return p, domain.E("capability_unavailable", "口型模型与冻结的官方MuseTalk版本不一致")
			}
		}
		parts = append(parts, filepath.Base(path)+":"+sum)
	}
	p.Digest = referenceSHA([]byte(strings.Join(parts, "\n")))
	ugcLipsyncReadyCache.Lock()
	defer ugcLipsyncReadyCache.Unlock()
	if ugcLipsyncReadyCache.digest == p.Digest && time.Since(ugcLipsyncReadyCache.at) < 5*time.Minute {
		return p, ugcLipsyncReadyCache.err
	}
	// A cold readiness probe loads the same multi-gigabyte neural models as an
	// execution. Share its admission slot so polling cannot double memory use.
	select {
	case ugcLipsyncSlots <- struct{}{}:
		defer func() { <-ugcLipsyncSlots }()
	default:
		return p, domain.E("capability_unavailable", "本地口型引擎正在处理原任务，请稍后重新检查")
	}
	run, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "orafo-lipsync-ready-")
	if e != nil {
		return p, e
	}
	defer os.RemoveAll(dir)
	raw, e := ugcLipsyncRun(run, p, dir, p.Python, []string{p.Script, "--models", p.Models, "--check"})
	var result struct {
		Engine string `json:"engine"`
		Neural bool   `json:"neuralCheck"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if e == nil && (json.Unmarshal(raw, &result) != nil || result.Engine != p.Engine || !result.Neural || result.Width != 256 || result.Height != 256) {
		e = domain.E("capability_unavailable", "口型模型真实推理自检未返回完整结果")
	}
	if e != nil {
		e = domain.E("capability_unavailable", "本地口型引擎真实推理自检未通过，请检查权重、Python依赖和资源")
	}
	ugcLipsyncReadyCache.digest = p.Digest
	ugcLipsyncReadyCache.at = time.Now()
	ugcLipsyncReadyCache.err = e
	if e != nil {
		ugcLipsyncReadyCache.at = time.Now().Add(-5*time.Minute + 5*time.Second)
	}
	return p, e
}
func UgcLipsyncCapabilities(ctx context.Context, c UgcLipsyncConfig) UgcLipsyncCapability {
	p, e := c.profile(ctx)
	out := UgcLipsyncCapability{Available: e == nil, Reason: "", Engine: ugcLipsyncEngine, Execution: "local-media-operation", Limits: map[string]int64{"maxInputBytes": 100 << 20, "maxDurationMs": 10000, "maxInputPixels": 921600, "maxFrames": 300, "wallSeconds": 600, "maxOutputBytes": 100 << 20}}
	if p.Engine != "" {
		out.Engine = p.Engine
	}
	if e != nil {
		if de, ok := e.(*domain.Error); ok {
			out.Reason = de.Message
		} else {
			out.Reason = "本地口型引擎暂不可用"
		}
	}
	return out
}
func ugcLipsyncStreamHash(ctx context.Context, r io.Reader) (string, error) {
	h := sha256.New()
	buf := make([]byte, 128<<10)
	for {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		n, e := r.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
