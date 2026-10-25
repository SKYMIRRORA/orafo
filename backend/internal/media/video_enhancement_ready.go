package media

import (
	"context"
	"image"
	"image/png"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type videoEnhancementReadyEntry struct {
	at time.Time
	ok bool
}

var videoEnhancementReadyCache = struct {
	sync.Mutex
	items map[string]videoEnhancementReadyEntry
}{items: map[string]videoEnhancementReadyEntry{}}

// Help alone cannot detect a missing Vulkan device or unusable model weights.
// A bounded 32px inference is cached by exact program+model digest. It is a
// local readiness test, not a user project result or a content-quality claim.
func videoEnhancementReady(ctx context.Context, p videoEnhancementProfile, kind string) error {
	videoEnhancementReadyCache.Lock()
	defer videoEnhancementReadyCache.Unlock()
	if cached, ok := videoEnhancementReadyCache.items[p.Digest]; ok && ((cached.ok && time.Since(cached.at) < 5*time.Minute) || (!cached.ok && time.Since(cached.at) < 5*time.Second)) {
		if cached.ok {
			return nil
		}
		return domain.E("capability_unavailable", "AI视频引擎运行自检未通过，请核对模型、Vulkan设备与驱动")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "orafo-video-ready-*")
	if e != nil {
		return domain.E("capability_unavailable", "AI视频引擎自检空间不可用")
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "input"), filepath.Join(dir, "output")
	if e = os.Mkdir(in, 0700); e != nil {
		return e
	}
	if e = os.Mkdir(out, 0700); e != nil {
		return e
	}
	names := []string{"00000000.png", "00000001.png"}
	if kind == VideoUpscaler {
		names = names[:1]
	}
	for _, name := range names {
		file, er := os.Create(filepath.Join(in, name))
		if er != nil {
			return er
		}
		er = png.Encode(file, image.NewRGBA(image.Rect(0, 0, 32, 32)))
		file.Close()
		if er != nil {
			return er
		}
	}
	op := VideoEnhancementOperation{Kind: kind, Scale: 2}
	target := VideoEnhancementFacts{Width: 64, Height: 64, Frames: 1}
	if kind == VideoSmoothing {
		target.Width = 32
		target.Height = 32
		target.Frames = 4
	}
	_, e = videoEnhancementRun(ctx, p, dir, p.Binary, videoEnhancementEngineArgs(p, op, in, out, target))
	if e == nil {
		_, e = videoEnhancementFrames(out, target)
	}
	videoEnhancementReadyCache.items[p.Digest] = videoEnhancementReadyEntry{at: time.Now(), ok: e == nil}
	if e != nil {
		return domain.E("capability_unavailable", "AI视频引擎实际推理自检未通过，请核对权重、Vulkan设备与驱动")
	}
	return nil
}
