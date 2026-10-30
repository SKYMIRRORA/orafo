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
	"crypto/sha256"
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
const sovitsRequestHashHeader = "X-ORAFO-Sovits-Request-SHA256"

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
func (g *Gateway) sovitsJSON(ctx context.Context, body any, operation string, out any) error {
	return g.sovitsRequest(ctx, "POST", "/tts", body, operation, "", out)
}

func (g *Gateway) sovitsRequest(ctx context.Context, method, path string, body any, operation, requestHash string, out any) error {
	unknown := func() error {
		return &Error{"PROVIDER_RESPONSE_INVALID", "No confirmed bridge audio receipt; preserve the original operation and do not repeat generation.", "unknown_outcome", false}
	}
	raw, err := json.Marshal(body)
	if err != nil || len(raw) > 16<<10 || !sovitsOperation.MatchString(operation) {
		return &Error{"REQUEST_INVALID", "Invalid bridge request.", "not_dispatched", false}
	}
	var payload io.Reader
	if method == "POST" {
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.AudioSovits.Endpoint+path, payload)
	if err != nil {
		return &Error{"REQUEST_INVALID", "Invalid bridge endpoint.", "not_dispatched", false}
	}
	req.Header.Set("Authorization", "Bearer "+g.AudioSovits.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Request-Id", operation)
	req.Header.Set(sovitsProtocolHeader, sovitsProtocol)
	if requestHash != "" {
		req.Header.Set(sovitsRequestHashHeader, requestHash)
	}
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
	if method == "GET" && response.Header.Get(sovitsRequestHashHeader) != requestHash {
		// Earlier bridge versions ignored this request header. Requiring the
		// journal's echo prevents adopting an unbound old cached response.
		return unknown()
	}
	if method == "GET" && response.StatusCode != http.StatusOK {
		// A missing record, authentication failure or still-running request
		// cannot prove that the original synthesis failed. Only the bridge's
		// exact journal rejection can settle a previously dispatched request.
		var failure struct {
			Code      string `json:"code"`
			Certainty string `json:"certainty"`
		}
		if response.StatusCode == http.StatusUnprocessableEntity {
			raw, readErr := io.ReadAll(io.LimitReader(response.Body, 4097))
			if readErr == nil && len(raw) <= 4096 && json.Unmarshal(raw, &failure) == nil && failure.Code == "ORIGINAL_REQUEST_REJECTED" && failure.Certainty == "confirmed_failed" {
				return &Error{"PROVIDER_AUDIO_FAILED", "The bridge journal confirms that the original synthesis was rejected.", "confirmed_failed", false}
			}
		}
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

func sovitsBody(r Request) map[string]any {
	rate, _ := audioRateFormat(*r.Speech)
	lang := "zh"
	if r.Speech.Language == "English" {
		lang = "en"
	}
	return map[string]any{"text": r.Speech.Text, "text_lang": lang, "voice": strings.TrimSpace(r.Speech.Voice), "media_type": "base64", "sample_rate": rate}
}

// Match the bridge's existing Python canonical JSON journal digest. In
// particular HTML stays literal and JSON U+2028/U+2029 escapes are decoded;
// escaped user backslashes must remain untouched.
func sovitsRequestHash(body map[string]any) string {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(body) != nil {
		return ""
	}
	raw := bytes.TrimSuffix(encoded.Bytes(), []byte{'\n'})
	canonical := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		if raw[i] == '\\' && i+1 < len(raw) {
			if i+6 <= len(raw) && (string(raw[i:i+6]) == `\u2028` || string(raw[i:i+6]) == `\u2029`) {
				separator := "\u2028"
				if raw[i+5] == '9' {
					separator = "\u2029"
				}
				canonical = append(canonical, separator...)
				i += 6
				continue
			}
			canonical = append(canonical, raw[i:i+2]...)
			i += 2
			continue
		}
		canonical = append(canonical, raw[i])
		i++
	}
	return fmt.Sprintf("%x", sha256.Sum256(canonical))
}

// SovitsReceiptMatches compares trusted attempt material with a private
// gateway receipt. It does not authorize a dispatch or trust a caller hash.
func SovitsReceiptMatches(r Request, job ProviderJob) bool {
	if r.Modality != "speech" || r.Speech == nil || r.Speech.Model != sovitsModelID || job.Kind != "gptsovits-tts" || job.ID != r.OperationID || !sovitsOperation.MatchString(job.ID) || job.RequestHash == "" || (r.Speech.Language != "" && r.Speech.Language != "Chinese" && r.Speech.Language != "English") {
		return false
	}
	_, format := audioRateFormat(*r.Speech)
	return format == "wav" && job.RequestHash == sovitsRequestHash(sovitsBody(r))
}

type sovitsAudioEnvelope struct {
	Code int `json:"code"`
	Data struct {
		Audio      string  `json:"audio"`
		SampleRate int     `json:"sample_rate"`
		Duration   float64 `json:"duration"`
	} `json:"data"`
}

func (g *Gateway) createSovitsAudio(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	body := sovitsBody(r)
	job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, ConfigurationID: channelFingerprint(g.AudioSovits), RequestHash: sovitsRequestHash(body), Characters: utf8.RuneCountInString(r.Speech.Text)}
	if !sovitsOperation.MatchString(r.OperationID) || r.Checkpoint == nil {
		return ProviderJob{}, nil, &Error{"REQUEST_INVALID", "An original operation and durable receipt are required.", "not_dispatched", false}
	}
	// Persist the original retrieval identity before the only bridge POST.
	// A crash before dispatch remains unresolved rather than starting again.
	if err := r.Checkpoint(ctx, job); err != nil {
		return ProviderJob{}, nil, &Error{"PROVIDER_RECEIPT_STORAGE_FAILED", "Original bridge retrieval identity could not be stored; no synthesis was sent.", "not_dispatched", false}
	}
	// Only the versioned preset bridge returns this envelope. Stock api_v2
	// consumes server-owned reference parameters and returns binary audio.
	var out sovitsAudioEnvelope
	if err := g.sovitsJSON(ctx, body, r.OperationID, &out); err != nil {
		return job, nil, err
	}
	inline, seconds, err := decodeSovitsAudio(r, out)
	job.OutputSeconds = seconds
	return job, inline, err
}

func decodeSovitsAudio(r Request, out sovitsAudioEnvelope) (*inlineAudio, int, error) {
	rate, format := audioRateFormat(*r.Speech)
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

func (g *Gateway) resumeSovitsAudio(ctx context.Context, r Request, job ProviderJob) (Result, error) {
	result := Result{ProviderJob: &job, ProviderRequestID: job.ID, Outcome: "unknown_outcome", UsageCertainty: "unreported"}
	pending := func() (Result, error) {
		return result, &Error{"PROVIDER_RECONCILE_REQUIRED", "The original bridge receipt is retained; only retrieve this operation after its configuration and journal are available.", "accepted_pending", false}
	}
	if !SovitsReceiptMatches(r, job) || !sovitsValid(g.AudioSovits, g.AudioSovitsVoices) {
		return pending()
	}
	var out sovitsAudioEnvelope
	if err := g.sovitsRequest(ctx, "GET", "/operations/"+job.ID, nil, job.ID, job.RequestHash, &out); err != nil {
		if ge, ok := err.(*Error); ok && ge.Certainty == "confirmed_failed" {
			result.Outcome = "confirmed_failed"
			return result, err
		}
		return pending()
	}
	inline, seconds, err := decodeSovitsAudio(r, out)
	if err != nil {
		return pending()
	}
	job.OutputSeconds = seconds
	job.Characters = utf8.RuneCountInString(r.Speech.Text)
	job.DownloadURL = ""
	result.Outcome = "confirmed_succeeded"
	result.UsageCertainty = "characters_known_price_unknown"
	result.Artifacts = []Artifact{{MIME: inline.MIME, Data: inline.Data, Name: inline.Name, Provenance: map[string]any{"providerJobId": job.ID, "providerProtocol": job.Kind, "generationMode": "text_to_audio", "characters": job.Characters}}}
	return result, nil
}
