package gateway

// GPT-SoVITS self-hosted voice channel (R-1029-04 P1 pilot).
//
// This adapter talks only to deploy/gptsovits-bridge, not stock api_v2.
// The operator-owned bridge translates a preset into native reference fields.
// This adapter never accepts caller-supplied reference paths: it only sends a
// preset voice name that the operator published in ORAFO_SOVITS_VOICES,
// together with text and language. Endpoints are operator configuration,
// never request input; decoded audio is validated as WAV before it can
// enter an unselected candidate.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const sovitsModelID = "gptsovits-v2"

// sovitsMaxAudioBytes caps one synthesized clip at 8 MiB.
const sovitsMaxAudioBytes = 8 << 20

const sovitsProtocol = "presets-v1"
const sovitsProtocolHeader = "X-ORAFO-Sovits-Protocol"

var sovitsBasePath = regexp.MustCompile(`^/v1/[a-f0-9]{64}$`)
var sovitsToken = regexp.MustCompile(`^[A-Za-z0-9_-]{32,256}$`)
var sovitsOperation = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,160}$`)

func sovitsVoiceValid(v string) bool {
	if v == "" || len(v) > 100 || strings.TrimSpace(v) != v {
		return false
	}
	for _, c := range v {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != ' ' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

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
	if len(voices) == 0 || len(voices) > 128 || c.Model != sovitsModelID || !sovitsToken.MatchString(c.APIKey) {
		return false
	}
	for _, voice := range voices {
		if !sovitsVoiceValid(voice) {
			return false
		}
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || !sovitsBasePath.MatchString(u.Path) {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	if u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return false
	}
	if u.Port() == "0" {
		return false
	}
	return u.Scheme == "https" || (c.AllowHTTP && u.Scheme == "http")
}

func (g *Gateway) sovitsCapability() Capability {
	c := Capability{ID: "audio.sovits", Modality: "speech", Model: sovitsModelID, Available: sovitsValid(g.AudioSovits, g.AudioSovitsVoices), Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_only_completed_audio_can_be_recovered", Controls: []string{"text", "voice", "language", "sampleRate", "format"}}
	if !c.Available {
		c.Reason = "Configure the loopback ORAFO preset bridge versioned URL (ORAFO_SOVITS_BASE_URL), required bridge token (ORAFO_SOVITS_API_KEY) and preset voice list (ORAFO_SOVITS_VOICES). Stock api_v2 is not this protocol."
	}
	return c
}

func (g *Gateway) validateSovitsAudio(r Request, rate int, format string) error {
	bad := func(message string) error { return &Error{"CONTROL_UNSUPPORTED", message, "not_dispatched", false} }
	if !sovitsValid(g.AudioSovits, g.AudioSovitsVoices) {
		return &Error{"PROVIDER_NOT_CONFIGURED", "GPT-SoVITS needs a configured ORAFO preset bridge, token and voice list.", "not_dispatched", false}
	}
	voice := strings.TrimSpace(r.Speech.Voice)
	if !sovitsVoiceValid(voice) {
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
	_, _, err := sovitsWAVInfo(data)
	return err
}

func sovitsWAVInfo(data []byte) (int, float64, error) {
	invalid := func() error {
		return &Error{"PROVIDER_AUDIO_INVALID", "GPT-SoVITS returned audio that is not a readable WAV; preserve the original operation.", "unknown_outcome", false}
	}
	if len(data) < 44 || len(data) > sovitsMaxAudioBytes || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" || uint64(binary.LittleEndian.Uint32(data[4:8]))+8 != uint64(len(data)) {
		return 0, 0, invalid()
	}
	var format, channels, bits uint16
	var rate, byteRate uint32
	var alignment uint16
	var dataBytes int
	var sawFmt, sawData bool
	offset := 12
	for offset+8 <= len(data) {
		id := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		offset += 8
		if size < 0 || offset+size > len(data) {
			return 0, 0, invalid()
		}
		chunk := data[offset : offset+size]
		switch id {
		case "fmt ":
			if len(chunk) < 16 || sawFmt {
				return 0, 0, invalid()
			}
			format = binary.LittleEndian.Uint16(chunk[0:2])
			channels = binary.LittleEndian.Uint16(chunk[2:4])
			rate = binary.LittleEndian.Uint32(chunk[4:8])
			byteRate = binary.LittleEndian.Uint32(chunk[8:12])
			alignment = binary.LittleEndian.Uint16(chunk[12:14])
			bits = binary.LittleEndian.Uint16(chunk[14:16])
			sawFmt = true
		case "data":
			if sawData {
				return 0, 0, invalid()
			}
			dataBytes = size
			sawData = true
		}
		offset += size
		if size%2 == 1 {
			offset++
		}
	}
	frame := int(channels) * int(bits) / 8
	if offset != len(data) || !sawFmt || !sawData || format != 1 || (channels != 1 && channels != 2) || bits != 16 || rate < 8000 || rate > 48000 || frame <= 0 || int(alignment) != frame || byteRate != rate*uint32(frame) || dataBytes <= 0 || dataBytes%frame != 0 {
		return 0, 0, invalid()
	}
	if dataBytes/frame > 600*int(rate) {
		return 0, 0, invalid()
	}
	return int(rate), float64(dataBytes/frame) / float64(rate), nil
}

// A bounded private JSON envelope carries up to 8 MiB WAV (base64 is larger
// than the generic providerJSON 2 MiB cap). Never retry or follow redirects.
func (g *Gateway) sovitsJSON(ctx context.Context, method, suffix string, body any, operation string, out any) error {
	unknown := func() error {
		return &Error{"PROVIDER_RESPONSE_INVALID", "No confirmed bridge audio receipt; preserve the original operation and do not repeat generation.", "unknown_outcome", false}
	}
	var raw []byte
	var err error
	var input io.Reader
	if body != nil {
		raw, err = json.Marshal(body)
		input = bytes.NewReader(raw)
	}
	if err != nil || len(raw) > 16<<10 || !sovitsOperation.MatchString(operation) {
		return &Error{"REQUEST_INVALID", "Invalid bridge request.", "not_dispatched", false}
	}
	req, err := http.NewRequestWithContext(ctx, method, g.AudioSovits.Endpoint+suffix, input)
	if err != nil {
		return &Error{"REQUEST_INVALID", "Invalid bridge endpoint.", "not_dispatched", false}
	}
	req.Header.Set("Authorization", "Bearer "+g.AudioSovits.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Request-Id", operation)
	req.Header.Set(sovitsProtocolHeader, sovitsProtocol)
	client := g.Client
	if client == nil {
		client = &http.Client{}
	}
	clone := *client
	if clone.Timeout <= 0 || clone.Timeout > 120*time.Second {
		clone.Timeout = 120 * time.Second
	}
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("bridge redirect disabled") }
	response, err := clone.Do(req)
	if err != nil {
		return unknown()
	}
	defer response.Body.Close()
	if response.Header.Get(sovitsProtocolHeader) != sovitsProtocol {
		return unknown()
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if response.StatusCode >= 500 || response.StatusCode < 400 {
			certainty = "unknown_outcome"
		}
		return &Error{fmt.Sprintf("PROVIDER_HTTP_%d", response.StatusCode), "Bridge did not confirm audio; preserve the original operation.", certainty, false}
	}
	const maxEnvelope = ((sovitsMaxAudioBytes + 2) / 3 * 4) + 4096
	raw, err = io.ReadAll(io.LimitReader(response.Body, maxEnvelope+1))
	if err != nil || len(raw) > maxEnvelope || json.Unmarshal(raw, out) != nil {
		return unknown()
	}
	return nil
}

type sovitsAudioReceipt struct {
	Code int `json:"code"`
	Data struct {
		Audio      string  `json:"audio"`
		SampleRate int     `json:"sample_rate"`
		Duration   float64 `json:"duration"`
	} `json:"data"`
}

func (g *Gateway) createSovitsAudio(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	rate, format := audioRateFormat(*r.Speech)
	lang := "zh"
	if r.Speech.Language == "English" {
		lang = "en"
	}
	body := map[string]any{"text": r.Speech.Text, "text_lang": lang, "voice": strings.TrimSpace(r.Speech.Voice), "media_type": "base64", "sample_rate": rate}
	// Only the versioned preset bridge returns this envelope. Stock api_v2
	// consumes server-owned reference parameters and returns binary audio.
	var out sovitsAudioReceipt
	if err := g.sovitsJSON(ctx, http.MethodPost, "/tts", body, r.OperationID, &out); err != nil {
		return ProviderJob{}, nil, err
	}
	inline, seconds, err := sovitsInlineAudio(out, rate, format)
	if err != nil {
		return ProviderJob{}, nil, err
	}
	job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, Characters: utf8.RuneCountInString(r.Speech.Text), OutputSeconds: seconds}
	return job, inline, nil
}

// Only an already durable accepted ticket reaches this path. A missing or
// ambiguous GET keeps that ticket pending; it must never repeat POST /tts.
func (g *Gateway) retrieveSovitsAudio(ctx context.Context, r Request, job ProviderJob) (*inlineAudio, int, error) {
	rate, format := audioRateFormat(*r.Speech)
	if err := g.validateSovitsAudio(r, rate, format); err != nil {
		return nil, 0, err
	}
	var out sovitsAudioReceipt
	if err := g.sovitsJSON(ctx, http.MethodGet, "/operations/"+job.ID, nil, job.ID, &out); err != nil {
		return nil, 0, err
	}
	return sovitsInlineAudio(out, rate, format)
}

func sovitsInlineAudio(out sovitsAudioReceipt, rate int, format string) (*inlineAudio, int, error) {
	if out.Code != 0 || out.Data.Audio == "" {
		return nil, 0, &Error{"PROVIDER_RESPONSE_INVALID", "Bridge did not return a confirmed audio receipt.", "unknown_outcome", false}
	}
	raw, err := base64.StdEncoding.DecodeString(out.Data.Audio)
	if err != nil || len(raw) == 0 || len(raw) > sovitsMaxAudioBytes {
		return nil, 0, &Error{"PROVIDER_RESPONSE_INVALID", "GPT-SoVITS returned audio that could not be read.", "unknown_outcome", false}
	}
	actualRate, duration, err := sovitsWAVInfo(raw)
	if err != nil {
		return nil, 0, err
	}
	if actualRate != rate || out.Data.SampleRate != rate {
		return nil, 0, &Error{"PROVIDER_AUDIO_INVALID", "Bridge returned a different sample rate from the approved control.", "unknown_outcome", false}
	}
	seconds := int(duration + 0.5)
	mime, name := audioMIME(format)
	return &inlineAudio{Data: raw, MIME: mime, Name: name}, seconds, nil
}
