package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"orafo/internal/domain"
	"os/exec"
	"testing"
)

func TestNarrationPaddingRetainsEverySignedSampleAndOnlyAppendsZeroTail(t *testing.T) {
	for _, n := range []int{999, 1000, 1008} {
		pcm := make([]byte, n*2)
		for i := 0; i < n; i++ {
			binary.LittleEndian.PutUint16(pcm[i*2:], uint16(int16((i%65536)-32768)))
		}
		var stdout bytes.Buffer
		cmd := exec.CommandContext(context.Background(), env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-f", "s16le", "-ar", "24000", "-ac", "1", "-i", "pipe:0", "-c:a", "pcm_s16le", "-f", "wav", "pipe:1")
		cmd.Stdin = bytes.NewReader(pcm)
		cmd.Stdout = &stdout
		if e := cmd.Run(); e != nil {
			t.Fatal(e)
		}
		raw := stdout.Bytes()
		// A pipe WAV uses sentinel chunk lengths; resolve lengths only in the test
		// fixture, as a regular saved Asset WAV has finite RIFF/data sizes.
		binary.LittleEndian.PutUint32(raw[4:8], uint32(len(raw)-8))
		pos := 12
		for pos+8 <= len(raw) {
			size := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
			if string(raw[pos:pos+4]) == "data" {
				binary.LittleEndian.PutUint32(raw[pos+4:pos+8], uint32(len(raw)-pos-8))
				break
			}
			pos += 8 + size + size%2
		}
		original := append([]byte{}, raw...)
		proof := domain.NarrationAudioCandidateV1{TakeID: domain.ID(), AssetID: domain.ID(), SHA256: narrationByteHash(raw), Bytes: int64(len(raw)), SampleRate: 24000, Samples: int64(n), PCMSHA256: narrationByteHash(pcm)}
		padded, pin, e := PrepareNarrationMillisecondWAV(raw, proof)
		if e != nil {
			t.Fatal(e)
		}
		var decoded bytes.Buffer
		cmd = exec.CommandContext(context.Background(), env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-f", "wav", "-i", "pipe:0", "-f", "s16le", "-c:a", "pcm_s16le", "pipe:1")
		cmd.Stdin = bytes.NewReader(padded)
		cmd.Stdout = &decoded
		if e = cmd.Run(); e != nil {
			t.Fatal(e)
		}
		want := append(append([]byte{}, pcm...), make([]byte, int(pin.PaddingSamples)*2)...)
		if !bytes.Equal(want, decoded.Bytes()) || !bytes.Equal(raw, original) || pin.PaddingSamples != (24-int64(n)%24)%24 || pin.DurationMS*24 != pin.OutputSamples {
			t.Fatal("original samples changed or hidden tail rounding", pin)
		}
		bad := proof
		bad.PCMSHA256 = narrationByteHash([]byte("other"))
		if _, _, e = PrepareNarrationMillisecondWAV(raw, bad); e == nil {
			t.Fatal("wrong PCM proof accepted")
		}
		raw[len(raw)-1] ^= 1
		if _, _, e = PrepareNarrationMillisecondWAV(raw, proof); e == nil {
			t.Fatal("changed original accepted")
		}
	}
}
