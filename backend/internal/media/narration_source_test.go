package media

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func narrationWAV(t *testing.T) (string, []byte) {
	t.Helper()
	pcm := make([]byte, 24000*4*2)
	for i := 0; i < len(pcm)/2; i++ {
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(int16((i*173)%28000-14000)))
	}
	b := make([]byte, 44+len(pcm))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 24000)
	binary.LittleEndian.PutUint32(b[28:], 48000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(len(pcm)))
	copy(b[44:], pcm)
	file := filepath.Join(t.TempDir(), "original.wav")
	if e := os.WriteFile(file, b, 0600); e != nil {
		t.Fatal(e)
	}
	return file, pcm
}
func narrationPin(t *testing.T, file, mime string) domain.NarrationMethodMediaPinV1 {
	t.Helper()
	sum, n, e := objectstore.HashFileContext(context.Background(), file)
	if e != nil {
		t.Fatal(e)
	}
	return domain.NarrationMethodMediaPinV1{EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: sum, Size: n, MIMEType: mime, DurationMS: 4000, StartMS: 1001, EndMS: 3002}
}
func TestNarrationSourceActualAudioRangeIndependentPCM(t *testing.T) {
	file, pcm := narrationWAV(t)
	pin := narrationPin(t, file, "audio/wav")
	v, e := CheckNarrationSourceFile(context.Background(), pin, file)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(pcm[pin.StartMS*48 : pin.EndMS*48])
	if v.PCM_SHA256 != hex.EncodeToString(h[:]) || v.DecodedSamples != 48024 || v.AssetSHA256 != pin.SHA256 {
		t.Fatal("source ms was not the exact decoded sample range", v)
	}
	// Metadata cannot extend the actual stream and manufacture silence.
	pin.DurationMS = 6000
	pin.EndMS = 5000
	if _, e = CheckNarrationSourceFile(context.Background(), pin, file); e == nil {
		t.Fatal("nonexistent audio accepted")
	}
}
func TestNarrationSourceActualVideoAudioMatchesOriginal(t *testing.T) {
	file, pcm := narrationWAV(t)
	video := filepath.Join(t.TempDir(), "actual.mov")
	cmd := exec.Command(env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=32x32:r=1:d=4", "-i", file, "-map", "0:v:0", "-map", "1:a:0", "-c:v", "png", "-c:a", "pcm_s16le", video)
	if raw, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(raw))
	}
	pin := narrationPin(t, video, "video/quicktime")
	v, e := CheckNarrationSourceFile(context.Background(), pin, video)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(pcm[pin.StartMS*48 : pin.EndMS*48])
	if v.PCM_SHA256 != hex.EncodeToString(h[:]) {
		t.Fatal("video source audio differs", v)
	}
}
func TestNarrationSourceCorruptionCancellationAndNetworkPlaylist(t *testing.T) {
	file, _ := narrationWAV(t)
	pin := narrationPin(t, file, "audio/wav")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := CheckNarrationSourceFile(ctx, pin, file); !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation hidden", e)
	}
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	b[len(b)-1] ^= 1
	if e = os.WriteFile(file, b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = CheckNarrationSourceFile(context.Background(), pin, file); e == nil {
		t.Fatal("corrupt original accepted")
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(500) }))
	defer srv.Close()
	playlist := filepath.Join(t.TempDir(), "original.m3u8")
	raw := "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\n" + srv.URL + "/never.wav\n#EXT-X-ENDLIST\n"
	if e = os.WriteFile(playlist, []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	p := narrationPin(t, playlist, "video/mp4")
	if _, e = CheckNarrationSourceFile(context.Background(), p, playlist); e == nil {
		t.Fatal("playlist accepted")
	}
	if requests.Load() != 0 {
		t.Fatal("source verification accessed network")
	}
}
func TestNarrationSourceDoesNotReadBeyondSelectedRangeOutputLimit(t *testing.T) {
	w := narrationPCMWriter{h: sha256.New(), limit: 4}
	if n, e := w.Write([]byte{1, 2, 3, 4}); n != 4 || e != nil {
		t.Fatal(n, e)
	}
	if _, e := w.Write([]byte{5}); e == nil {
		t.Fatal("output growth accepted")
	}
	file, _ := narrationWAV(t)
	p := narrationPin(t, file, "audio/wav")
	p.SHA256 = strings.Repeat("0", 64)
	if _, e := CheckNarrationSourceFile(context.Background(), p, file); e == nil {
		t.Fatal("unbound file accepted")
	}
}
