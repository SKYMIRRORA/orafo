package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"orafo/internal/domain"
)

func narrationByteHash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// PrepareNarrationMillisecondWAV copies actual PCM16 mono 24k samples, then adds
// at most 23 zero samples. It does not decode/re-encode, resample, gain or crop.
// Unsupported encodings are rejected, never silently rounded or converted.
func PrepareNarrationMillisecondWAV(original []byte, proof domain.NarrationAudioCandidateV1) ([]byte, domain.NarrationMillisecondPaddingV1, error) {
	var out domain.NarrationMillisecondPaddingV1
	fail := func() ([]byte, domain.NarrationMillisecondPaddingV1, error) {
		return nil, out, domain.E("narration_audio_invalid", "原声音格式或完整样本证明不可核对，未截断或替换原件")
	}
	if _, e := domain.NarrationAudioCandidateDigestV1(proof); e != nil {
		return nil, out, e
	}
	if int64(len(original)) != proof.Bytes || len(original) < 44 || len(original) > 100<<20 || narrationByteHash(original) != proof.SHA256 || string(original[:4]) != "RIFF" || string(original[8:12]) != "WAVE" || uint64(binary.LittleEndian.Uint32(original[4:8]))+8 != uint64(len(original)) {
		return fail()
	}
	var pcm []byte
	foundFmt := false
	for pos := 12; pos < len(original); {
		if len(original)-pos < 8 {
			return fail()
		}
		n := uint64(binary.LittleEndian.Uint32(original[pos+4 : pos+8]))
		end := uint64(pos) + 8 + n
		if end > uint64(len(original)) {
			return fail()
		}
		body := original[pos+8 : int(end)]
		switch string(original[pos : pos+4]) {
		case "fmt ":
			if foundFmt || len(body) < 16 || binary.LittleEndian.Uint16(body[0:2]) != 1 || binary.LittleEndian.Uint16(body[2:4]) != 1 || binary.LittleEndian.Uint32(body[4:8]) != 24000 || binary.LittleEndian.Uint32(body[8:12]) != 48000 || binary.LittleEndian.Uint16(body[12:14]) != 2 || binary.LittleEndian.Uint16(body[14:16]) != 16 {
				return fail()
			}
			foundFmt = true
		case "data":
			if pcm != nil {
				return fail()
			}
			pcm = body
		}
		pos = int(end + n%2)
		if pos > len(original) {
			return fail()
		}
	}
	if !foundFmt || len(pcm) == 0 || len(pcm)%2 != 0 || int64(len(pcm)/2) != proof.Samples || narrationByteHash(pcm) != proof.PCMSHA256 {
		return fail()
	}
	padding := (24 - proof.Samples%24) % 24
	samples := proof.Samples + padding
	wav := make([]byte, 44+int(samples)*2)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], 24000)
	binary.LittleEndian.PutUint32(wav[28:32], 48000)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(samples*2))
	copy(wav[44:], pcm)
	if !bytes.Equal(wav[44:44+len(pcm)], pcm) {
		return fail()
	}
	out = domain.NarrationMillisecondPaddingV1{SchemaVersion: 1, Policy: "copy-original-pcm16-append-0-to-23-zero-samples-v1", OriginalSHA256: proof.SHA256, OriginalPCMSHA256: proof.PCMSHA256, OriginalSamples: proof.Samples, SampleRate: 24000, PaddingSamples: padding, OutputSamples: samples, OutputSHA256: narrationByteHash(wav), OutputPCMSHA256: narrationByteHash(wav[44:]), DurationMS: samples / 24}
	return wav, out, nil
}
