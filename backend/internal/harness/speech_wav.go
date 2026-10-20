package harness

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
)

// This is a container correction, never a transcode or a replacement of the
// immutable provider spool/source Asset. Only the observed DashScope PCM header
// sentinel is recognized. A finite oversized length is not evidence of a stream.
const speechWAVRecipe = "dashscope-pcm16-mono-24000-stream-lengths-v1"
const speechWAVStreamRIFF uint32 = 0x7fffffbf
const speechWAVStreamData uint32 = 0x7fffff9b

type speechWAVProof struct {
	SchemaVersion      int    `json:"schemaVersion"`
	Recipe             string `json:"recipe"`
	ReceivedSHA256     string `json:"receivedSHA256"`
	ReceivedBytes      int    `json:"receivedBytes"`
	NormalizedSHA256   string `json:"normalizedSHA256"`
	NormalizedBytes    int    `json:"normalizedBytes"`
	PCMHash            string `json:"pcmSHA256"`
	PCMBytes           int    `json:"pcmBytes"`
	Frames             int    `json:"frames"`
	SampleRate         int    `json:"sampleRate"`
	Channels           int    `json:"channels"`
	BitsPerSample      int    `json:"bitsPerSample"`
	OriginalRIFFLength uint32 `json:"originalRIFFLength"`
	OriginalDataLength uint32 `json:"originalDataLength"`
}

func speechBytesSHA256(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// normalizeSpeechWAV returns the input unchanged unless a precise supported
// streaming PCM header needs correction. An unknown/truncated RIFF never gets
// guessed into a shorter file. Ordinary valid WAVs (including other codecs and
// chunk layouts) are untouched and still pass through the media decoder.
func normalizeSpeechWAV(raw []byte) ([]byte, *speechWAVProof, error) {
	if len(raw) < 4 || string(raw[:4]) != "RIFF" {
		return raw, nil, nil
	}
	bad := func() ([]byte, *speechWAVProof, error) {
		return nil, nil, errors.New("unsupported or incomplete WAV container; original bytes retained")
	}
	if len(raw) < 12 || string(raw[8:12]) != "WAVE" {
		return bad()
	}
	riff := binary.LittleEndian.Uint32(raw[4:8])
	canonical := len(raw) >= 44 && string(raw[12:16]) == "fmt " && binary.LittleEndian.Uint32(raw[16:20]) == 16 && string(raw[36:40]) == "data"
	if uint64(riff)+8 == uint64(len(raw)) {
		// Reject finite data overruns. Valid padding and subsequent RIFF chunks
		// remain untouched; a shorter data chunk is not itself truncation.
		if canonical && uint64(binary.LittleEndian.Uint32(raw[40:44]))+44 > uint64(len(raw)) {
			return bad()
		}
		return raw, nil, nil
	}
	if !canonical || riff != speechWAVStreamRIFF || binary.LittleEndian.Uint32(raw[40:44]) != speechWAVStreamData || len(raw) <= 44 || len(raw) > 100<<20 || (len(raw)-44)%2 != 0 {
		return bad()
	}
	// Closed, observed header shape. No unknown chunks, compressed formats,
	// channel/rate conversion, guessed frame completion, or data padding.
	if binary.LittleEndian.Uint16(raw[20:22]) != 1 || binary.LittleEndian.Uint16(raw[22:24]) != 1 || binary.LittleEndian.Uint32(raw[24:28]) != 24000 || binary.LittleEndian.Uint32(raw[28:32]) != 48000 || binary.LittleEndian.Uint16(raw[32:34]) != 2 || binary.LittleEndian.Uint16(raw[34:36]) != 16 {
		return bad()
	}
	normalized := bytes.Clone(raw)
	binary.LittleEndian.PutUint32(normalized[4:8], uint32(len(normalized)-8))
	binary.LittleEndian.PutUint32(normalized[40:44], uint32(len(normalized)-44))
	proof := &speechWAVProof{SchemaVersion: 1, Recipe: speechWAVRecipe, ReceivedSHA256: speechBytesSHA256(raw), ReceivedBytes: len(raw), NormalizedSHA256: speechBytesSHA256(normalized), NormalizedBytes: len(normalized), PCMHash: speechBytesSHA256(raw[44:]), PCMBytes: len(raw) - 44, Frames: (len(raw) - 44) / 2, SampleRate: 24000, Channels: 1, BitsPerSample: 16, OriginalRIFFLength: riff, OriginalDataLength: speechWAVStreamData}
	return normalized, proof, nil
}

type speechAssemblyWAVProof struct {
	SegmentID     string          `json:"segmentId"`
	SourceAssetID string          `json:"sourceAssetId"`
	Normalization *speechWAVProof `json:"normalization"`
}
