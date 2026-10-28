// Package gateway owns protocol adaptation, never task permissions or artifact adoption.
package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Capability struct {
	ID           string               `json:"id"`
	Modality     string               `json:"modality"`
	Model        string               `json:"model"`
	Available    bool                 `json:"available"`
	Reason       string               `json:"reason,omitempty"`
	Verification string               `json:"verification"`
	Tools        bool                 `json:"tools"`
	MaxOutputs   int                  `json:"maxOutputs"`
	Idempotency  bool                 `json:"idempotency"`
	Cancellation string               `json:"cancellation"`
	Controls     []string             `json:"controls"`
	Parameters   map[string]Parameter `json:"parameters,omitempty"`
}

// Parameter describes only controls implemented by this adapter. UI consumers
// use this same declaration as preflight instead of inventing model settings.
type Parameter struct {
	Type      string   `json:"type"`
	Required  bool     `json:"required"`
	Minimum   int      `json:"minimum,omitempty"`
	Maximum   int      `json:"maximum,omitempty"`
	MaxLength int      `json:"maxLength,omitempty"`
	Options   []string `json:"options,omitempty"`
	Default   any      `json:"default,omitempty"`
}
type Message struct {
	Role             string          `json:"role"`
	Content          string          `json:"content,omitempty"`
	ToolCalls        []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
	ReasoningDetails json.RawMessage `json:"reasoning_details,omitempty"`
	Images           []VisionImageV1 `json:"images,omitempty"`
}
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
type Request struct {
	ImageReferencePlan *ImageReferenceProviderPlanV1            `json:"imageReferencePlan,omitempty"`
	ImageReferences    *ImageReferenceInputV1                   `json:"-"`
	ReferenceAssetIDs  []string                                 `json:"referenceAssetIds,omitempty"`
	RunID              string                                   `json:"runId,omitempty"`
	Reference          *ReferenceImage                          `json:"-"`
	OperationID        string                                   `json:"operationId"`
	Modality           string                                   `json:"modality"`
	Messages           []Message                                `json:"messages"`
	Count              int                                      `json:"count"`
	Size               string                                   `json:"size,omitempty"`
	MaxOutputTokens    int                                      `json:"maxOutputTokens"`
	Tools              []any                                    `json:"tools,omitempty"`
	ImageEdit          *ImageEditInput                          `json:"imageEdit,omitempty"`
	Text               *TextInput                               `json:"text,omitempty"`
	Speech             *SpeechInput                             `json:"speech,omitempty"`
	Video              *VideoInput                              `json:"video,omitempty"`
	ImageProvider      string                                   `json:"imageProvider,omitempty"`
	Checkpoint         func(context.Context, ProviderJob) error `json:"-"`
}
type Artifact struct {
	MIME       string         `json:"mime"`
	Data       []byte         `json:"-"`
	Name       string         `json:"name"`
	Provenance map[string]any `json:"provenance,omitempty"`
}
type Result struct {
	Execution         *ExecutionSummary `json:"execution,omitempty"`
	Text              string            `json:"text,omitempty"`
	Continuation      *Message          `json:"continuation,omitempty"`
	ProviderJob       *ProviderJob      `json:"providerJob,omitempty"`
	ToolCalls         []ToolCall        `json:"toolCalls,omitempty"`
	ToolMessages      []Message         `json:"toolMessages,omitempty"`
	ProviderRequestID string            `json:"providerRequestId,omitempty"`
	FinishReason      string            `json:"finishReason,omitempty"`
	InputTokens       int               `json:"inputTokens"`
	OutputTokens      int               `json:"outputTokens"`
	Artifacts         []Artifact        `json:"-"`
	ArtifactRefs      []string          `json:"artifactRefs,omitempty"`
	Outcome           string            `json:"outcome"`
	UsageCertainty    string            `json:"usageCertainty"`
}
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Certainty string `json:"certainty"`
	Retryable bool   `json:"retryable"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

type Channel struct {
	Endpoint, Model, APIKey string
	AllowHTTP               bool
}
type Gateway struct {
	modelMetadata                                      []ModelMetadata
	ASR, Dictation                                     Channel
	Text, Image                                        Channel
	Speech, Video                                      Channel
	AudioSeed, AudioMinimax, AudioEleven, AudioMureka  Channel
	SpeechVoice, SpeechProtocol, VideoProtocol         string
	AudioMinimaxVoice, AudioElevenVoice                string
	VideoDraft                                         bool
	DownloadClient                                     *http.Client
	fixtureMediaDownloadOrigin                         string
	PollInterval                                       time.Duration
	VideoRetrievalTimeout                              time.Duration
	Client                                             *http.Client
	ImageRequestTimeout                                time.Duration
	imageTimeoutInvalid                                bool
	ImageResponseFormat                                string
	TextTokenParameter                                 string
	TextThinking                                       string
	ImageEditEndpoint                                  string
	ImageEditProtocol, ImageEditModel, ImageEditAPIKey string
	ImageEditAllowHTTP                                 bool
	ImageProtocol                                      string
	QwenImage, LocalImage                              Channel
	Decision                                           Channel
	DecisionProvider                                   string
	// Dual-track billing: subscription preferred with paygo fallback (video prefers paygo).
	TextTrack, ImageTrack, ASRTrack, VideoTrack        DualTrack
	SpeechTrack, DictationTrack, AudioMinimaxTrack     DualTrack
	QwenImageTrack                                     DualTrack
}

func gatewayFromEnv() *Gateway {
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	textTrack := resolveMiniMaxTrack("ORAFO_TEXT", false, minimaxDefaultAPIRoot+"/v1/chat/completions", "MiniMax-M3")
	imageTrack := resolveMiniMaxTrack("ORAFO_IMAGE", false, minimaxDefaultAPIRoot+"/v1/image_generation", "image-01")
	textPref := textTrack.Preferred(firstNonEmpty(os.Getenv("ORAFO_TEXT_MODEL"), "MiniMax-M3"))
	if !channelValid(textPref) {
		textPref = Channel{Endpoint: os.Getenv("ORAFO_TEXT_ENDPOINT"), Model: os.Getenv("ORAFO_TEXT_MODEL"), APIKey: os.Getenv("ORAFO_TEXT_API_KEY"), AllowHTTP: allowHTTP}
	}
	imagePref := imageTrack.Preferred(firstNonEmpty(os.Getenv("ORAFO_IMAGE_MODEL"), "image-01"))
	if !channelValid(imagePref) {
		imagePref = Channel{Endpoint: os.Getenv("ORAFO_IMAGE_ENDPOINT"), Model: os.Getenv("ORAFO_IMAGE_MODEL"), APIKey: os.Getenv("ORAFO_IMAGE_API_KEY"), AllowHTTP: allowHTTP}
	}
	g := configureMedia(&Gateway{
		Text: textPref, Image: imagePref,
		TextTrack: textTrack, ImageTrack: imageTrack,
		Client: &http.Client{Timeout: 180 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("provider redirects are disabled")
		}},
		ImageResponseFormat: os.Getenv("ORAFO_IMAGE_RESPONSE_FORMAT"),
		TextTokenParameter:  os.Getenv("ORAFO_TEXT_TOKEN_PARAMETER"),
		TextThinking:        os.Getenv("ORAFO_TEXT_THINKING"),
		ImageEditEndpoint:   os.Getenv("ORAFO_IMAGE_EDIT_ENDPOINT"),
		ImageEditAllowHTTP:  allowHTTP,
		ImageEditProtocol:   os.Getenv("ORAFO_IMAGE_EDIT_PROTOCOL"),
		ImageEditModel:      os.Getenv("ORAFO_IMAGE_EDIT_MODEL"),
		ImageEditAPIKey:     os.Getenv("ORAFO_IMAGE_EDIT_API_KEY"),
		ImageProtocol:       os.Getenv("ORAFO_IMAGE_PROTOCOL"),
	})
	g.QwenImageTrack = resolveDashScopeQwenImageTrack()
	g.QwenImage = g.QwenImageTrack.Preferred(dashscopeTokenPlanImageModel)
	if !channelValid(g.QwenImage) {
		g.QwenImage = qwenImageFromEnv()
	}
	g.LocalImage = localImageFromEnv()
	g.Decision, g.DecisionProvider = decisionFromEnv()
	return g
}
func channelValid(c Channel) bool {
	u, e := url.Parse(c.Endpoint)
	return e == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || (c.AllowHTTP && u.Scheme == "http")) && c.Model != "" && c.APIKey != ""
}
func (g *Gateway) Capabilities() []Capability {
	result := []Capability{}
	for _, row := range []struct {
		id, mod string
		c       Channel
		tools   bool
	}{{"text.generate", "text", g.Text, true}, {"image.generate", "image", g.Image, false}} {
		cap := Capability{ID: row.id, Modality: row.mod, Model: row.c.Model, Available: channelValid(row.c), Verification: "adapter_implemented_live_unverified", Tools: row.tools, MaxOutputs: 1, Cancellation: "local_request_only_remote_outcome_may_be_unknown", Controls: []string{"prompt"}}
		if row.mod == "image" {
			cap.Controls = append(cap.Controls, "size")
		}
		if !cap.Available {
			cap.Reason = "Configure the endpoint, model and API key in backend environment settings."
		}
		if row.mod == "text" {
			g.describeTextThinking(&cap)
		}
		result = append(result, cap)
	}
	edit := g.imageEditChannel()
	editCap := Capability{ID: "image.edit", Modality: "image", Model: edit.Model, Available: channelValid(edit), Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_request_only_remote_outcome_may_be_unknown", Controls: []string{"prompt", "sourceAssetId", "maskAssetId", "strict_pixel_protection"}}
	if !editCap.Available {
		editCap.Reason = "Configure an image edit endpoint (or an image endpoint ending in /generations), model and API key."
	}
	g.describeDedicatedEdit(&editCap)
	result = append(result, editCap)
	result = append(result, g.mediaCapabilities()...)
	result = append(result, g.referenceCapabilities()...)
	result = append(result, g.imageReferenceCapability())
	result = append(result, g.transcriptionCapability())
	result = append(result, g.dictationCapability())
	result = append(result, g.decisionCapability())
	result = append(result, g.decisionChooseCapability())
	result = append(result, g.decisionScoreCapability())
	result = append(result, g.visionCapability())
	result = append(result, g.namedImageCapabilities()...)
	for _, id := range []string{"music.generate"} {
		result = append(result, Capability{ID: id, Modality: strings.Split(id, ".")[0], Reason: "No verified adapter configured for this capability.", Verification: "not_implemented", Controls: []string{}})
	}
	return result
}

// ImageSizeAllowed is shared by run admission and Validate so both refuse the
// same sizes. MiniMax takes explicit width/height and can draw every project
// ratio; other channels only accept the three OpenAI-style sizes.
func ImageSizeAllowed(protocol, size string) bool {
	switch size {
	case "", "1024x1024", "1536x1024", "1024x1536":
		return true
	case "1536x864", "864x1536", "1152x864", "864x1152", "1024x1280", "1536x656":
		return protocol == "minimax"
	}
	return false
}
func (g *Gateway) Validate(r Request) error {
	if r.Modality == "image" {
		if _, err := g.imageRequestTimeout(); err != nil {
			return err
		}
	}
	if err := g.ValidateTextInput(r.Modality, r.Text); err != nil {
		return err
	}
	if r.ImageProvider == "" && (r.ImageReferencePlan != nil || r.ImageReferences != nil) {
		return g.validateSeedreamReference(r)
	}
	if r.Modality == "text" {
		if err := g.validateTextThinking(); err != nil {
			return err
		}
	}
	if err := g.validateVision(r); err != nil {
		return err
	}
	if err := g.validateReference(r); err != nil {
		return err
	}
	if r.Modality == "speech" || r.Modality == "video" {
		return g.validateMedia(r)
	}
	if r.Modality != "text" && r.Modality != "image" {
		return &Error{"CAPABILITY_UNSUPPORTED", "This modality has no configured adapter.", "not_dispatched", false}
	}
	c := g.Text
	if r.Modality == "image" && r.ImageProvider != "" {
		route, ok := g.lookupImageProvider(r.ImageProvider)
		if !ok {
			return &Error{"PROVIDER_NOT_CONFIGURED", "这个图像模型还没有配置。", "not_dispatched", false}
		}
		c = route.Channel
	} else if r.Modality == "image" {
		c = g.Image
		if r.ImageEdit != nil {
			c = g.imageEditChannel()
		}
	}
	if !channelValid(c) {
		return &Error{"PROVIDER_NOT_CONFIGURED", "Set endpoint, model and key in backend environment settings.", "not_dispatched", false}
	}
	if r.Count < 1 || r.Count > 1 {
		return &Error{"CONTROL_UNSUPPORTED", "This adapter supports one output per request.", "not_dispatched", false}
	}
	if r.ImageEdit != nil {
		if e := g.validateDedicatedEdit(r); e != nil {
			return e
		}
		if r.Modality != "image" || r.ImageEdit.Recipe != ImageEditRecipe || r.ImageEdit.Width < 1 || r.ImageEdit.Height < 1 || len(r.ImageEdit.SourcePNG) == 0 || len(r.ImageEdit.ProviderMaskPNG) == 0 {
			return &Error{"IMAGE_EDIT_INPUT_INVALID", "A fully resolved immutable source and mask are required", "not_dispatched", false}
		}
	}
	if r.Modality == "image" && r.ImageProvider != "" {
		if err := g.validateNamedImage(r); err != nil {
			return err
		}
	}
	if r.Modality == "image" && r.ImageEdit == nil && r.ImageProvider == "" && !ImageSizeAllowed(g.ImageProtocol, r.Size) {
		return &Error{"CONTROL_UNSUPPORTED", "Unsupported image size.", "not_dispatched", false}
	}
	if r.MaxOutputTokens < 1 || r.MaxOutputTokens > 16384 {
		return &Error{"INVALID_TOKEN_LIMIT", "Output limit must be between 1 and 16384 tokens.", "not_dispatched", false}
	}
	if err := g.validateMiniMaxImagePrompt(r); err != nil {
		return err
	}
	return nil
}
func (g *Gateway) Generate(ctx context.Context, r Request) (Result, error) {
	if err := g.Validate(r); err != nil {
		return Result{}, err
	}
	if r.ImageReferencePlan != nil {
		return g.generateSeedreamReference(ctx, r)
	}
	if r.Modality == "speech" || r.Modality == "video" {
		return g.generateMedia(ctx, r)
	}
	if r.ImageEdit != nil {
		return g.generateEdit(ctx, r)
	}
	if r.Modality == "image" && r.ImageProvider != "" {
		return g.generateNamedImage(ctx, r)
	}
	if r.Modality == "text" && len(g.TextTrack.ConfiguredModes()) > 1 {
		model := firstNonEmpty(g.Text.Model, "MiniMax-M3")
		return runBillingFailover(g.TextTrack, model, func(a ChannelAttempt) (Result, error) {
			return g.generateTextOrImage(ctx, r, a.Channel)
		})
	}
	if r.Modality == "image" && g.ImageProtocol == "minimax" && len(g.ImageTrack.ConfiguredModes()) > 1 {
		model := firstNonEmpty(g.Image.Model, "image-01")
		return runBillingFailover(g.ImageTrack, model, func(a ChannelAttempt) (Result, error) {
			return g.generateTextOrImage(ctx, r, a.Channel)
		})
	}
	c := g.Text
	if r.Modality == "image" {
		c = g.Image
	}
	return g.generateTextOrImage(ctx, r, c)
}

func (g *Gateway) generateTextOrImage(ctx context.Context, r Request, c Channel) (Result, error) {
	imageAdapter := ""
	body := map[string]any{"model": c.Model, "messages": r.Messages, "max_completion_tokens": r.MaxOutputTokens, "stream": false}
	if r.Modality == "text" && HasVisionImages(r.Messages) {
		body["messages"] = visionWireMessages(r.Messages)
	}
	if g.TextTokenParameter == "max_tokens" {
		delete(body, "max_completion_tokens")
		body["max_tokens"] = r.MaxOutputTokens
	}
	if len(r.Tools) > 0 {
		body["tools"] = r.Tools
	}
	if r.Modality == "text" {
		thinking := g.TextThinking
		if r.Text != nil {
			thinking = r.Text.Thinking
		}
		if thinking != "" {
			body["thinking"] = map[string]string{"type": thinking}
		}
	}
	if r.Modality == "image" {
		imageAdapter = imageGenerationsAdapter
		body = map[string]any{"model": c.Model, "prompt": imagePrompt(r), "n": r.Count}
		if g.ImageResponseFormat == "b64_json" {
			body["response_format"] = "b64_json"
		}
		if r.Size != "" {
			body["size"] = r.Size
		}
		if g.ImageProtocol == "minimax" {
			imageAdapter = miniMaxImageGenerationsAdapter
			body = miniMaxImageBody(c.Model, imagePrompt(r), r.Size)
			if r.Reference != nil {
				body["subject_reference"] = []map[string]string{{"type": "character", "image_file": referenceDataURI(r.Reference)}}
			}
		}
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return Result{}, &Error{"REQUEST_INVALID", "Invalid provider endpoint.", "not_dispatched", false}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	// This correlation header is NOT advertised as provider idempotency support.
	req.Header.Set("X-Client-Request-Id", r.OperationID)
	adapter := imageAdapter
	if adapter == "" {
		adapter = chatCompletionsAdapter
	}
	execution := &ExecutionSummary{SchemaVersion: 1, OperationID: r.OperationID, Modality: r.Modality, ProviderModel: c.Model, ProviderAdapter: adapter, DispatchState: "attempted"}
	result, err := g.send(ctx, r, req)
	// send enters client.Do before returning any outcome. An attempted dispatch
	// does not prove delivery, billing, provider acceptance or a valid output.
	result.Execution = execution
	if imageAdapter != "" {
		// c and imageAdapter describe the request just sent, rather than a
		// configuration that may be different when this output is inspected.
		result = withImageExecutionProvenance(result, c.Model, imageAdapter)
	}
	return result, err
}
func (g *Gateway) send(ctx context.Context, r Request, req *http.Request) (Result, error) {
	client, err := g.requestClient(r.Modality)
	if err != nil {
		return Result{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Result{}, &Error{"PROVIDER_OUTCOME_UNKNOWN", "The request connection ended before a confirmed response. Reconcile; do not resend automatically.", "unknown_outcome", false}
	}
	defer res.Body.Close()
	result := Result{ProviderRequestID: res.Header.Get("x-request-id"), Outcome: "unknown_outcome", UsageCertainty: "unreported"}
	if res.StatusCode >= 300 {
		certainty := "confirmed_failed"
		retry := res.StatusCode == 429
		if res.StatusCode >= 500 {
			certainty = "unknown_outcome"
			retry = false
		}
		result.Outcome = certainty
		return result, &Error{fmt.Sprintf("PROVIDER_HTTP_%d", res.StatusCode), "Provider rejected the request or did not confirm its result. Check provider diagnostics without exposing credentials.", certainty, retry}
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 40<<20+1))
	if err != nil || len(raw) > 40<<20 {
		return result, &Error{"PROVIDER_RESPONSE_INCOMPLETE", "Response was interrupted or exceeded the safe limit; request may have completed.", "unknown_outcome", false}
	}
	if r.Modality == "text" {
		return decodeTextResponse(raw, result, g.Text.Model)
	}
	if r.ImageReferencePlan != nil {
		return decodeSeedreamReferenceResponse(raw, result, r)
	}
	if r.ImageEdit != nil && g.dedicatedImageEdit() {
		return decodeSeedreamEditResponse(raw, result, r)
	}
	// Keep a receipt even when an acknowledged image response cannot satisfy
	// the output contract. Success is assigned only after complete decoding.
	result.Outcome, result.UsageCertainty = "confirmed_failed", "unreported"
	if g.ImageProtocol == "minimax" && r.ImageEdit == nil {
		converted, requestID, conversionError := decodeMiniMaxImages(raw, g.Image.APIKey)
		if result.ProviderRequestID == "" {
			result.ProviderRequestID = requestID
		}
		if conversionError != nil {
			var providerError *Error
			if errors.As(conversionError, &providerError) {
				result.Outcome = providerError.Certainty
			} else {
				result.Outcome = "unknown_outcome"
			}
			result.UsageCertainty = "unreported"
			return result, conversionError
		}
		raw = converted
	}
	var v struct {
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &v) != nil || len(v.Data) != r.Count {
		return result, &Error{"OUTPUT_INVALID", "Provider returned no image output.", "confirmed_failed", false}
	}
	prompt := []rune(imagePrompt(r))
	if len(prompt) > 4000 {
		prompt = prompt[:4000]
	}
	for i, d := range v.Data {
		if d.B64 == "" {
			return result, &Error{"OUTPUT_URL_UNSUPPORTED", "Provider returned a URL; configure base64 output. Generation is not automatically repeated.", "confirmed_failed", false}
		}
		b, e := base64.StdEncoding.DecodeString(d.B64)
		if e != nil {
			return result, &Error{"OUTPUT_DECODE_FAILED", "Provider image could not be decoded.", "confirmed_failed", false}
		}
		mime := http.DetectContentType(b)
		if mime != "image/png" && mime != "image/jpeg" {
			return result, &Error{"OUTPUT_TYPE_INVALID", "Provider output was not a supported image.", "confirmed_failed", false}
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 16777216 {
			return result, &Error{"OUTPUT_DECODE_FAILED", "Image is corrupt or exceeds 16 megapixels.", "confirmed_failed", false}
		}
		if _, _, err = image.Decode(bytes.NewReader(b)); err != nil {
			return result, &Error{"OUTPUT_DECODE_FAILED", "Image could not be fully decoded.", "confirmed_failed", false}
		}
		result.Artifacts = append(result.Artifacts, Artifact{MIME: mime, Data: b, Name: fmt.Sprintf("generation-%s-%d", r.OperationID, i+1), Provenance: map[string]any{"decodedWidth": config.Width, "decodedHeight": config.Height, "dimensionEvidence": "decoded-image-bytes", "prompt": string(prompt), "size": r.Size}})
	}
	result.Outcome, result.UsageCertainty = "confirmed_succeeded", "image_count_known_price_unknown"
	return result, nil
}
