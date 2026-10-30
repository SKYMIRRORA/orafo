package gateway

// GPT-SoVITS self-hosted voice channel (R-1029-04 P1 pilot).
//
// The engine is an operator-hosted GPT-SoVITS api_v2 HTTP service. This
// adapter never accepts caller-supplied reference paths: it only sends a
// preset voice name that the operator published in ORAFO_SOVITS_VOICES,
// together with text and language. Endpoints are operator configuration,
// never request input; decoded audio is validated as WAV before it can
// enter an unselected candidate.

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"
)

const sovitsModelID = "gptsovits-v2"

// sovitsMaxAudioBytes caps one synthesized clip at 8 MiB.
const sovitsMaxAudioBytes = 8 << 20

func sovitsChannel() (Channel, []string) {
	endpoint := strings.TrimRight(os.Getenv("ORAFO_SOVITS_BASE_URL"), "/")
	key := os.Getenv("ORAFO_SOVITS_API_KEY")
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	var voices []string
	for _, v := range strings.Split(os.Getenv("ORAFO_SOVITS_VOICES"), ",") {
		if v = strings.TrimSpace(v); v != "" {
			voices = append(voices, v)
		}
	}
	return Channel{Endpoint: endpoint, Model: sovitsModelID, APIKey: key, AllowHTTP: allowHTTP}, voices
}

func sovitsValid(c Channel, voices []string) bool {
	if len(voices) == 0 || c.Model != sovitsModelID {
		return false
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Host == "" || u.User != nil {
		return false
	}
	return u.Scheme == "https" || (c.AllowHTTP && u.Scheme == "http")
}

func (g *Gateway) sovitsCapability() Capability {
	c := Capability{ID: "audio.sovits", Modality: "speech", Model: sovitsModelID, Available: sovitsValid(g.AudioSovits, g.AudioSovitsVoices), Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_only_completed_audio_can_be_recovered", Controls: []string{"text", "voice", "language", "sampleRate", "format"}}
	if !c.Available {
		c.Reason = "Configure a self-hosted GPT-SoVITS api_v2 endpoint (ORAFO_SOVITS_BASE_URL) and its preset voice list (ORAFO_SOVITS_VOICES); an optional shared token goes in ORAFO_SOVITS_API_KEY."
	}
	return c
}

func (g *Gateway) validateSovitsAudio(r Request, rate int, format string) error {
	bad := func(message string) error { return &Error{"CONTROL_UNSUPPORTED", message, "not_dispatched", false} }
	if !sovitsValid(g.AudioSovits, g.AudioSovitsVoices) {
		return &Error{"PROVIDER_NOT_CONFIGURED", "GPT-SoVITS is not configured; the operator must set ORAFO_SOVITS_BASE_URL and ORAFO_SOVITS_VOICES.", "not_dispatched", false}
	}
	voice := strings.TrimSpace(r.Speech.Voice)
	if len(voice) > 100 {
		return bad("Invalid voice name.")
	}
	if !contains(g.AudioSovitsVoices, voice) {
		return bad("GPT-SoVITS needs an explicit preset voice from the operator voice list; caller reference paths are never forwarded.")
	}
	if !contains([]string{"8000", "16000", "24000", "32000", "48000"}, fmt.Sprint(rate)) {
		return bad("GPT-SoVITS accepts 8k, 16k, 24k, 32k or 48k.")
	}
	if format != "wav" {
		return bad("The GPT-SoVITS pilot returns WAV only.")
	}
	return nil
}

// sovitsWAVCheck validates the engine result before it can enter an
// unselected candidate: a readable 16-bit PCM WAV under ten minutes.
func sovitsWAVCheck(data []byte) error {
	invalid := func() error {
		return &Error{"PROVIDER_AUDIO_INVALID", "GPT-SoVITS returned audio that is not a readable WAV.", "confirmed_failed", false}
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return invalid()
	}
	var format, channels, bits uint16
	var rate uint32
	var dataBytes int
	var sawFmt, sawData bool
	offset := 12
	for offset+8 <= len(data) {
		id := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		offset += 8
		if size < 0 || offset+size > len(data) {
			break
		}
		chunk := data[offset : offset+size]
		switch id {
		case "fmt ":
			if len(chunk) < 16 {
				break
			}
			format = binary.LittleEndian.Uint16(chunk[0:2])
			channels = binary.LittleEndian.Uint16(chunk[2:4])
			rate = binary.LittleEndian.Uint32(chunk[4:8])
			bits = binary.LittleEndian.Uint16(chunk[14:16])
			sawFmt = true
		case "data":
			dataBytes = size
			sawData = true
		}
		offset += size
		if size%2 == 1 && offset < len(data) {
			offset++
		}
	}
	frame := int(channels) * int(bits) / 8
	if !sawFmt || !sawData || format != 1 || (channels != 1 && channels != 2) || bits != 16 || rate < 8000 || rate > 48000 || frame <= 0 || dataBytes <= 0 || dataBytes%frame != 0 {
		return invalid()
	}
	if dataBytes/frame > 600*int(rate) {
		return invalid()
	}
	return nil
}

func (g *Gateway) createSovitsAudio(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	_, format := audioRateFormat(*r.Speech)
	lang := "zh"
	if r.Speech.Language == "English" {
		lang = "en"
	}
	body := map[string]any{"text": r.Speech.Text, "text_lang": lang, "voice": strings.TrimSpace(r.Speech.Voice), "media_type": "base64"}
	// GPT-SoVITS api_v2 /tts returns {"code":0,...,"data":{"audio":"<base64>",...}}
	// or a flat {"audio":"<base64>"} envelope; both are accepted.
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Audio   string `json:"audio"`
		Data    struct {
			Audio      string  `json:"audio"`
			SampleRate int     `json:"sample_rate"`
			Duration   float64 `json:"duration"`
		} `json:"data"`
	}
	if err := g.providerJSON(ctx, g.AudioSovits, "POST", apiRoot(g.AudioSovits.Endpoint)+"/tts", body, r.OperationID, &out); err != nil {
		return ProviderJob{}, nil, err
	}
	if out.Code != 0 && out.Code != 200 {
		return ProviderJob{}, nil, &Error{"PROVIDER_AUDIO_FAILED", "GPT-SoVITS rejected this request.", "confirmed_failed", false}
	}
	b64 := out.Audio
	if b64 == "" {
		b64 = out.Data.Audio
	}
	if b64 == "" {
		return ProviderJob{}, nil, &Error{"PROVIDER_AUDIO_FAILED", "GPT-SoVITS did not return audio.", "confirmed_failed", false}
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) == 0 || len(raw) > sovitsMaxAudioBytes {
		return ProviderJob{}, nil, &Error{"PROVIDER_RESPONSE_INVALID", "GPT-SoVITS returned audio that could not be read.", "unknown_outcome", false}
	}
	if err := sovitsWAVCheck(raw); err != nil {
		return ProviderJob{}, nil, err
	}
	seconds := 0
	if out.Data.Duration > 0 {
		seconds = int(out.Data.Duration + 0.5)
	}
	mime, name := audioMIME(format)
	job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, Characters: utf8.RuneCountInString(r.Speech.Text), OutputSeconds: seconds}
	return job, &inlineAudio{Data: raw, MIME: mime, Name: name}, nil
}
