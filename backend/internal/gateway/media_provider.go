package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"orafo/internal/netpolicy"
)

type SpeechInput struct {
	Text       string `json:"text"`
	Voice      string `json:"voice"`
	Language   string `json:"language"`
	Model      string `json:"model,omitempty"`
	SampleRate int    `json:"sampleRate,omitempty"`
	Format     string `json:"format,omitempty"`
}
type VideoInput struct {
	DurationSeconds int    `json:"durationSeconds"`
	Resolution      string `json:"resolution"`
	Ratio           string `json:"ratio"`
	Model           string `json:"model,omitempty"`
}

// ProviderJob preserves the identity of a possibly dispatched, possibly billable
// request. SoVITS records its retrieval identity before dispatch; this alone
// does not prove acceptance or success.
// Only trusted gateway code creates it. DownloadURL may be a signed temporary
// address; RequestHash binds private input material. Keep these and the
// configuration fingerprint in protected attempt storage, never public views.
type ProviderJob struct {
	ConfigurationID string `json:"configurationId"`
	RequestHash     string `json:"requestHash,omitempty"`
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	DownloadURL     string `json:"downloadUrl,omitempty"`
	Characters      int    `json:"characters,omitempty"`
	OutputSeconds   int    `json:"outputSeconds,omitempty"`
}

func configureMedia(g *Gateway) *Gateway {
	g.ASR = Channel{os.Getenv("ORAFO_ASR_ENDPOINT"), os.Getenv("ORAFO_ASR_MODEL"), os.Getenv("ORAFO_ASR_API_KEY"), os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"}
	g.Speech = Channel{os.Getenv("ORAFO_TTS_ENDPOINT"), os.Getenv("ORAFO_TTS_MODEL"), os.Getenv("ORAFO_TTS_API_KEY"), os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"}
	g.Video = Channel{os.Getenv("ORAFO_VIDEO_ENDPOINT"), os.Getenv("ORAFO_VIDEO_MODEL"), os.Getenv("ORAFO_VIDEO_API_KEY"), os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"}
	// A test fixture may return media from its own literal loopback origin.
	// This is separate from provider HTTP permission and never enables private
	// network downloads for ordinary test or production channels.
	if os.Getenv("ORAFO_PROFILE") == "test" && os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true" {
		g.fixtureMediaDownloadOrigin = os.Getenv("ORAFO_FIXTURE_MEDIA_DOWNLOAD_ORIGIN")
	}
	g.SpeechVoice = os.Getenv("ORAFO_TTS_VOICE")
	g.SpeechProtocol = os.Getenv("ORAFO_TTS_PROVIDER")
	g.AudioMinimaxVoice = os.Getenv("ORAFO_AUDIO_MINIMAX_VOICE")
	g.AudioElevenVoice = os.Getenv("ORAFO_AUDIO_ELEVEN_VOICE")
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	g.AudioSeed = audioChannel(os.Getenv("ORAFO_AUDIO_SEED_ENDPOINT"), "https://openspeech.bytedance.com", "seed-audio-1.0", os.Getenv("ORAFO_AUDIO_SEED_API_KEY"), allowHTTP)
	g.AudioMinimax = audioChannel(os.Getenv("ORAFO_AUDIO_MINIMAX_ENDPOINT"), "https://api.minimaxi.com", "speech-2.8-hd", os.Getenv("ORAFO_AUDIO_MINIMAX_API_KEY"), allowHTTP)
	g.AudioEleven = audioChannel(os.Getenv("ORAFO_AUDIO_ELEVEN_ENDPOINT"), "https://api.elevenlabs.io", "eleven_v3", os.Getenv("ORAFO_AUDIO_ELEVEN_API_KEY"), allowHTTP)
	g.AudioMureka = audioChannel(os.Getenv("ORAFO_AUDIO_MUREKA_ENDPOINT"), "https://api.mureka.ai", "mureka-8", os.Getenv("ORAFO_AUDIO_MUREKA_API_KEY"), allowHTTP)
	g.AudioSovits, g.AudioSovitsVoices = sovitsChannel()
	g.VideoProtocol = os.Getenv("ORAFO_VIDEO_PROVIDER")
	g.VideoDraft = os.Getenv("ORAFO_VIDEO_DRAFT") == "true"
	g.Dictation = dictationChannel()
	return g
}

// Voice input uses Qwen ASR. It reuses the DashScope speech key unless a dictation channel is set on its own.
func dictationChannel() Channel {
	endpoint := os.Getenv("ORAFO_DICTATION_ENDPOINT")
	if endpoint == "" {
		endpoint = os.Getenv("ORAFO_TTS_ENDPOINT")
	}
	key := os.Getenv("ORAFO_DICTATION_API_KEY")
	if key == "" {
		key = os.Getenv("ORAFO_TTS_API_KEY")
	}
	model := os.Getenv("ORAFO_DICTATION_MODEL")
	if model == "" {
		model = "qwen3-asr-flash"
	}
	return Channel{endpoint, model, key, os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"}
}
func channelFingerprint(c Channel) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.Endpoint+"\x00"+c.Model+"\x00"+c.APIKey)))
}
func (g *Gateway) mediaCapabilities() []Capability {
	speech := Capability{ID: "audio.tts", Modality: "speech", Model: g.Speech.Model, Available: channelValid(g.Speech) && g.SpeechProtocol == "dashscope", Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_only_completed_audio_can_be_recovered", Controls: []string{"text", "voice", "language"}}
	limits, supported := videoLimits(g.VideoProtocol, g.Video.Model, g.VideoDraft)
	video := Capability{ID: "video.generate", Modality: "video", Model: g.Video.Model, Available: channelValid(g.Video) && supported, Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_only_remote_task_may_continue", Controls: []string{"prompt", "durationSeconds", "resolution", "ratio"}}
	speech.Parameters = map[string]Parameter{
		"text":     {Type: "string", Required: true, MaxLength: 600},
		"voice":    {Type: "string", Required: true, MaxLength: 100, Default: g.SpeechVoice},
		"language": {Type: "enum", Required: true, Options: []string{"Auto", "Chinese", "English", "German", "Italian", "Portuguese", "Spanish", "Japanese", "Korean", "French", "Russian"}, Default: "Chinese"},
	}
	if !supported {
		limits.min, limits.max, limits.resolutions, limits.defaultResolution, limits.ratios, limits.defaultRatio = 4, 15, []string{"768P", "2K"}, "768P", []string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}, "16:9"
	}
	video.Parameters = map[string]Parameter{
		"prompt":          {Type: "string", Required: true},
		"durationSeconds": {Type: "integer", Required: true, Minimum: limits.min, Maximum: limits.max, Default: limits.min},
		"resolution":      {Type: "enum", Required: true, Options: limits.resolutions, Default: limits.defaultResolution},
		"ratio":           {Type: "enum", Required: true, Options: limits.ratios, Default: limits.defaultRatio},
	}
	if g.VideoProtocol == "minimax-hailuo" && supported {
		video.Parameters["durationSeconds"] = Parameter{Type: "integer", Required: true, Minimum: 6, Maximum: 10, Default: 6, Options: []string{"6", "10"}}
	}
	for _, c := range []*Capability{&speech, &video} {
		if !c.Available {
			c.Reason = "Configure a supported provider, endpoint, model and key in backend environment settings."
		}
	}
	return append([]Capability{speech, video}, g.catalogAudioCapabilities()...)
}
func (g *Gateway) validateMedia(r Request) error {
	bad := func(message string) error { return &Error{"CONTROL_UNSUPPORTED", message, "not_dispatched", false} }
	if r.Count != 1 || r.ImageEdit != nil || len(r.Tools) > 0 || r.Size != "" {
		return bad("Media generation requires exactly one output and explicit modality controls.")
	}
	ready := false
	for _, c := range g.mediaCapabilities() {
		if c.Modality == r.Modality && c.Available {
			ready = true
		}
	}
	if !ready {
		return &Error{"PROVIDER_NOT_CONFIGURED", "No supported media provider is configured.", "not_dispatched", false}
	}
	if r.Modality == "speech" {
		if r.Speech == nil || r.Video != nil {
			return bad("Speech requires exact text, voice and language.")
		}
		if catalogAudio(r.Speech.Model) != "" {
			if err := g.validateCatalogAudio(r); err != nil {
				return err
			}
		} else {
			if !(channelValid(g.Speech) && g.SpeechProtocol == "dashscope") {
				return &Error{"PROVIDER_NOT_CONFIGURED", "No supported speech provider is configured for this model.", "not_dispatched", false}
			}
			v := r.Speech
			if strings.TrimSpace(v.Text) == "" || utf8.RuneCountInString(v.Text) > 600 {
				return bad("Speech text must contain 1–600 characters; it is never silently truncated.")
			}
			if strings.TrimSpace(v.Voice) == "" && g.SpeechVoice == "" {
				return bad("Choose a configured voice.")
			}
			if len(v.Voice) > 100 {
				return bad("Invalid voice name.")
			}
			if !contains([]string{"Auto", "Chinese", "English", "German", "Italian", "Portuguese", "Spanish", "Japanese", "Korean", "French", "Russian"}, v.Language) {
				return bad("Choose a supported speech language.")
			}
		}
	} else {
		if r.Video == nil || r.Speech != nil {
			return bad("Video requires duration, resolution and aspect ratio.")
		}
		v := r.Video
		if g.VideoProtocol == "minimax-hailuo" && (v.DurationSeconds != 6 && v.DurationSeconds != 10 || v.Resolution == "1080P" && v.DurationSeconds != 6) {
			return bad("Hailuo supports 6 or 10 seconds; 1080P supports only 6 seconds.")
		}
		model, modelErr := g.selectedVideoModel(r)
		if modelErr != nil {
			return modelErr
		}
		limits, ok := videoLimits(g.VideoProtocol, model, g.VideoDraft)
		if !ok {
			return bad("The selected video model does not support these duration, resolution or ratio controls.")
		}
		ratios := limits.ratios
		if r.Reference != nil {
			if limits.firstFrame == "" {
				return bad("This video model has no implemented first-frame input.")
			}
			if limits.firstFrame == "adaptive" {
				ratios = []string{"adaptive"}
			}
		} else if limits.firstFrame == "required" {
			return bad("This video model requires one first-frame image.")
		}
		if v.DurationSeconds < limits.min || v.DurationSeconds > limits.max || !contains(limits.resolutions, v.Resolution) || !contains(ratios, v.Ratio) {
			return bad("The selected video model does not support these duration, resolution or ratio controls.")
		}
		if strings.TrimSpace(mediaPrompt(r)) == "" {
			return bad("Video prompt is required.")
		}
	}
	if r.Checkpoint == nil {
		return &Error{"DURABLE_RECEIPT_REQUIRED", "A durable provider receipt callback is required before media dispatch.", "not_dispatched", false}
	}
	return nil
}
func contains(values []string, v string) bool {
	for _, s := range values {
		if v == s {
			return true
		}
	}
	return false
}
func mediaPrompt(r Request) string {
	var p []string
	for _, m := range r.Messages {
		p = append(p, m.Content)
	}
	return strings.Join(p, "\n\n")
}
func apiRoot(endpoint string) string {
	root := strings.TrimRight(endpoint, "/")
	root = strings.TrimSuffix(root, "/compatible-mode/v1")
	root = strings.TrimSuffix(root, "/v1")
	return strings.TrimSuffix(root, "/v2")
}
func (g *Gateway) providerJSON(ctx context.Context, c Channel, method, endpoint string, body any, operationID string, out any) error {
	return g.providerJSONWith(ctx, c, method, endpoint, body, operationID, out, nil)
}

func (g *Gateway) providerJSONWith(ctx context.Context, c Channel, method, endpoint string, body any, operationID string, out any, headers map[string]string) error {
	var input io.Reader
	if body != nil {
		raw, e := json.Marshal(body)
		if e != nil {
			return e
		}
		input = bytes.NewReader(raw)
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, input)
	if e != nil {
		return &Error{"REQUEST_INVALID", "Invalid provider request.", "not_dispatched", false}
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	for key, value := range headers {
		if value == "-" {
			req.Header.Del(key)
			continue
		}
		req.Header.Set(key, value)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Request-Id", operationID)
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	// Never forward a credential to a redirected origin, including with injected clients.
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("provider redirect disabled") }
	response, e := clone.Do(req)
	if e != nil {
		return &Error{"PROVIDER_OUTCOME_UNKNOWN", "No confirmed provider response. Do not repeat generation.", "unknown_outcome", false}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if response.StatusCode >= 500 {
			certainty = "unknown_outcome"
		}
		return &Error{fmt.Sprintf("PROVIDER_HTTP_%d", response.StatusCode), "Provider did not confirm the requested result.", certainty, false}
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 2<<20+1))
	if e != nil || len(raw) > 2<<20 || json.Unmarshal(raw, out) != nil {
		return &Error{"PROVIDER_RESPONSE_INVALID", "Provider response was incomplete or invalid; do not repeat generation.", "unknown_outcome", false}
	}
	return nil
}
func (g *Gateway) generateMedia(ctx context.Context, r Request) (Result, error) {
	var job ProviderJob
	if r.Modality == "speech" && catalogAudio(r.Speech.Model) != "" {
		created, inline, err := g.createCatalogAudio(ctx, r)
		if err != nil {
			if created.ID != "" {
				outcome := "unknown_outcome"
				if providerError, ok := err.(*Error); ok && providerError.Certainty == "confirmed_failed" {
					outcome = "confirmed_failed"
				}
				return Result{ProviderJob: &created, ProviderRequestID: created.ID, Outcome: outcome, UsageCertainty: "unreported"}, err
			}
			return Result{}, err
		}
		if inline != nil {
			return g.finishInlineAudio(ctx, r, created, inline)
		}
		job = created
	} else if r.Modality == "speech" {
		voice := r.Speech.Voice
		if voice == "" {
			voice = g.SpeechVoice
		}
		body := map[string]any{"model": g.Speech.Model, "input": map[string]any{"text": r.Speech.Text, "voice": voice, "language_type": r.Speech.Language}}
		var v struct {
			RequestID string `json:"request_id"`
			Code      string `json:"code"`
			Output    struct {
				Audio struct {
					URL string `json:"url"`
				} `json:"audio"`
			} `json:"output"`
			Usage struct {
				Characters int `json:"characters"`
			} `json:"usage"`
		}
		if err := g.providerJSON(ctx, g.Speech, "POST", apiRoot(g.Speech.Endpoint)+"/api/v1/services/aigc/multimodal-generation/generation", body, r.OperationID, &v); err != nil {
			return Result{}, err
		}
		if v.Code != "" {
			return Result{}, &Error{"PROVIDER_TTS_REJECTED", "Speech provider rejected this request.", "confirmed_failed", false}
		}
		if v.RequestID == "" || v.Output.Audio.URL == "" {
			return Result{}, &Error{"PROVIDER_RESPONSE_INVALID", "Speech provider did not return an audio receipt.", "unknown_outcome", false}
		}
		job = ProviderJob{Kind: "dashscope-tts", ID: v.RequestID, DownloadURL: v.Output.Audio.URL, Characters: v.Usage.Characters}
	} else {
		created, err := g.createVideo(ctx, r)
		if err != nil {
			return Result{}, err
		}
		job = created
	}
	channel := g.Video
	if r.Modality == "speech" {
		channel = g.speechChannel(r.Speech.Model)
	}
	job.ConfigurationID = channelFingerprint(channel)
	receipt := Result{ProviderJob: &job, ProviderRequestID: job.ID, Outcome: "accepted", UsageCertainty: "unreported"}
	if err := r.Checkpoint(ctx, job); err != nil {
		return receipt, &Error{"PROVIDER_RECEIPT_STORAGE_FAILED", "Provider accepted the request but its durable receipt could not be confirmed. Do not repeat generation.", "unknown_outcome", false}
	}
	return g.ResumeProvider(ctx, r, job)
}

// ResumeProvider performs GET operations only. A caller may safely recover an
// accepted task after worker restart without creating another billable request.
func (g *Gateway) ResumeProvider(ctx context.Context, r Request, job ProviderJob) (Result, error) {
	result := Result{ProviderJob: &job, ProviderRequestID: job.ID, Outcome: "accepted", UsageCertainty: "unreported"}
	if job.Kind == "gptsovits-tts" {
		result.Outcome = "unknown_outcome"
	}
	pending := func(message string) (Result, error) {
		return result, &Error{"PROVIDER_RECONCILE_REQUIRED", message, "accepted_pending", false}
	}
	if job.ID == "" || len(job.ID) > 200 {
		return pending("Stored provider receipt is invalid.")
	}
	if job.Kind == "gptsovits-tts" && !SovitsReceiptMatches(r, job) {
		return pending("The original bridge receipt does not match its frozen speech request.")
	}
	channel := g.Video
	if r.Modality == "speech" {
		if r.Speech == nil {
			return pending("The original speech request is unavailable.")
		}
		channel = g.speechChannel(r.Speech.Model)
	}
	if job.ConfigurationID != channelFingerprint(channel) {
		if job.Kind != "gptsovits-tts" {
			if original := g.billingReceiptGateway(r, job.ConfigurationID); original != nil {
				return original.ResumeProvider(ctx, r, job)
			}
		}
		return pending("The configured provider account or model changed; restore the original configuration to retrieve this receipt.")
	}
	if job.Kind == "gptsovits-tts" {
		return g.resumeSovitsAudio(ctx, r, job)
	}
	retrievalCtx := ctx
	if videoReceipt(job.Kind) {
		if r.Modality != "video" || !channelValid(g.Video) {
			return pending("The original video provider is unavailable.")
		}
		// Preserve the parent activity's final persistence window. This bound
		// covers query and download so either can settle accepted_pending safely.
		var cancel context.CancelFunc
		retrievalCtx, cancel = g.videoRetrievalContext(ctx)
		defer cancel()
		for {
			state, err := g.queryVideo(retrievalCtx, r, job)
			if err != nil {
				return pending("Video receipt is retained. Query this same task after the connection recovers.")
			}
			if state.ID != "" && state.ID != job.ID {
				return pending("Provider task identity did not match its receipt.")
			}
			switch state.Status {
			case "succeeded":
				if state.URL == "" {
					return pending("Provider reported success without a download address.")
				}
				job.DownloadURL = state.URL
				job.OutputSeconds = state.Seconds
			case "failed":
				result.Outcome = "confirmed_failed"
				message := "The provider confirmed that the video task did not succeed."
				if state.FailureDetail != "" {
					message += " Provider reason: " + state.FailureDetail
				}
				return result, &Error{"PROVIDER_VIDEO_FAILED", message, "confirmed_failed", false}
			case "pending":
				interval := g.PollInterval
				if interval <= 0 {
					interval = 5 * time.Second
				}
				timer := time.NewTimer(interval)
				select {
				case <-retrievalCtx.Done():
					timer.Stop()
					return pending("Polling stopped; the accepted provider task can still be queried.")
				case <-timer.C:
				}
				continue
			default:
				return pending("Provider reported an unrecognized task state; its receipt is preserved.")
			}
			break
		}
	} else if job.Kind == "mureka-song" {
		if r.Modality != "speech" {
			return pending("Stored provider receipt does not match the requested modality.")
		}
		state, err := g.queryMureka(retrievalCtx, job)
		if err != nil {
			return pending("Mureka receipt is retained. Query this same task after the connection recovers.")
		}
		switch state.Status {
		case "succeeded":
			if state.URL == "" {
				return pending("Mureka reported success without a download address.")
			}
			job.DownloadURL = state.URL
		case "failed":
			result.Outcome = "confirmed_failed"
			return result, &Error{"PROVIDER_AUDIO_FAILED", "The provider confirmed that the audio task did not succeed.", "confirmed_failed", false}
		default:
			return pending("Mureka is still preparing this song. The original task can still be queried.")
		}
	} else if !immediateAudioReceipt(job.Kind) || r.Modality != "speech" {
		return pending("Stored provider receipt does not match the requested modality.")
	}
	data, mime, err := g.downloadMedia(retrievalCtx, job.DownloadURL, r.Modality)
	if err != nil {
		return pending("Generated media is not yet archived. Retry retrieval of the same provider receipt.")
	}
	name := "speech.wav"
	if r.Modality == "video" {
		name = "video.mp4"
	}
	provenance := map[string]any{"providerJobId": job.ID, "providerProtocol": job.Kind, "generationMode": "text_to_video"}
	if r.Modality == "speech" {
		provenance["generationMode"] = "text_to_speech"
		provenance["characters"] = job.Characters
		result.UsageCertainty = "characters_known_price_unknown"
	} else {
		provenance["outputSeconds"] = job.OutputSeconds
		result.UsageCertainty = "unreported"
		if job.OutputSeconds > 0 {
			result.UsageCertainty = "duration_known_price_unknown"
		}
	}
	result.Artifacts = []Artifact{{MIME: mime, Data: data, Name: name, Provenance: provenance}}
	result.Outcome = "confirmed_succeeded"
	// The permanent artifact replaces temporary download addresses in settled results.
	job.DownloadURL = ""
	result.ProviderJob = &job
	return result, nil
}

func (g *Gateway) videoRetrievalContext(ctx context.Context) (context.Context, context.CancelFunc) {
	window := g.VideoRetrievalTimeout
	if window <= 0 {
		window = 3 * time.Minute
	}
	deadline := time.Now().Add(window)
	if parent, ok := ctx.Deadline(); ok && parent.Add(-30*time.Second).Before(deadline) {
		deadline = parent.Add(-30 * time.Second)
	}
	return context.WithDeadline(ctx, deadline)
}

func publicIP(ip net.IP) bool {
	return netpolicy.IsPublicIP(ip)
}
func guardedDownloadClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("no public address")
		}
		for _, ip := range ips {
			if !publicIP(ip.IP) {
				return nil, errors.New("non-public download address")
			}
		}
		d := net.Dialer{Timeout: 20 * time.Second}
		var last error
		for _, ip := range ips {
			c, e := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if e == nil {
				return c, nil
			}
			last = e
		}
		return nil, last
	}
	return &http.Client{Timeout: 180 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("download redirect disabled") }}
}

func (g *Gateway) fixtureMediaClient(target *url.URL, modality string) *http.Client {
	origin, err := url.Parse(g.fixtureMediaDownloadOrigin)
	if err != nil || origin.Scheme != "http" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") {
		return nil
	}
	ip, port := net.ParseIP(origin.Hostname()), origin.Port()
	portNumber, err := strconv.Atoi(port)
	if ip == nil || !ip.IsLoopback() || err != nil || portNumber < 1 || portNumber > 65535 || target.Scheme != origin.Scheme || target.Host != origin.Host {
		return nil
	}
	var channel Channel
	switch modality {
	case "video":
		channel = g.Video
	case "speech":
		channel = g.Speech
	default:
		return nil
	}
	provider, err := url.Parse(channel.Endpoint)
	if err != nil || !channel.AllowHTTP || provider.User != nil || provider.Scheme != origin.Scheme || provider.Host != origin.Host {
		return nil
	}
	// Pin the literal address and port; do not use proxies, DNS or redirects.
	address := net.JoinHostPort(ip.String(), port)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, requested string) (net.Conn, error) {
		if requested != address {
			return nil, errors.New("fixture download origin changed")
		}
		dialer := net.Dialer{Timeout: 20 * time.Second}
		return dialer.DialContext(ctx, network, address)
	}
	return &http.Client{Timeout: 180 * time.Second, Transport: transport}
}

func (g *Gateway) downloadMedia(ctx context.Context, raw, modality string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, "", errors.New("invalid media URL")
	}
	// DashScope's signed OSS examples use HTTP; the same signature works over TLS.
	if u.Scheme == "http" && strings.HasSuffix(u.Hostname(), ".aliyuncs.com") {
		u.Scheme = "https"
	}
	client := g.DownloadClient
	if client == nil && u.Scheme == "http" {
		client = g.fixtureMediaClient(u, modality)
	}
	if u.Scheme != "https" && !(client != nil && u.Scheme == "http" && (g.Speech.AllowHTTP || g.Video.AllowHTTP)) {
		return nil, "", errors.New("HTTPS media URL required")
	}
	if client == nil {
		client = guardedDownloadClient()
	}
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("download redirect disabled") }
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	response, err := clone.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", errors.New("media download failed")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 100<<20+1))
	if err != nil || len(data) == 0 || len(data) > 100<<20 {
		return nil, "", errors.New("media download incomplete or oversized")
	}
	mime := http.DetectContentType(data)
	if modality == "speech" && !strings.HasPrefix(mime, "audio/") {
		return nil, "", errors.New("not an audio file")
	}
	if modality == "video" && !strings.HasPrefix(mime, "video/") {
		return nil, "", errors.New("not a video file")
	}
	return data, mime, nil
}
