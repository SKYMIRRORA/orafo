package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	dictationMaxBytes  = 7 << 20
	dictationMaxMillis = 180_000
)

// DictationInput is one microphone clip. Callers do not keep the audio after the request.
type DictationInput struct {
	OperationID string
	Data        []byte
}

func qwenDictationModel(model string) bool {
	switch model {
	case "qwen3-asr-flash", "qwen-audio-3.0-asr-flash":
		return true
	}
	rest, ok := strings.CutPrefix(model, "qwen3-asr-flash-")
	if !ok || len(rest) != 10 {
		return false
	}
	for i := 0; i < len(rest); i++ {
		switch i {
		case 4, 7:
			if rest[i] != '-' {
				return false
			}
		default:
			if rest[i] < '0' || rest[i] > '9' {
				return false
			}
		}
	}
	return true
}

func (g *Gateway) dictationCapability() Capability {
	model := g.Dictation.Model
	available := channelValid(g.Dictation) && qwenDictationModel(model)
	if !available {
		for _, attempt := range g.DictationTrack.Ordered(firstNonEmpty(model, dashscopePaygoASRModel)) {
			if channelValid(attempt.Channel) && qwenDictationModel(attempt.Channel.Model) {
				model = attempt.Channel.Model
				available = true
				break
			}
		}
	}
	c := Capability{ID: "audio.dictate", Modality: "dictation", Model: model, Available: available, MaxOutputs: 1, Verification: "adapter_implemented_live_unverified", Cancellation: "local_only_remote_outcome_may_be_unknown", Controls: []string{"audio"}}
	if !c.Available {
		c.Reason = "Configure DashScope Qwen ASR through ORAFO_TTS_* or ORAFO_DICTATION_*."
	}
	return c
}

func inspectDictationWAV(data []byte) error {
	invalid := &Error{"DICTATION_AUDIO_INVALID", "Use a 16-bit mono PCM WAV recording.", "not_dispatched", false}
	tooLong := &Error{"DICTATION_TOO_LONG", "Recording exceeds three minutes.", "not_dispatched", false}
	if len(data) > dictationMaxBytes {
		return tooLong
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return invalid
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
			return invalid
		}
		chunk := data[offset : offset+size]
		switch id {
		case "fmt ":
			if len(chunk) < 16 {
				return invalid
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
	if !sawFmt || !sawData || format != 1 || channels != 1 || bits != 16 || rate < 8000 || rate > 48000 || frame <= 0 || dataBytes <= 0 || dataBytes%frame != 0 {
		return invalid
	}
	millis := int64(dataBytes/frame) * 1000 / int64(rate)
	if millis <= 0 {
		return invalid
	}
	if millis > dictationMaxMillis {
		return tooLong
	}
	return nil
}

// Dictate sends one synchronous Qwen ASR request per billing attempt. It does not retry the same channel.
func (g *Gateway) Dictate(ctx context.Context, in DictationInput) (string, error) {
	if err := inspectDictationWAV(in.Data); err != nil {
		return "", err
	}
	if !g.dictationCapability().Available {
		return "", &Error{"PROVIDER_NOT_CONFIGURED", "Qwen dictation is not configured.", "not_dispatched", false}
	}
	track := g.DictationTrack
	if len(track.ConfiguredModes()) == 0 {
		track = DualTrack{Vendor: "dashscope"}
		assignByClassification(&track, g.Dictation, false)
	}
	model := firstNonEmpty(g.Dictation.Model, dashscopePaygoASRModel)
	return runBillingFailover(track, model, func(a ChannelAttempt) (string, error) {
		return g.dictateOnce(ctx, in, a.Channel)
	})
}

func (g *Gateway) dictateOnce(ctx context.Context, in DictationInput, ch Channel) (string, error) {
	body := map[string]any{
		"model": ch.Model,
		"input": map[string]any{"messages": []any{map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"audio": "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(in.Data)}},
		}}},
		"parameters": map[string]any{"asr_options": map[string]any{"enable_itn": false}},
	}
	rawBody, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", apiRoot(ch.Endpoint)+"/api/v1/services/aigc/multimodal-generation/generation", bytes.NewReader(rawBody))
	if err != nil {
		return "", &Error{"REQUEST_INVALID", "Invalid dictation endpoint.", "not_dispatched", false}
	}
	req.Header.Set("Authorization", "Bearer "+ch.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-DashScope-SSE", "disable")
	if in.OperationID != "" {
		req.Header.Set("X-Client-Request-Id", in.OperationID)
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second}
	}
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("provider redirect disabled") }
	response, err := clone.Do(req)
	if err != nil {
		return "", &Error{"PROVIDER_OUTCOME_UNKNOWN", "Dictation response was not confirmed. Do not automatically resend the audio.", "unknown_outcome", false}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if response.StatusCode >= 500 {
			certainty = "unknown_outcome"
		}
		return "", &Error{"PROVIDER_HTTP_" + strconv.Itoa(response.StatusCode), "Qwen did not confirm the transcript.", certainty, false}
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 2<<20+1))
	if err != nil || len(raw) > 2<<20 {
		return "", &Error{"PROVIDER_RESPONSE_INVALID", "The transcript receipt was incomplete; do not repeat the request.", "unknown_outcome", false}
	}
	var parsed struct {
		RequestID string `json:"request_id"`
		Code      string `json:"code"`
		Output    struct {
			Choices []struct {
				Message struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"output"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return "", &Error{"PROVIDER_RESPONSE_INVALID", "Qwen did not return a transcript receipt.", "unknown_outcome", false}
	}
	if parsed.Code != "" {
		return "", &Error{"PROVIDER_DICTATION_REJECTED", "Qwen rejected this recording.", "confirmed_failed", false}
	}
	if parsed.RequestID == "" {
		return "", &Error{"PROVIDER_RESPONSE_INVALID", "Qwen did not return a transcript receipt.", "unknown_outcome", false}
	}
	var text strings.Builder
	for _, choice := range parsed.Output.Choices {
		for _, part := range choice.Message.Content {
			text.WriteString(part.Text)
		}
	}
	return strings.TrimSpace(text.String()), nil
}
