package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"math/big"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// This verifier takes an already-authorized object-store path, never a URL or
// a path supplied by a client. It hashes the complete original and streams only
// the selected range's normalized PCM; the existing image loader is not used.
func CheckNarrationSourceFile(ctx context.Context, pin domain.NarrationMethodMediaPinV1, file string) (domain.NarrationMethodAudioProofV1, error) {
	var out domain.NarrationMethodAudioProofV1
	bad := func() (domain.NarrationMethodAudioProofV1, error) {
		if e := ctx.Err(); e != nil {
			return out, e
		}
		return out, domain.E("narration_source_unavailable", "固定音轨无法按原范围完整核验，请保留原记录")
	}
	if !domain.ValidProjectRecipeID(pin.AssetID) || !domain.ValidSHA256(pin.SHA256) || pin.Size < 1 || pin.Size > 4<<30 || pin.StartMS < 0 || pin.EndMS <= pin.StartMS || pin.EndMS-pin.StartMS > 500000 || pin.EndMS > pin.DurationMS || (!strings.HasPrefix(pin.MIMEType, "audio/") && !strings.HasPrefix(pin.MIMEType, "video/")) {
		return bad()
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	match := func() error {
		sum, size, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return e
		}
		if sum != pin.SHA256 || size != pin.Size {
			return errors.New("fixed source bytes changed")
		}
		return nil
	}
	if e := match(); e != nil {
		return bad()
	}
	// A whitelist rejects playlists, image sequences, nested network sources,
	// concat protocols and subtitles even when their stored MIME was falsified.
	input := []string{"-protocol_whitelist", "file,pipe", "-format_whitelist", "wav,mp3,flac,ogg,mov,matroska,webm", "-i", file}
	args := append([]string{"-v", "error"}, input...)
	args = append(args, "-select_streams", "a:0", "-show_streams", "-of", "json")
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), args...)
	if e != nil {
		return bad()
	}
	var result struct {
		Streams []struct {
			Codec      string `json:"codec_name"`
			Type       string `json:"codec_type"`
			Start      *int64 `json:"start_pts"`
			Duration   *int64 `json:"duration_ts"`
			Timebase   string `json:"time_base"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
		} `json:"streams"`
	}
	if e = json.Unmarshal(raw, &result); e != nil || len(result.Streams) != 1 {
		return bad()
	}
	s := result.Streams[0]
	rate, e := strconv.Atoi(s.SampleRate)
	tb, ok := new(big.Rat).SetString(s.Timebase)
	if e != nil || !ok || tb.Sign() <= 0 || s.Type != "audio" || s.Codec == "" || s.Start != nil && *s.Start != 0 || s.Duration == nil || *s.Duration <= 0 || rate < 1 || rate > 192000 || s.Channels < 1 || s.Channels > 2 {
		return bad()
	}
	streamMS := new(big.Rat).Mul(tb, new(big.Rat).SetInt64(*s.Duration))
	streamMS.Mul(streamMS, new(big.Rat).SetInt64(1000))
	if streamMS.Cmp(new(big.Rat).SetInt64(pin.EndMS)) < 0 {
		return bad()
	}
	w := &narrationPCMWriter{h: sha256.New(), limit: (pin.EndMS - pin.StartMS) * 48}
	args = append([]string{"-nostdin", "-v", "error", "-xerror", "-err_detect", "explode"}, input...)
	filter := "aresample=24000,atrim=start_sample=" + strconv.FormatInt(pin.StartMS*24, 10) + ":end_sample=" + strconv.FormatInt(pin.EndMS*24, 10) + ",asetpts=PTS-STARTPTS"
	args = append(args, "-map", "0:a:0", "-vn", "-sn", "-dn", "-ac", "1", "-af", filter, "-ar", "24000", "-f", "s16le", "pipe:1")
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Stdout, cmd.Stderr = w, io.Discard
	if e = cmd.Run(); e != nil || w.n != w.limit {
		return bad()
	}
	// A file replacement between hashing/probing/decoding cannot acquire a proof.
	if e = match(); e != nil {
		return bad()
	}
	return domain.NarrationMethodAudioProofV1{AssetSHA256: pin.SHA256, Size: pin.Size, StartMS: pin.StartMS, EndMS: pin.EndMS, DecodedSamples: w.n / 2, SampleRate: 24000, PCM_SHA256: hex.EncodeToString(w.h.Sum(nil))}, nil
}

type narrationPCMWriter struct {
	h        hash.Hash
	n, limit int64
}

func (w *narrationPCMWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.limit-w.n {
		return 0, errors.New("selected audio range exceeded")
	}
	w.n += int64(len(p))
	return w.h.Write(p)
}
