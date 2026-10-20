package media

import (
	"context"
	"fmt"
	"sync"
	"time"

	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

const waveformCacheBudget = 64 << 20
const waveformCacheEntries = 16
const waveformRequestTimeout = 60 * time.Second

type waveformData struct {
	streams  []domain.WaveformAudioStream
	selected *int
	channels int
	samples  int64
	peaks    []float32 // bin-major, then channel, then min/max; only base bins retained
	silent   bool
}
type waveformCacheEntry struct {
	data  *waveformData
	at    time.Time
	bytes int64
}
type WaveformService struct {
	authorize  func(context.Context, data.Principal, string) (domain.Row, error)
	resolve    func(context.Context, data.Principal, string) (string, error)
	mu         sync.Mutex
	active     map[string]bool
	cache      map[string]waveformCacheEntry
	cacheBytes int64
	profile    domain.WaveformAlgorithmInfo
}

func NewWaveformService(store *data.Store, a *assets.Service) *WaveformService {
	return &WaveformService{authorize: store.Asset, resolve: a.Resolve, active: map[string]bool{}, cache: map[string]waveformCacheEntry{}}
}
func (s *WaveformService) enter(owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active[owner] || len(s.active) >= 2 {
		return domain.E("waveform_busy", "波形正在读取，请稍后重试")
	}
	s.active[owner] = true
	return nil
}
func (s *WaveformService) leave(owner string) { s.mu.Lock(); delete(s.active, owner); s.mu.Unlock() }
func (s *WaveformService) check(ctx context.Context, p data.Principal, want domain.WaveformSource) error {
	a, e := s.authorize(ctx, p, want.AssetID)
	if e != nil {
		return e
	}
	if domain.String(a, "workspace_id") != p.WorkspaceID || domain.String(a, "sha256") != want.SHA256 || domain.Number(a, "size") != float64(want.Size) {
		return domain.E("waveform_source_changed", "素材原件身份已变化，请重新读取素材")
	}
	return ctx.Err()
}
func (s *WaveformService) algorithm(ctx context.Context) (domain.WaveformAlgorithmInfo, error) {
	s.mu.Lock()
	cached := s.profile
	s.mu.Unlock()
	if cached.ID != "" {
		return cached, nil
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	a, e := probeCommand(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-version")
	if e != nil {
		return cached, domain.E("waveform_unavailable", "波形解码器暂不可用")
	}
	b, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-version")
	if e != nil {
		return cached, domain.E("waveform_unavailable", "媒体探测器暂不可用")
	}
	cached = domain.WaveformAlgorithmInfo{ID: domain.WaveformAlgorithm, SampleRate: domain.WaveformSampleRate, BaseSamplesPerBin: domain.WaveformBaseSamples, FFmpegBuildDigest: domain.RenderDigest(string(a)), FFprobeBuildDigest: domain.RenderDigest(string(b))}
	s.mu.Lock()
	s.profile = cached
	s.mu.Unlock()
	return cached, nil
}
func (s *WaveformService) cached(key string) *waveformData {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.cache {
		if time.Since(v.at) >= 15*time.Minute {
			s.cacheBytes -= v.bytes
			delete(s.cache, k)
		}
	}
	if v, ok := s.cache[key]; ok {
		return v.data
	}
	return nil
}
func (s *WaveformService) remember(key string, d *waveformData) {
	// Charge capacity, not length: append growth is retained in the cached slice.
	n := int64(cap(d.peaks))*4 + 4096
	if n > waveformCacheBudget {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.cache[key]; exists {
		return
	}
	for len(s.cache) >= waveformCacheEntries || s.cacheBytes+n > waveformCacheBudget {
		oldKey := ""
		var oldest time.Time
		for k, v := range s.cache {
			if oldKey == "" || v.at.Before(oldest) {
				oldKey, oldest = k, v.at
			}
		}
		if oldKey == "" {
			return
		}
		s.cacheBytes -= s.cache[oldKey].bytes
		delete(s.cache, oldKey)
	}
	s.cache[key] = waveformCacheEntry{d, time.Now(), n}
	s.cacheBytes += n
}
func (s *WaveformService) Read(ctx context.Context, p data.Principal, q domain.WaveformRequest) (domain.WaveformResponse, error) {
	var out domain.WaveformResponse
	if e := q.Validate(); e != nil {
		return out, e
	}
	ctx, done := context.WithTimeout(ctx, waveformRequestTimeout)
	defer done()
	owner := p.WorkspaceID + ":" + p.UserID
	if e := s.enter(owner); e != nil {
		return out, e
	}
	defer s.leave(owner)
	if e := s.check(ctx, p, q.Source); e != nil {
		return out, e
	}
	algorithm, e := s.algorithm(ctx)
	if e != nil {
		return out, e
	}
	selector := "first"
	if q.StreamIndex != nil {
		selector = fmt.Sprint(*q.StreamIndex)
	}
	key := owner + ":" + q.Source.AssetID + ":" + q.Source.SHA256 + fmt.Sprintf(":%d:%s:", q.Source.Size, selector) + domain.RenderDigest(algorithm)
	d := s.cached(key)
	fresh := d == nil
	if fresh {
		file, err := s.resolve(ctx, p, q.Source.AssetID)
		if err != nil {
			return out, err
		}
		// Resolve authenticates too; recheck metadata and actual bytes against the
		// caller's immutable identity before probing. No metadata-only acceptance.
		hash, size, err := objectstore.HashFileContext(ctx, file)
		if err != nil {
			return out, domain.E("waveform_unavailable", "素材原件暂时无法读取")
		}
		if hash != q.Source.SHA256 || size != q.Source.Size {
			return out, domain.E("waveform_source_changed", "素材原件校验未通过")
		}
		d, err = decodeWaveform(ctx, file, q.StreamIndex)
		if err != nil {
			return out, err
		}
		hash, size, err = objectstore.HashFileContext(ctx, file)
		if err != nil {
			return out, domain.E("waveform_unavailable", "素材原件暂时无法复核")
		}
		if hash != q.Source.SHA256 || size != q.Source.Size {
			return out, domain.E("waveform_source_changed", "素材原件在读取期间发生变化")
		}
	}
	out = waveformWindow(p, q, algorithm, d)
	// Revocation or replacement during a slow decode/cache read cannot release peaks.
	if e = s.check(ctx, p, q.Source); e != nil {
		return domain.WaveformResponse{}, e
	}
	if fresh {
		s.remember(key, d)
	}
	return out, nil
}
func waveformWindow(p data.Principal, q domain.WaveformRequest, a domain.WaveformAlgorithmInfo, d *waveformData) domain.WaveformResponse {
	r := domain.WaveformResponse{SchemaVersion: 1, Kind: "asset-waveform", Scope: domain.WaveformScope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}, Source: q.Source, Algorithm: a, State: "no-audio", AudioStreams: append([]domain.WaveformAudioStream{}, d.streams...), StreamIndex: d.selected, ChannelCount: d.channels, SampleCount: d.samples, Levels: []domain.WaveformLevel{}, Window: domain.WaveformWindow{Level: q.Level, StartBin: q.StartBin}, Channels: []domain.WaveformChannel{}}
	if d.selected == nil {
		return r
	}
	r.State = "ready"
	if d.silent {
		r.State = "silent"
	}
	for level := 0; level <= domain.WaveformMaxLevel; level++ {
		samples := domain.WaveformBaseSamples << level
		r.Levels = append(r.Levels, domain.WaveformLevel{Level: level, SamplesPerBin: samples, BinCount: int((d.samples + int64(samples) - 1) / int64(samples))})
	}
	span := int64(domain.WaveformBaseSamples << q.Level)
	start := min(int64(q.StartBin)*span, d.samples)
	end := min(start+int64(q.BinCount)*span, d.samples)
	r.Window.StartSample = start
	r.Window.EndSampleExclusive = end
	r.Window.BinCount = int((end - start + span - 1) / span)
	for ch := 0; ch < d.channels; ch++ {
		c := domain.WaveformChannel{Index: ch, Min: make([]float32, 0, r.Window.BinCount), Max: make([]float32, 0, r.Window.BinCount)}
		for sample := start; sample < end; sample += span {
			first := int(sample / domain.WaveformBaseSamples)
			last := int((min(sample+span, end) + domain.WaveformBaseSamples - 1) / domain.WaveformBaseSamples)
			lo, hi := d.peaks[(first*d.channels+ch)*2], d.peaks[(first*d.channels+ch)*2+1]
			for bin := first + 1; bin < last; bin++ {
				at := (bin*d.channels + ch) * 2
				lo = min(lo, d.peaks[at])
				hi = max(hi, d.peaks[at+1])
			}
			c.Min = append(c.Min, lo)
			c.Max = append(c.Max, hi)
		}
		r.Channels = append(r.Channels, c)
	}
	return r
}
