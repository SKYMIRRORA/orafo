package gateway

import (
	"testing"
)

func TestClassifyAPIKey(t *testing.T) {
	cases := []struct {
		key  string
		want BillingMode
	}{
		{"", BillingUnknown},
		{"sk-cp-abc", BillingSubscription},
		{"sk-api-xyz", BillingPaygo},
		{"sk-sp-token", BillingSubscription},
		{"sk-dashscope", BillingPaygo},
		{"other", BillingUnknown},
	}
	for _, c := range cases {
		if got := ClassifyAPIKey(c.key); got != c.want {
			t.Fatalf("%q: got %s want %s", c.key, got, c.want)
		}
	}
}

func TestKeyHostCompatibleDashScope(t *testing.T) {
	if KeyHostCompatible("sk-sp-secret", "https://dashscope.aliyuncs.com/api/v1") {
		t.Fatal("sk-sp must not target dashscope paygo host")
	}
	if KeyHostCompatible("sk-paygo", "https://token-plan.cn-beijing.maas.aliyuncs.com") {
		t.Fatal("sk- must not target token-plan host")
	}
	if !KeyHostCompatible("sk-sp-secret", "https://token-plan.cn-beijing.maas.aliyuncs.com") {
		t.Fatal("sk-sp should target token-plan host")
	}
	if !KeyHostCompatible("sk-paygo", "https://dashscope.aliyuncs.com/api/v1") {
		t.Fatal("sk- should target dashscope host")
	}
	if !KeyHostCompatible("sk-cp-sub", "https://api.minimaxi.com/v1") {
		t.Fatal("minimax subscription key shares API host")
	}
	if !KeyHostCompatible("sk-api-pay", "https://api.minimaxi.com/v1") {
		t.Fatal("minimax paygo key shares API host")
	}
}

func TestMiniMaxModelSupportsSubscription(t *testing.T) {
	if !MiniMaxModelSupportsSubscription("MiniMax-M3") {
		t.Fatal("M3 should be subscription-supported")
	}
	if !MiniMaxModelSupportsSubscription("image-01") {
		t.Fatal("image-01 should be subscription-supported")
	}
	if MiniMaxModelSupportsSubscription("MiniMax-H3") {
		t.Fatal("H3 should not be treated as subscription-supported")
	}
	if MiniMaxModelSupportsSubscription("MiniMax-H3-Max") {
		t.Fatal("H3-Max should not be treated as subscription-supported")
	}
}

func TestDualTrackOrderedSubscriptionFirst(t *testing.T) {
	track := DualTrack{
		Vendor:       "minimax",
		Subscription: Channel{Endpoint: "https://api.minimaxi.com/v1/chat/completions", Model: "MiniMax-M3", APIKey: "sk-cp-sub"},
		Paygo:        Channel{Endpoint: "https://api.minimaxi.com/v1/chat/completions", Model: "MiniMax-M3", APIKey: "sk-api-pay"},
	}
	ordered := track.Ordered("MiniMax-M3")
	if len(ordered) != 2 || ordered[0].Mode != BillingSubscription || ordered[1].Mode != BillingPaygo {
		t.Fatalf("ordered=%v", ordered)
	}
}

func TestDualTrackOrderedVideoPreferPaygo(t *testing.T) {
	track := DualTrack{
		Vendor:       "minimax",
		PreferPaygo:  true,
		Subscription: Channel{Endpoint: "https://api.minimaxi.com", Model: "MiniMax-H3", APIKey: "sk-cp-sub"},
		Paygo:        Channel{Endpoint: "https://api.minimaxi.com", Model: "MiniMax-H3", APIKey: "sk-api-pay"},
	}
	ordered := track.Ordered("MiniMax-H3")
	if len(ordered) != 1 || ordered[0].Mode != BillingPaygo {
		t.Fatalf("H3 should prefer paygo only when subscription unsupported, got %#v", ordered)
	}
}

func TestDualTrackDashScopeSpeechPrefersTokenPlan(t *testing.T) {
	track := DualTrack{
		Vendor:       "dashscope",
		Subscription: Channel{Endpoint: "https://token-plan.cn-beijing.maas.aliyuncs.com", Model: "qwen-audio-3.0-tts-plus", APIKey: "sk-sp-sub"},
		Paygo:        Channel{Endpoint: "https://dashscope.aliyuncs.com", Model: "qwen3-tts-flash", APIKey: "sk-paygo"},
	}
	ordered := track.Ordered("qwen-audio-3.0-tts-plus")
	if len(ordered) != 2 || ordered[0].Mode != BillingSubscription {
		t.Fatalf("got %#v", ordered)
	}
	if track.ActiveMode("qwen-audio-3.0-tts-plus") != string(BillingSubscription) {
		t.Fatal(track.ActiveMode("qwen-audio-3.0-tts-plus"))
	}
}

func TestFailoverWorthy(t *testing.T) {
	if !FailoverWorthy(&Error{Code: "PROVIDER_HTTP_401", Certainty: "confirmed_failed"}) {
		t.Fatal("401")
	}
	if !FailoverWorthy(&Error{Code: "PROVIDER_HTTP_429", Certainty: "confirmed_failed", Retryable: true}) {
		t.Fatal("429")
	}
	if FailoverWorthy(&Error{Code: "PROVIDER_VIDEO_REJECTED", Certainty: "confirmed_failed"}) {
		t.Fatal("generic video error does not prove non-acceptance")
	}
	if FailoverWorthy(&Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Certainty: "unknown_outcome"}) {
		t.Fatal("unknown should not failover-resend")
	}
	for _, e := range []*Error{
		{Code: "PROVIDER_HTTP_401", Certainty: "unknown_outcome"},
		{Code: "PROVIDER_HTTP_429", Certainty: "unknown_outcome", Retryable: true},
		{Code: "PROVIDER_HTTP_401", Certainty: "accepted_pending"},
		{Code: "PROVIDER_HTTP_401"},
		{Code: "PROVIDER_AUDIO_FAILED", Certainty: "confirmed_failed"},
		{Code: "PROVIDER_HTTP_ERROR", Certainty: "unknown_outcome", Retryable: true},
		{Code: "OUTPUT_INVALID", Certainty: "confirmed_failed", Retryable: true},
	} {
		if FailoverWorthy(e) {
			t.Fatalf("unproven non-acceptance was allowed: %s/%s", e.Code, e.Certainty)
		}
	}
}

func TestRunBillingFailoverRetriesPaygo(t *testing.T) {
	track := DualTrack{
		Vendor:       "minimax",
		Subscription: Channel{Endpoint: "https://api.minimaxi.com/v1", Model: "MiniMax-M3", APIKey: "sk-cp-sub"},
		Paygo:        Channel{Endpoint: "https://api.minimaxi.com/v1", Model: "MiniMax-M3", APIKey: "sk-api-pay"},
	}
	var seen []BillingMode
	result, err := runBillingFailover(track, "MiniMax-M3", func(a ChannelAttempt) (string, error) {
		seen = append(seen, a.Mode)
		if a.Mode == BillingSubscription {
			return "", &Error{Code: "PROVIDER_HTTP_401", Certainty: "confirmed_failed"}
		}
		return "ok-" + string(a.Mode), nil
	})
	if err != nil || result != "ok-paygo" {
		t.Fatalf("result=%q err=%v", result, err)
	}
	if len(seen) != 2 || seen[0] != BillingSubscription || seen[1] != BillingPaygo {
		t.Fatalf("seen=%v", seen)
	}
}

func TestRunBillingFailoverStopsOnNonWorthy(t *testing.T) {
	track := DualTrack{
		Vendor:       "minimax",
		Subscription: Channel{Endpoint: "https://api.minimaxi.com/v1", Model: "MiniMax-M3", APIKey: "sk-cp-sub"},
		Paygo:        Channel{Endpoint: "https://api.minimaxi.com/v1", Model: "MiniMax-M3", APIKey: "sk-api-pay"},
	}
	for _, first := range []*Error{
		{Code: "OUTPUT_INVALID", Certainty: "confirmed_failed"},
		{Code: "PROVIDER_HTTP_401", Certainty: "unknown_outcome"},
		{Code: "PROVIDER_AUDIO_FAILED", Certainty: "confirmed_failed"},
		{Code: "PROVIDER_HTTP_429", Certainty: "accepted_pending", Retryable: true},
	} {
		var seen int
		_, err := runBillingFailover(track, "MiniMax-M3", func(a ChannelAttempt) (string, error) {
			seen++
			return "", first
		})
		if err != first || seen != 1 {
			t.Fatalf("unproven refusal repeated: code=%s seen=%d", first.Code, seen)
		}
	}
}

func TestResolveMiniMaxTrackClassifiesPrimary(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "false")
	t.Setenv("ORAFO_TEXT_ENDPOINT", "https://api.minimaxi.com/v1/chat/completions")
	t.Setenv("ORAFO_TEXT_MODEL", "MiniMax-M3")
	t.Setenv("ORAFO_TEXT_API_KEY", "sk-cp-primary")
	t.Setenv("ORAFO_TEXT_PAYGO_API_KEY", "sk-api-fallback")
	t.Setenv("ORAFO_TEXT_PAYGO_ENDPOINT", "")
	t.Setenv("ORAFO_TEXT_PAYGO_MODEL", "")
	t.Setenv("ORAFO_TEXT_SUBSCRIPTION_API_KEY", "")
	track := resolveMiniMaxTrack("ORAFO_TEXT", false, minimaxDefaultAPIRoot, "MiniMax-M3")
	if ClassifyAPIKey(track.Subscription.APIKey) != BillingSubscription {
		t.Fatalf("subscription=%q", track.Subscription.APIKey)
	}
	if ClassifyAPIKey(track.Paygo.APIKey) != BillingPaygo {
		t.Fatalf("paygo=%q", track.Paygo.APIKey)
	}
	pref := track.Preferred("MiniMax-M3")
	if ClassifyAPIKey(pref.APIKey) != BillingSubscription {
		t.Fatalf("preferred=%q", pref.APIKey)
	}
}

func TestResolveDashScopeSpeechTrackKeepsHostsApart(t *testing.T) {
	t.Setenv("ORAFO_TTS_ENDPOINT", "https://dashscope.aliyuncs.com")
	t.Setenv("ORAFO_TTS_MODEL", "qwen3-tts-flash")
	t.Setenv("ORAFO_TTS_API_KEY", "sk-paygo-key")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-token")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT", "")
	t.Setenv("ORAFO_TTS_SUBSCRIPTION_API_KEY", "")
	t.Setenv("ORAFO_TTS_SUBSCRIPTION_ENDPOINT", "")
	t.Setenv("ORAFO_TTS_SUBSCRIPTION_MODEL", "")
	track := resolveDashScopeSpeechTrack()
	if track.Paygo.Model != "qwen3-tts-flash" || ClassifyAPIKey(track.Paygo.APIKey) != BillingPaygo {
		t.Fatalf("paygo=%#v", track.Paygo)
	}
	if track.Subscription.Model != dashscopeTokenPlanTTSModel || ClassifyAPIKey(track.Subscription.APIKey) != BillingSubscription {
		t.Fatalf("sub=%#v", track.Subscription)
	}
	if endpointHostname(track.Subscription.Endpoint) != dashscopeTokenPlanHost {
		t.Fatalf("sub host=%s", endpointHostname(track.Subscription.Endpoint))
	}
}
