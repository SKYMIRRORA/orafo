package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type MethodAudioFactsV1 struct {
	DecodedSamples int64  `json:"decodedSamples"`
	SampleRate     int    `json:"sampleRate"`
	PCM_SHA256     string `json:"pcmSHA256"`
}
type methodPCMWriter struct {
	n int64
	h hash.Hash
}

func (w *methodPCMWriter) Write(p []byte) (int, error) {
	if w.n+int64(len(p)) > 86400000 {
		return 0, errors.New("decoded audio exceeds thirty minutes")
	}
	w.n += int64(len(p))
	return w.h.Write(p)
}

// Full decode of authorized immutable bytes; no playlist, URL or referenced
// source is allowed. Count canonical PCM instead of trusting a duration tag.
func CheckMethodAudioBytes(ctx context.Context, raw []byte, durationMS int64) (MethodAudioFactsV1, error) {
	var out MethodAudioFactsV1
	if len(raw) < 1 || len(raw) > 256<<20 || durationMS < 1 || durationMS > 1800000 {
		return out, domain.E("method_candidate_invalid", "声音大小或时长超出可核验范围")
	}
	dir, e := os.MkdirTemp("", "orafo-method-audio-")
	if e != nil {
		return out, e
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "candidate.bin")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		return out, e
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	w := &methodPCMWriter{h: sha256.New()}
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-v", "error", "-xerror", "-err_detect", "explode", "-protocol_whitelist", "file,pipe", "-format_whitelist", "wav,mp3,flac,ogg", "-i", file, "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "24000", "-f", "s16le", "pipe:1")
	cmd.Stdout = w
	cmd.Stderr = io.Discard
	if e = cmd.Run(); e != nil || w.n < 2 || w.n%2 != 0 {
		return out, domain.E("method_candidate_invalid", "原声音无法完整解码")
	}
	ms := w.n / 48
	diff := ms - durationMS
	if diff < 0 {
		diff = -diff
	}
	if diff > 1 {
		return out, domain.E("method_candidate_invalid", "实测声音样本数与登记时长不一致")
	}
	return MethodAudioFactsV1{DecodedSamples: w.n / 2, SampleRate: 24000, PCM_SHA256: hex.EncodeToString(w.h.Sum(nil))}, nil
}
