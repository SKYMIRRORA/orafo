package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The domain service owns immutable source IDs, trims, revisions and durable dispatch intent.
type TranscriptionInput struct {
	OperationID    string `json:"operationId"`
	FileName       string `json:"fileName"`
	MIME           string `json:"mime"`
	Data           []byte `json:"-"`
	DurationMillis int64  `json:"durationMillis"`
	Language       string `json:"language,omitempty"`
	Granularity    string `json:"granularity"`
}
type TranscriptSegment struct {
	ID      int     `json:"id"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Speaker string  `json:"speaker"`
	Text    string  `json:"text"`
}
type Transcript struct {
	Text              string              `json:"text"`
	Duration          float64             `json:"duration"`
	Speakers          int                 `json:"n_speakers"`
	Segments          []TranscriptSegment `json:"segments"`
	ProviderRequestID string              `json:"trace_id"`
}

func (g *Gateway) transcriptionCapability() Capability {
	c := Capability{ID: "audio.asr", Modality: "transcription", Model: g.ASR.Model, Available: channelValid(g.ASR) && g.ASR.Model == "asr-1.0", MaxOutputs: 1, Verification: "adapter_implemented_live_unverified", Cancellation: "local_only_remote_outcome_may_be_unknown", Controls: []string{"sourceAssetId", "language", "granularity"}}
	if !c.Available {
		c.Reason = "Configure the MiniMax ASR endpoint, asr-1.0 model and provider key."
	}
	return c
}
func (g *Gateway) ValidateTranscription(in TranscriptionInput) error {
	if !g.transcriptionCapability().Available {
		return &Error{"PROVIDER_NOT_CONFIGURED", "Speech transcription is not configured.", "not_dispatched", false}
	}
	if in.OperationID == "" || len(in.Data) == 0 || len(in.Data) > 50<<20 || in.DurationMillis <= 0 || in.DurationMillis > 500000 {
		return &Error{"ASR_SOURCE_INVALID", "Use an authorized audio source of at most 500 seconds and 50 MiB.", "not_dispatched", false}
	}
	if !contains([]string{".wav", ".aiff", ".aif", ".flac", ".m4a", ".mp3", ".aac", ".opus", ".ogg"}, strings.ToLower(filepath.Ext(in.FileName))) {
		return &Error{"ASR_FORMAT_UNSUPPORTED", "Convert this source into a supported audio container before transcription.", "not_dispatched", false}
	}
	if !contains([]string{"sentence", "word"}, in.Granularity) || !contains([]string{"", "zh", "yue", "en", "ja", "ko", "th", "vi", "id", "ms", "fil", "ar", "tr", "fr", "de", "es", "it", "pt", "pl", "ru", "uk"}, in.Language) {
		return &Error{"CONTROL_UNSUPPORTED", "Unsupported transcript language or timestamp granularity.", "not_dispatched", false}
	}
	return nil
}

// Transcribe sends one POST per billing attempt. Callers must journal before dispatch,
// spool complete responses and reconcile uncertain outcomes without resending.
func (g *Gateway) Transcribe(ctx context.Context, in TranscriptionInput) (Transcript, error) {
	if e := g.ValidateTranscription(in); e != nil {
		return Transcript{}, e
	}
	track := g.ASRTrack
	if len(track.ConfiguredModes()) == 0 {
		track = DualTrack{Vendor: "minimax"}
		assignByClassification(&track, g.ASR, false)
	}
	model := firstNonEmpty(g.ASR.Model, "asr-1.0")
	return runBillingFailover(track, model, func(a ChannelAttempt) (Transcript, error) {
		return g.transcribeOnce(ctx, in, a.Channel)
	})
}

func (g *Gateway) transcribeOnce(ctx context.Context, in TranscriptionInput, ch Channel) (Transcript, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, pair := range [][2]string{{"model", ch.Model}, {"response_format", "verbose_json"}, {"timestamp_level", in.Granularity}, {"stream", "false"}} {
		if err := form.WriteField(pair[0], pair[1]); err != nil {
			return Transcript{}, err
		}
	}
	file, e := form.CreateFormFile("file", filepath.Base(in.FileName))
	if e != nil {
		return Transcript{}, e
	}
	if _, e = file.Write(in.Data); e != nil {
		return Transcript{}, e
	}
	if e = form.Close(); e != nil {
		return Transcript{}, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", apiRoot(ch.Endpoint)+"/v1/speech_to_text", &body)
	if e != nil {
		return Transcript{}, &Error{"REQUEST_INVALID", "Invalid transcription endpoint.", "not_dispatched", false}
	}
	req.Header.Set("Authorization", "Bearer "+ch.APIKey)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Client-Request-Id", in.OperationID)
	if in.Language != "" {
		req.Header.Set("language", in.Language)
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second}
	}
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("provider redirect disabled") }
	response, e := clone.Do(req)
	if e != nil {
		return Transcript{}, &Error{"PROVIDER_OUTCOME_UNKNOWN", "Transcription response was not confirmed. Do not automatically resend the audio.", "unknown_outcome", false}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if response.StatusCode >= 500 {
			certainty = "unknown_outcome"
		}
		return Transcript{}, &Error{"PROVIDER_HTTP_" + strconv.Itoa(response.StatusCode), "Transcription provider did not confirm the result.", certainty, false}
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 4<<20+1))
	if e != nil || len(raw) > 4<<20 {
		return Transcript{}, &Error{"PROVIDER_RESPONSE_INCOMPLETE", "The transcript receipt was incomplete; do not repeat generation.", "unknown_outcome", false}
	}
	var result Transcript
	if json.Unmarshal(raw, &result) != nil || result.ProviderRequestID == "" || !finite(result.Duration) || result.Duration <= 0 || result.Duration > 500.5 || result.Speakers < 0 || len(result.Segments) > 100000 {
		return Transcript{}, &Error{"ASR_OUTPUT_INVALID", "Provider did not return a valid timestamped transcript.", "confirmed_failed", false}
	}
	for _, segment := range result.Segments {
		if segment.ID < 0 || !finite(segment.Start) || !finite(segment.End) || segment.Start < 0 || segment.End <= segment.Start || segment.End > result.Duration+.1 || segment.End > float64(in.DurationMillis)/1000+.25 || len(segment.Speaker) > 100 {
			return result, &Error{"ASR_TIMESTAMP_INVALID", "Provider timestamps do not fit the frozen input; the result needs inspection.", "confirmed_failed", false}
		}
	}
	if strings.TrimSpace(result.Text) != "" && len(result.Segments) == 0 {
		return result, &Error{"ASR_ALIGNMENT_MISSING", "Text was returned without the requested timestamp alignment.", "confirmed_failed", false}
	}
	return result, nil
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// TranscriptionModelIdentity binds admission to this adapter's configured model.
func (g *Gateway) TranscriptionModelIdentity() (string, string) { return "audio.asr", g.ASR.Model }
