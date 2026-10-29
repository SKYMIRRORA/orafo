package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"orafo/internal/domain"
)

func VideoEnhancementConfigFromEnv() VideoEnhancementConfig {
	return VideoEnhancementConfig{FFmpeg: os.Getenv("FFMPEG_PATH"), FFprobe: os.Getenv("FFPROBE_PATH"), Limiter: os.Getenv("ORAFO_VIDEO_ENHANCEMENT_PRLIMIT"), RIFEBinary: os.Getenv("ORAFO_VIDEO_RIFE_BIN"), RIFEModels: os.Getenv("ORAFO_VIDEO_RIFE_MODELS"), UpscaleBinary: os.Getenv("ORAFO_VIDEO_ESRGAN_BIN"), UpscaleModels: os.Getenv("ORAFO_VIDEO_ESRGAN_MODELS"), UpscaleModel: os.Getenv("ORAFO_VIDEO_ESRGAN_MODEL")}
}

type videoEnhancementProfile struct {
	FFmpeg, FFprobe, Limiter, Binary, Models, Model, Engine, Digest string
}

func videoEnhancementFileHash(ctx context.Context, file string) (string, error) {
	f, e := os.Open(file)
	if e != nil {
		return "", e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 1<<30 {
		return "", domain.E("capability_unavailable", "视频处理程序或模型文件无效")
	}
	h := sha256.New()
	buf := make([]byte, 64<<10)
	for {
		if e = ctx.Err(); e != nil {
			return "", e
		}
		n, er := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return "", er
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func videoEnhancementExecutable(value, fallback string) (string, error) {
	if value == "" {
		value = fallback
	}
	p, e := exec.LookPath(value)
	if e != nil {
		return "", domain.E("capability_unavailable", "视频处理所需程序尚未配置")
	}
	p, e = filepath.Abs(p)
	if e != nil {
		return "", e
	}
	return p, nil
}

func (c VideoEnhancementConfig) profile(ctx context.Context, kind string) (videoEnhancementProfile, error) {
	var p videoEnhancementProfile
	if runtime.GOOS != "linux" {
		return p, domain.E("capability_unavailable", "本地AI视频处理需要带进程资源限制的Linux工作环境")
	}
	var e error
	if p.FFmpeg, e = videoEnhancementExecutable(c.FFmpeg, "ffmpeg"); e != nil {
		return p, e
	}
	if p.FFprobe, e = videoEnhancementExecutable(c.FFprobe, "ffprobe"); e != nil {
		return p, e
	}
	if p.Limiter, e = videoEnhancementExecutable(c.Limiter, "prlimit"); e != nil {
		return p, e
	}
	if kind == VideoSmoothing {
		p.Binary = c.RIFEBinary
		p.Models = c.RIFEModels
		p.Engine = "rife-ncnn-vulkan"
	} else if kind == VideoUpscaler {
		p.Binary = c.UpscaleBinary
		p.Models = c.UpscaleModels
		p.Model = c.UpscaleModel
		p.Engine = "realesrgan-ncnn-vulkan"
		if p.Model == "" {
			p.Model = "realesr-animevideov3"
		}
		if p.Model != "realesr-animevideov3" {
			return p, domain.E("capability_unavailable", "当前视频超分配置仅支持明确提供2/4倍权重的realesr-animevideov3")
		}
	} else {
		return p, domain.E("invalid_argument", "视频处理类型无效")
	}
	if !filepath.IsAbs(p.Binary) || !filepath.IsAbs(p.Models) {
		return p, domain.E("capability_unavailable", "AI视频引擎与权重目录尚未配置")
	}
	if p.Binary, e = videoEnhancementExecutable(p.Binary, ""); e != nil {
		return p, e
	}
	info, e := os.Lstat(p.Models)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return p, domain.E("capability_unavailable", "AI视频模型目录不可用")
	}
	entries, e := os.ReadDir(p.Models)
	if e != nil || len(entries) > 64 {
		return p, domain.E("capability_unavailable", "AI视频模型清单无效")
	}
	files := []string{p.FFmpeg, p.FFprobe, p.Limiter, p.Binary}
	param, binary := false, false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := filepath.Ext(entry.Name())
		if ext != ".bin" && ext != ".param" {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return p, domain.E("capability_unavailable", "AI模型不能使用符号链接")
		}
		files = append(files, filepath.Join(p.Models, entry.Name()))
		param = param || ext == ".param"
		binary = binary || ext == ".bin"
	}
	if !param || !binary {
		return p, domain.E("capability_unavailable", "AI视频模型权重不完整")
	}
	if kind == VideoSmoothing {
		// The upstream RIFE CLI selects the v4 network implementation from the
		// model directory name; arbitrary renamed directories are not equivalent.
		if filepath.Base(p.Models) != "rife-v4" && filepath.Base(p.Models) != "rife-v4.6" {
			return p, domain.E("capability_unavailable", "RIFE模型目录需保留rife-v4或rife-v4.6原名")
		}
		for _, name := range []string{"flownet.param", "flownet.bin"} {
			if st, er := os.Lstat(filepath.Join(p.Models, name)); er != nil || !st.Mode().IsRegular() {
				return p, domain.E("capability_unavailable", "RIFE缺少实际必需的flownet.param或flownet.bin权重")
			}
		}
	}
	if kind == VideoUpscaler {
		for _, scale := range []string{"2", "4"} {
			for _, ext := range []string{".param", ".bin"} {
				f := filepath.Join(p.Models, p.Model+"-x"+scale+ext)
				if st, er := os.Lstat(f); er != nil || !st.Mode().IsRegular() {
					return p, domain.E("capability_unavailable", "视频超分缺少2倍或4倍模型权重")
				}
			}
		}
	}
	sort.Strings(files)
	hashes := []string{p.Engine, p.Model}
	for _, f := range files {
		sum, er := videoEnhancementFileHash(ctx, f)
		if er != nil {
			return p, domain.E("capability_unavailable", "AI视频处理程序或权重无法校验")
		}
		hashes = append(hashes, filepath.Base(f)+":"+sum)
	}
	p.Digest = referenceSHA([]byte(strings.Join(hashes, "\n")))
	// A valid filename/hash does not prove that the executable and dynamic
	// dependencies can launch. Upstream help may return -1 (POSIX status 255).
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd, er := videoEnhancementCommand(probe, p.Limiter, p.Binary, []string{"-h"})
	if er != nil {
		return p, er
	}
	cmd.Env = append(referenceEnvironment(os.TempDir()), "LP_NUM_THREADS=2")
	out := &boundedOutput{limit: 32 << 10}
	cmd.Stdout = out
	cmd.Stderr = out
	er = cmd.Run()
	if probe.Err() != nil || (!strings.Contains(out.String(), "Usage:") && !strings.Contains(out.String(), "usage:")) {
		return p, domain.E("capability_unavailable", "AI视频引擎无法启动，请核对程序、动态库和驱动")
	}
	if er != nil {
		if exit, ok := er.(*exec.ExitError); !ok || (exit.ExitCode() != 1 && exit.ExitCode() != 255) {
			return p, domain.E("capability_unavailable", "AI视频引擎启动自检失败")
		}
	}
	if er = videoEnhancementReady(ctx, p, kind); er != nil {
		return p, er
	}
	return p, nil
}

func VideoEnhancementCapabilities(ctx context.Context, c VideoEnhancementConfig) []VideoEnhancementCapability {
	items := []VideoEnhancementCapability{}
	for _, kind := range []string{VideoSmoothing, VideoUpscaler} {
		p, e := c.profile(ctx, kind)
		item := VideoEnhancementCapability{ID: kind, Engine: p.Engine, Available: e == nil}
		if e != nil {
			if de, ok := e.(*domain.Error); ok {
				item.Reason = de.Message
			} else {
				item.Reason = "本地AI视频处理暂不可用"
			}
		}
		items = append(items, item)
	}
	return items
}
