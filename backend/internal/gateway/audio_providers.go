package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

func audioChannel(endpoint, fallback, model, key string, allowHTTP bool) Channel {
	if key == "" {
		return Channel{}
	}
	if endpoint == "" {
		endpoint = fallback
	}
	return Channel{endpoint, model, key, allowHTTP}
}

// CatalogAudio reports which audio adapter owns a menu id. Empty means none.
func CatalogAudio(model string) string { return catalogAudio(model) }

func catalogAudio(model string) string {
	switch model {
	case "seed-audio-1.0":
		return "seed"
	case "minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "minimax-speech-2.6-hd", "minimax-speech-2.6-turbo":
		return "minimax"
	case "eleven-v3":
		return "eleven-speech"
	case "eleven-music-v3":
		return "eleven-music"
	case "mureka-v8":
		return "mureka"
	default:
		return ""
	}
}

func (g *Gateway) speechChannel(model string) Channel {
	switch catalogAudio(model) {
	case "seed":
		return g.AudioSeed
	case "minimax":
		return g.AudioMinimax
	case "eleven-speech", "eleven-music":
		return g.AudioEleven
	case "mureka":
		return g.AudioMureka
	default:
		return g.Speech
	}
}

func immediateAudioReceipt(kind string) bool {
	return kind == "dashscope-tts" || kind == "seed-audio"
}

func (g *Gateway) catalogAudioCapabilities() []Capability {
	one := func(id, model string, channel Channel) Capability {
		return Capability{ID: id, Modality: "speech", Model: model, Available: channelValid(channel), Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_only_completed_audio_can_be_recovered", Controls: []string{"text", "language", "sampleRate", "format"}}
	}
	return []Capability{
		one("audio.seed", "seed-audio-1.0", g.AudioSeed),
		one("audio.minimax-hd", "speech-2.8-hd", g.AudioMinimax),
		one("audio.minimax-turbo", "speech-2.8-turbo", g.AudioMinimax),
		one("audio.minimax-2.6-hd", "speech-2.6-hd", g.AudioMinimax),
		one("audio.minimax-2.6-turbo", "speech-2.6-turbo", g.AudioMinimax),
		one("audio.eleven", "eleven_v3", g.AudioEleven),
		one("audio.eleven-music", "music_v2_5", g.AudioEleven),
		one("audio.mureka", "mureka-8", g.AudioMureka),
	}
}

func (g *Gateway) validateCatalogAudio(r Request) error {
	bad := func(message string) error { return &Error{"CONTROL_UNSUPPORTED", message, "not_dispatched", false} }
	text := strings.TrimSpace(r.Speech.Text)
	if text == "" || utf8.RuneCountInString(text) > 2000 {
		return bad("Audio text must contain 1–2000 characters; it is never silently truncated.")
	}
	if r.Speech.Language != "" && r.Speech.Language != "Chinese" && r.Speech.Language != "English" {
		return bad("This audio card only sends 中文 or 英文.")
	}
	rate := r.Speech.SampleRate
	if rate == 0 {
		rate = 24000
	}
	format := r.Speech.Format
	if format == "" {
		format = "wav"
	}
	if !contains([]string{"wav", "mp3", "pcm", "ogg_opus"}, format) {
		return bad("Choose wav, mp3, pcm or ogg_opus.")
	}
	switch catalogAudio(r.Speech.Model) {
	case "seed":
		if !channelValid(g.AudioSeed) {
			return &Error{"PROVIDER_NOT_CONFIGURED", "Seed Audio is not configured.", "not_dispatched", false}
		}
		if !contains([]string{"8000", "16000", "24000", "48000"}, fmt.Sprint(rate)) || (format == "ogg_opus" && rate != 48000) {
			return bad("Seed Audio accepts 8k, 16k, 24k or 48k. ogg_opus is only 48k.")
		}
	case "minimax":
		if !channelValid(g.AudioMinimax) || g.AudioMinimaxVoice == "" {
			return &Error{"PROVIDER_NOT_CONFIGURED", "MiniMax speech needs an endpoint, key and ORAFO_AUDIO_MINIMAX_VOICE.", "not_dispatched", false}
		}
		if !contains([]string{"8000", "16000", "24000"}, fmt.Sprint(rate)) {
			return bad("MiniMax speech accepts 8k, 16k or 24k.")
		}
	case "eleven-speech":
		if !channelValid(g.AudioEleven) || g.AudioElevenVoice == "" {
			return &Error{"PROVIDER_NOT_CONFIGURED", "Eleven V3 needs an endpoint, key and ORAFO_AUDIO_ELEVEN_VOICE.", "not_dispatched", false}
		}
		if elevenOutput(format, rate) == "" {
			return bad("Eleven V3 does not accept this sample rate and format together.")
		}
	case "eleven-music":
		if !channelValid(g.AudioEleven) {
			return &Error{"PROVIDER_NOT_CONFIGURED", "Eleven Music is not configured.", "not_dispatched", false}
		}
		if elevenOutput(format, rate) == "" {
			return bad("Eleven Music does not accept this sample rate and format together.")
		}
	case "mureka":
		if !channelValid(g.AudioMureka) {
			return &Error{"PROVIDER_NOT_CONFIGURED", "Mureka is not configured.", "not_dispatched", false}
		}
	default:
		return bad("This audio model has no adapter.")
	}
	return nil
}

func elevenOutput(format string, rate int) string {
	switch format {
	case "mp3":
		switch rate {
		case 8000, 16000:
			return ""
		case 24000:
			return "mp3_24000_48"
		default:
			return "mp3_44100_128"
		}
	case "pcm":
		switch rate {
		case 8000:
			return "pcm_8000"
		case 16000:
			return "pcm_16000"
		case 24000:
			return "pcm_24000"
		case 48000:
			return "pcm_48000"
		}
	case "ogg_opus":
		if rate == 48000 {
			return "opus_48000_128"
		}
	}
	return ""
}

type inlineAudio struct {
	Data []byte
	MIME string
	Name string
}

func (g *Gateway) createCatalogAudio(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	switch catalogAudio(r.Speech.Model) {
	case "seed":
		return g.createSeedAudio(ctx, r)
	case "minimax":
		return g.createMinimaxSpeech(ctx, r)
	case "eleven-speech":
		return g.createElevenSpeech(ctx, r)
	case "eleven-music":
		return g.createElevenMusic(ctx, r)
	case "mureka":
		return g.createMureka(ctx, r)
	default:
		return ProviderJob{}, nil, &Error{"CONTROL_UNSUPPORTED", "This audio model has no adapter.", "not_dispatched", false}
	}
}

func audioRateFormat(in SpeechInput) (int, string) {
	rate, format := in.SampleRate, in.Format
	if rate == 0 {
		rate = 24000
	}
	if format == "" {
		format = "wav"
	}
	return rate, format
}

func audioMIME(format string) (string, string) {
	switch format {
	case "mp3":
		return "audio/mpeg", "speech.mp3"
	case "pcm":
		return "audio/L16", "speech.pcm"
	case "ogg_opus", "opus":
		return "audio/ogg", "speech.ogg"
	default:
		return "audio/wav", "speech.wav"
	}
}

func (g *Gateway) createSeedAudio(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	rate, format := audioRateFormat(*r.Speech)
	body := map[string]any{"model": "seed-audio-1.0", "text_prompt": r.Speech.Text, "audio_config": map[string]any{"format": format, "sample_rate": rate}}
	var out struct {
		Code             int     `json:"code"`
		Message          string  `json:"message"`
		Audio            string  `json:"audio"`
		URL              string  `json:"url"`
		OriginalDuration float64 `json:"original_duration"`
	}
	headers := map[string]string{"Authorization": "-", "X-Api-Key": g.AudioSeed.APIKey}
	if err := g.providerJSONWith(ctx, g.AudioSeed, "POST", apiRoot(g.AudioSeed.Endpoint)+"/api/v3/tts/create", body, r.OperationID, &out, headers); err != nil {
		return ProviderJob{}, nil, err
	}
	if out.URL == "" && out.Audio == "" {
		return ProviderJob{}, nil, &Error{"PROVIDER_AUDIO_FAILED", "Seed Audio did not return audio.", "confirmed_failed", false}
	}
	job := ProviderJob{Kind: "seed-audio", ID: r.OperationID, DownloadURL: out.URL, OutputSeconds: int(out.OriginalDuration + 0.5)}
	if out.URL != "" {
		return job, nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(out.Audio)
	if err != nil || len(raw) == 0 {
		return ProviderJob{}, nil, &Error{"PROVIDER_RESPONSE_INVALID", "Seed Audio returned audio that could not be read.", "unknown_outcome", false}
	}
	mime, name := audioMIME(format)
	return job, &inlineAudio{Data: raw, MIME: mime, Name: name}, nil
}

type minimaxSpeechResult struct {
	job    ProviderJob
	inline *inlineAudio
}

func (g *Gateway) createMinimaxSpeech(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	rate, format := audioRateFormat(*r.Speech)
	apiFormat := format
	if format == "ogg_opus" {
		apiFormat = "opus"
	}
	apiModel := "speech-2.8-turbo"
	switch r.Speech.Model {
	case "minimax-speech-2.8-hd":
		apiModel = "speech-2.8-hd"
	case "minimax-speech-2.6-hd":
		apiModel = "speech-2.6-hd"
	case "minimax-speech-2.6-turbo":
		apiModel = "speech-2.6-turbo"
	}
	language := "auto"
	if r.Speech.Language == "Chinese" {
		language = "Chinese"
	} else if r.Speech.Language == "English" {
		language = "English"
	}
	track := g.AudioMinimaxTrack
	if len(track.ConfiguredModes()) == 0 {
		track = DualTrack{Vendor: "minimax"}
		assignByClassification(&track, g.AudioMinimax, false)
	}
	res, err := runBillingFailover(track, apiModel, func(a ChannelAttempt) (minimaxSpeechResult, error) {
		ch := a.Channel
		body := map[string]any{
			"model": apiModel, "text": r.Speech.Text, "stream": false, "language_boost": language, "output_format": "hex",
			"voice_setting": map[string]any{"voice_id": g.AudioMinimaxVoice, "speed": 1, "vol": 1, "pitch": 0},
			"audio_setting": map[string]any{"sample_rate": rate, "bitrate": 128000, "format": apiFormat, "channel": 1},
		}
		var out struct {
			BaseResp struct {
				StatusCode int    `json:"status_code"`
				StatusMsg  string `json:"status_msg"`
			} `json:"base_resp"`
			Data struct {
				Audio  string `json:"audio"`
				Status int    `json:"status"`
			} `json:"data"`
		}
		if err := g.providerJSON(ctx, ch, "POST", apiRoot(ch.Endpoint)+"/v1/t2a_v2", body, r.OperationID, &out); err != nil {
			return minimaxSpeechResult{}, err
		}
		if out.BaseResp.StatusCode != 0 || out.Data.Audio == "" {
			return minimaxSpeechResult{}, &Error{"PROVIDER_AUDIO_FAILED", "MiniMax speech rejected this request.", "confirmed_failed", false}
		}
		raw, err := hex.DecodeString(out.Data.Audio)
		if err != nil || len(raw) == 0 {
			return minimaxSpeechResult{}, &Error{"PROVIDER_RESPONSE_INVALID", "MiniMax speech returned audio that could not be read.", "unknown_outcome", false}
		}
		mime, name := audioMIME(format)
		g.AudioMinimax = ch
		return minimaxSpeechResult{job: ProviderJob{Kind: "minimax-speech", ID: r.OperationID}, inline: &inlineAudio{Data: raw, MIME: mime, Name: name}}, nil
	})
	if err != nil {
		return ProviderJob{}, nil, err
	}
	return res.job, res.inline, nil
}

func (g *Gateway) createElevenSpeech(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	return g.createEleven(ctx, r, "eleven_v3", true)
}

func (g *Gateway) createElevenMusic(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	return g.createEleven(ctx, r, "music_v2_5", false)
}

func (g *Gateway) createEleven(ctx context.Context, r Request, model string, speech bool) (ProviderJob, *inlineAudio, error) {
	rate, format := audioRateFormat(*r.Speech)
	output := elevenOutput(format, rate)
	var endpoint string
	var body map[string]any
	if speech {
		voice := url.PathEscape(g.AudioElevenVoice)
		endpoint = apiRoot(g.AudioEleven.Endpoint) + "/v1/text-to-speech/" + voice + "?output_format=" + output
		body = map[string]any{"text": r.Speech.Text, "model_id": model}
	} else {
		endpoint = apiRoot(g.AudioEleven.Endpoint) + "/v1/music?output_format=" + output
		body = map[string]any{"prompt": r.Speech.Text, "model_id": model}
	}
	raw, mime, err := g.providerBytes(ctx, g.AudioEleven, endpoint, body, r.OperationID, map[string]string{"Authorization": "-", "xi-api-key": g.AudioEleven.APIKey})
	if err != nil {
		return ProviderJob{}, nil, err
	}
	if mime == "" || mime == "application/json" {
		mime, _ = audioMIME(format)
	}
	_, name := audioMIME(format)
	return ProviderJob{Kind: "eleven-audio", ID: r.OperationID}, &inlineAudio{Data: raw, MIME: mime, Name: name}, nil
}

func (g *Gateway) createMureka(ctx context.Context, r Request) (ProviderJob, *inlineAudio, error) {
	body := map[string]any{"prompt": r.Speech.Text, "model": "mureka-8"}
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := g.providerJSON(ctx, g.AudioMureka, "POST", apiRoot(g.AudioMureka.Endpoint)+"/v1/song/easy-generate", body, r.OperationID, &out); err != nil {
		return ProviderJob{}, nil, err
	}
	if out.ID == "" {
		return ProviderJob{}, nil, &Error{"PROVIDER_RESPONSE_INVALID", "Mureka did not return a task id.", "unknown_outcome", false}
	}
	return ProviderJob{Kind: "mureka-song", ID: out.ID}, nil, nil
}

func (g *Gateway) queryMureka(ctx context.Context, job ProviderJob) (videoState, error) {
	var out struct {
		Status   string `json:"status"`
		AudioURL string `json:"audio_url"`
		Choices  []struct {
			URL string `json:"url"`
		} `json:"choices"`
	}
	if err := g.providerJSON(ctx, g.AudioMureka, "GET", apiRoot(g.AudioMureka.Endpoint)+"/v1/song/query/"+url.PathEscape(job.ID), nil, job.ID, &out); err != nil {
		return videoState{}, err
	}
	status := strings.ToLower(out.Status)
	switch status {
	case "succeeded", "success", "completed":
		link := out.AudioURL
		if link == "" && len(out.Choices) > 0 {
			link = out.Choices[0].URL
		}
		return videoState{ID: job.ID, Status: "succeeded", URL: link}, nil
	case "failed", "error", "cancelled":
		return videoState{ID: job.ID, Status: "failed"}, nil
	default:
		return videoState{ID: job.ID, Status: "pending"}, nil
	}
}

func (g *Gateway) providerBytes(ctx context.Context, c Channel, endpoint string, body any, operationID string, headers map[string]string) ([]byte, string, error) {
	rawBody, err := json.Marshal(body)
	if err != nil {
		return nil, "", &Error{"REQUEST_INVALID", "Invalid provider request.", "not_dispatched", false}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return nil, "", &Error{"REQUEST_INVALID", "Invalid provider request.", "not_dispatched", false}
	}
	for key, value := range headers {
		if value == "-" {
			continue
		}
		req.Header.Set(key, value)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Request-Id", operationID)
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second}
	}
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("provider redirect disabled") }
	response, err := clone.Do(req)
	if err != nil {
		return nil, "", &Error{"PROVIDER_OUTCOME_UNKNOWN", "No confirmed provider response. Do not repeat generation.", "unknown_outcome", false}
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 20<<20+1))
	if err != nil || len(raw) > 20<<20 {
		return nil, "", &Error{"PROVIDER_RESPONSE_INVALID", "Provider response was incomplete or invalid; do not repeat generation.", "unknown_outcome", false}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if response.StatusCode >= 500 {
			certainty = "unknown_outcome"
		}
		return nil, "", &Error{fmt.Sprintf("PROVIDER_HTTP_%d", response.StatusCode), "Provider did not confirm the requested result.", certainty, false}
	}
	return raw, response.Header.Get("Content-Type"), nil
}

func (g *Gateway) finishInlineAudio(ctx context.Context, r Request, job ProviderJob, inline *inlineAudio) (Result, error) {
	channel := g.speechChannel(r.Speech.Model)
	job.ConfigurationID = channelFingerprint(channel)
	job.DownloadURL = ""
	if err := r.Checkpoint(ctx, job); err != nil {
		return Result{ProviderJob: &job, ProviderRequestID: job.ID, Outcome: "accepted", UsageCertainty: "unreported"}, &Error{"PROVIDER_RECEIPT_STORAGE_FAILED", "Provider accepted the request but its durable receipt could not be confirmed. Do not repeat generation.", "unknown_outcome", false}
	}
	provenance := map[string]any{"providerJobId": job.ID, "providerProtocol": job.Kind, "generationMode": "text_to_audio", "characters": utf8.RuneCountInString(r.Speech.Text)}
	return Result{ProviderJob: &job, ProviderRequestID: job.ID, Outcome: "confirmed_succeeded", UsageCertainty: "characters_known_price_unknown", Artifacts: []Artifact{{MIME: inline.MIME, Data: inline.Data, Name: inline.Name, Provenance: provenance}}}, nil
}
