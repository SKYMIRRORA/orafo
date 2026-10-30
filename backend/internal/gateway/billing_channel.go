package gateway

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

// Production uses explicit channel selection before quotation and admission.
// The HTTP failover helper remains a standalone library: a dispatched attempt
// never changes account or sends a second POST without a new admitted attempt.

// BillingMode is the commercial track a provider credential belongs to.
// MiniMax Token Plan uses sk-cp-; MiniMax pay-as-you-go uses sk-api-.
// Bailian Token Plan uses sk-sp- on the token-plan host; Bailian paygo uses sk- on dashscope.aliyuncs.com.
type BillingMode string

const (
	BillingSubscription BillingMode = "subscription"
	BillingPaygo        BillingMode = "paygo"
	BillingUnknown      BillingMode = "unknown"
)

const (
	dashscopePaygoHost            = "dashscope.aliyuncs.com"
	dashscopeTokenPlanHost        = "token-plan.cn-beijing.maas.aliyuncs.com"
	dashscopeTokenPlanDefaultRoot = "https://token-plan.cn-beijing.maas.aliyuncs.com"
	dashscopeTokenPlanTTSModel    = "qwen-audio-3.0-tts-plus"
	dashscopeTokenPlanASRModel    = "qwen-audio-3.0-asr-flash"
	dashscopeTokenPlanImageModel  = "qwen-image-3.0-pro"
	dashscopePaygoTTSModel        = "qwen3-tts-flash"
	dashscopePaygoASRModel        = "qwen3-asr-flash"
	minimaxDefaultAPIRoot         = "https://api.minimaxi.com"
)

// DualTrack holds optional subscription and pay-as-you-go channels for one modality.
// PreferPaygo makes paygo the first attempt (MiniMax-H3 / video).
//
// DualTrack is admit-time track *selection*, not production HTTP failover.
// Production paths must pick one Ordered attempt via billing selection before
// dispatch. runBillingFailover exists only for library/tests and is banned from
// production call graphs by billing_production_boundary_test.go (audit G-01).
type DualTrack struct {
	Subscription Channel
	Paygo        Channel
	PreferPaygo  bool
	Vendor       string // "minimax" or "dashscope"
}

// ChannelAttempt is one ordered try during dual-track dispatch.
type ChannelAttempt struct {
	Mode    BillingMode
	Channel Channel
}

// ClassifyAPIKey maps a credential prefix to a billing mode. It never logs the key.
func ClassifyAPIKey(key string) BillingMode {
	k := strings.TrimSpace(key)
	switch {
	case k == "":
		return BillingUnknown
	case strings.HasPrefix(k, "sk-cp-"):
		return BillingSubscription
	case strings.HasPrefix(k, "sk-api-"):
		return BillingPaygo
	case strings.HasPrefix(k, "sk-sp-"):
		return BillingSubscription
	case strings.HasPrefix(k, "sk-"):
		return BillingPaygo
	default:
		return BillingUnknown
	}
}

// The read-only catalogue classifies only keys for its actual legacy adapter.
// A prefix describes configuration, never settled usage or failover authority.
func ClassifyMiniMaxKey(key string) BillingMode {
	key = strings.TrimSpace(key)
	switch {
	case strings.HasPrefix(key, "sk-cp-"):
		return BillingSubscription
	case strings.HasPrefix(key, "sk-api-"):
		return BillingPaygo
	default:
		return BillingUnknown
	}
}

func ClassifyDashScopeKey(key string) BillingMode {
	key = strings.TrimSpace(key)
	switch {
	case strings.HasPrefix(key, "sk-sp-"):
		return BillingSubscription
	case strings.HasPrefix(key, "sk-") && !strings.HasPrefix(key, "sk-cp-") && !strings.HasPrefix(key, "sk-api-"):
		return BillingPaygo
	default:
		return BillingUnknown
	}
}

// MiniMaxModelSupportsSubscription reports whether a MiniMax model is expected on Token Plan.
// H3 / H3-Max are usually paygo-only; text, image, speech, and ASR typically are covered.
func MiniMaxModelSupportsSubscription(model string) bool {
	m := strings.TrimSpace(model)
	switch {
	case m == "":
		return true
	case strings.HasPrefix(m, "MiniMax-H"):
		return false
	case strings.EqualFold(m, "MiniMax-M3"), strings.HasPrefix(m, "MiniMax-M"):
		return true
	case m == "image-01", m == "image-01-live":
		return true
	case strings.HasPrefix(m, "speech-"), m == "asr-1.0":
		return true
	default:
		return true
	}
}

// KeyHostCompatible refuses DashScope Token Plan keys on the paygo host and paygo keys on the token-plan host.
// MiniMax keys share the same API host; classification alone separates them.
func KeyHostCompatible(key, endpoint string) bool {
	key = strings.TrimSpace(key)
	if key == "" || strings.TrimSpace(endpoint) == "" {
		return true
	}
	host := endpointHostname(endpoint)
	if host == "" {
		return true
	}
	mode := ClassifyAPIKey(key)
	tokenPlanHost := host == dashscopeTokenPlanHost || strings.Contains(host, "token-plan.")
	dashscopeHost := host == dashscopePaygoHost || strings.HasSuffix(host, "."+dashscopePaygoHost)
	switch {
	case strings.HasPrefix(key, "sk-sp-") && dashscopeHost:
		return false
	case mode == BillingPaygo && strings.HasPrefix(key, "sk-") && !strings.HasPrefix(key, "sk-cp-") && !strings.HasPrefix(key, "sk-api-") && tokenPlanHost:
		return false
	default:
		return true
	}
}

func endpointHostname(endpoint string) string {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// Ordered returns the attempt list for a model. Empty means nothing is configured.
func (d DualTrack) Ordered(model string) []ChannelAttempt {
	subOK := channelValid(d.Subscription) && KeyHostCompatible(d.Subscription.APIKey, d.Subscription.Endpoint)
	payOK := channelValid(d.Paygo) && KeyHostCompatible(d.Paygo.APIKey, d.Paygo.Endpoint)
	modelSub := true
	if d.Vendor == "minimax" {
		modelSub = MiniMaxModelSupportsSubscription(model)
	}
	var out []ChannelAttempt
	pushSub := func() {
		if subOK && modelSub {
			out = append(out, ChannelAttempt{Mode: BillingSubscription, Channel: d.Subscription})
		}
	}
	pushPay := func() {
		if payOK {
			out = append(out, ChannelAttempt{Mode: BillingPaygo, Channel: d.Paygo})
		}
	}
	if d.PreferPaygo {
		pushPay()
		pushSub()
		return out
	}
	pushSub()
	pushPay()
	return out
}

// Preferred is the first Ordered channel (used to populate legacy Gateway.Channel fields).
func (d DualTrack) Preferred(model string) Channel {
	attempts := d.Ordered(model)
	if len(attempts) == 0 {
		return Channel{}
	}
	return attempts[0].Channel
}

// ConfiguredModes lists which tracks have a valid channel, regardless of model preference.
func (d DualTrack) ConfiguredModes() []string {
	var modes []string
	if channelValid(d.Subscription) && KeyHostCompatible(d.Subscription.APIKey, d.Subscription.Endpoint) {
		modes = append(modes, string(BillingSubscription))
	}
	if channelValid(d.Paygo) && KeyHostCompatible(d.Paygo.APIKey, d.Paygo.Endpoint) {
		modes = append(modes, string(BillingPaygo))
	}
	return modes
}

// ActiveMode is the preferred mode currently selected for model, or "" if none.
func (d DualTrack) ActiveMode(model string) string {
	attempts := d.Ordered(model)
	if len(attempts) == 0 {
		return ""
	}
	return string(attempts[0].Mode)
}

// FailoverWorthy permits only an explicit HTTP refusal before acceptance. Generic
// application/output errors, missing audio and retry hints do not prove that a
// provider did not already process or bill a request. Production does not call it.
func FailoverWorthy(err error) bool {
	var e *Error
	if !errors.As(err, &e) || e.Certainty != "confirmed_failed" {
		return false
	}
	switch e.Code {
	case "PROVIDER_HTTP_401", "PROVIDER_HTTP_402", "PROVIDER_HTTP_403", "PROVIDER_HTTP_404", "PROVIDER_HTTP_429":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// exactEnvOrDefault keeps a configured model name byte-for-byte. Thinking and
// capability checks require the precise MiniMax-M3 name, so surrounding spaces
// stay invalid instead of being trimmed into a match.
func exactEnvOrDefault(raw, fallback string) string {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	return raw
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// assignByClassification places a primary key into subscription or paygo based on its prefix.
func assignByClassification(track *DualTrack, ch Channel, preferPaygo bool) {
	if strings.TrimSpace(ch.APIKey) == "" {
		return
	}
	switch ClassifyAPIKey(ch.APIKey) {
	case BillingSubscription:
		track.Subscription = ch
	case BillingPaygo:
		track.Paygo = ch
	default:
		if preferPaygo {
			track.Paygo = ch
		} else {
			track.Subscription = ch
		}
	}
}

// resolveMiniMaxTrack builds a DualTrack from ORAFO_<PREFIX>_* env vars.
// Optional: ORAFO_<PREFIX>_PAYGO_API_KEY / _SUBSCRIPTION_API_KEY (and endpoint/model overrides).
func resolveMiniMaxTrack(prefix string, preferPaygo bool, defaultEndpoint, defaultModel string) DualTrack {
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	endpoint := firstNonEmpty(os.Getenv(prefix+"_ENDPOINT"), defaultEndpoint)
	model := exactEnvOrDefault(os.Getenv(prefix+"_MODEL"), defaultModel)
	primary := Channel{
		Endpoint:  endpoint,
		Model:     model,
		APIKey:    strings.TrimSpace(os.Getenv(prefix + "_API_KEY")),
		AllowHTTP: allowHTTP,
	}
	track := DualTrack{PreferPaygo: preferPaygo, Vendor: "minimax"}
	assignByClassification(&track, primary, preferPaygo)

	if paygoKey := strings.TrimSpace(os.Getenv(prefix + "_PAYGO_API_KEY")); paygoKey != "" {
		track.Paygo = Channel{
			Endpoint:  firstNonEmpty(os.Getenv(prefix+"_PAYGO_ENDPOINT"), endpoint),
			Model:     exactEnvOrDefault(os.Getenv(prefix+"_PAYGO_MODEL"), model),
			APIKey:    paygoKey,
			AllowHTTP: allowHTTP,
		}
	}
	if subKey := strings.TrimSpace(os.Getenv(prefix + "_SUBSCRIPTION_API_KEY")); subKey != "" {
		track.Subscription = Channel{
			Endpoint:  firstNonEmpty(os.Getenv(prefix+"_SUBSCRIPTION_ENDPOINT"), endpoint),
			Model:     exactEnvOrDefault(os.Getenv(prefix+"_SUBSCRIPTION_MODEL"), model),
			APIKey:    subKey,
			AllowHTTP: allowHTTP,
		}
	}
	return track
}

func resolveDashScopeSpeechTrack() DualTrack {
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	track := DualTrack{Vendor: "dashscope", PreferPaygo: false}
	paygoEndpoint := strings.TrimSpace(os.Getenv("ORAFO_TTS_ENDPOINT"))
	paygoModel := firstNonEmpty(os.Getenv("ORAFO_TTS_MODEL"), dashscopePaygoTTSModel)
	paygoKey := strings.TrimSpace(os.Getenv("ORAFO_TTS_API_KEY"))
	if paygoKey != "" && paygoEndpoint != "" && KeyHostCompatible(paygoKey, paygoEndpoint) {
		track.Paygo = Channel{Endpoint: paygoEndpoint, Model: paygoModel, APIKey: paygoKey, AllowHTTP: allowHTTP}
	}
	subKey := firstNonEmpty(os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY"), os.Getenv("ORAFO_TTS_SUBSCRIPTION_API_KEY"))
	if subKey != "" {
		subEndpoint := firstNonEmpty(
			os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT"),
			os.Getenv("ORAFO_TTS_SUBSCRIPTION_ENDPOINT"),
			dashscopeTokenPlanDefaultRoot,
		)
		subModel := firstNonEmpty(os.Getenv("ORAFO_TTS_SUBSCRIPTION_MODEL"), dashscopeTokenPlanTTSModel)
		if KeyHostCompatible(subKey, subEndpoint) {
			track.Subscription = Channel{Endpoint: subEndpoint, Model: subModel, APIKey: subKey, AllowHTTP: allowHTTP}
		}
	}
	return track
}

func resolveDashScopeDictationTrack(speech DualTrack) DualTrack {
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	track := DualTrack{Vendor: "dashscope", PreferPaygo: false}
	endpoint := firstNonEmpty(os.Getenv("ORAFO_DICTATION_ENDPOINT"), speech.Paygo.Endpoint, os.Getenv("ORAFO_TTS_ENDPOINT"))
	key := firstNonEmpty(os.Getenv("ORAFO_DICTATION_API_KEY"), speech.Paygo.APIKey, os.Getenv("ORAFO_TTS_API_KEY"))
	model := firstNonEmpty(os.Getenv("ORAFO_DICTATION_MODEL"), dashscopePaygoASRModel)
	if key != "" && endpoint != "" && KeyHostCompatible(key, endpoint) {
		track.Paygo = Channel{Endpoint: endpoint, Model: model, APIKey: key, AllowHTTP: allowHTTP}
	}
	subKey := firstNonEmpty(os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY"), os.Getenv("ORAFO_TTS_SUBSCRIPTION_API_KEY"), speech.Subscription.APIKey)
	if subKey != "" {
		subEndpoint := firstNonEmpty(
			os.Getenv("ORAFO_DICTATION_SUBSCRIPTION_ENDPOINT"),
			os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT"),
			speech.Subscription.Endpoint,
			dashscopeTokenPlanDefaultRoot,
		)
		subModel := firstNonEmpty(os.Getenv("ORAFO_DICTATION_SUBSCRIPTION_MODEL"), dashscopeTokenPlanASRModel)
		if KeyHostCompatible(subKey, subEndpoint) {
			track.Subscription = Channel{Endpoint: subEndpoint, Model: subModel, APIKey: subKey, AllowHTTP: allowHTTP}
		}
	}
	return track
}

func resolveDashScopeQwenImageTrack() DualTrack {
	allowHTTP := os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
	track := DualTrack{Vendor: "dashscope", PreferPaygo: false}
	endpoint := strings.TrimSpace(os.Getenv("ORAFO_QWEN_IMAGE_ENDPOINT"))
	key := firstNonEmpty(os.Getenv("ORAFO_QWEN_IMAGE_API_KEY"), os.Getenv("ORAFO_TTS_API_KEY"))
	if endpoint != "" && key != "" && KeyHostCompatible(key, endpoint) {
		track.Paygo = Channel{Endpoint: endpoint, Model: dashscopeTokenPlanImageModel, APIKey: key, AllowHTTP: allowHTTP}
	}
	subKey := firstNonEmpty(os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY"), os.Getenv("ORAFO_QWEN_IMAGE_SUBSCRIPTION_API_KEY"))
	if subKey != "" {
		subEndpoint := firstNonEmpty(
			os.Getenv("ORAFO_QWEN_IMAGE_SUBSCRIPTION_ENDPOINT"),
			os.Getenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT"),
			dashscopeTokenPlanDefaultRoot+"/api/v1/services/aigc/multimodal-generation/generation",
		)
		subModel := firstNonEmpty(os.Getenv("ORAFO_QWEN_IMAGE_SUBSCRIPTION_MODEL"), dashscopeTokenPlanImageModel)
		if KeyHostCompatible(subKey, subEndpoint) {
			track.Subscription = Channel{Endpoint: subEndpoint, Model: subModel, APIKey: subKey, AllowHTTP: allowHTTP}
		}
	}
	return track
}

// runBillingFailover tries Ordered channels until one succeeds or the error is not failover-worthy.
// TEST/LIBRARY ONLY: production HTTP DualTrack failover is forbidden. Production must select a
// single track at admit time (see DualTrack docs and billing_production_boundary_test.go).
func runBillingFailover[T any](track DualTrack, model string, fn func(ChannelAttempt) (T, error)) (T, error) {
	var zero T
	attempts := track.Ordered(model)
	if len(attempts) == 0 {
		return zero, &Error{Code: "PROVIDER_NOT_CONFIGURED", Message: "No supported provider channel is configured.", Certainty: "not_dispatched", Retryable: false}
	}
	var last T
	var lastErr error
	for i, attempt := range attempts {
		last, lastErr = fn(attempt)
		if lastErr == nil {
			return last, nil
		}
		if i+1 < len(attempts) && FailoverWorthy(lastErr) {
			continue
		}
		return last, lastErr
	}
	return last, lastErr
}
