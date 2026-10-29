package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProductionSecondarySelectedBeforeOriginalDispatch(t *testing.T) {
	for _, side := range []string{"PAYGO", "SUBSCRIPTION"} {
		t.Run(side, func(t *testing.T) {
			singleBillingEnv(t)
			key := "sk-api-selected-fixture"
			if side == "SUBSCRIPTION" {
				key = "sk-cp-selected-fixture"
			}
			var posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
				if r.Method != "POST" || r.Header.Get("X-Client-Request-Id") != "original-secondary-operation" || r.Header.Get("Authorization") != "Bearer "+key {
					t.Error("original operation/account changed")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": "selected output"}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 4, "completion_tokens": 2}})
			}))
			defer server.Close()
			t.Setenv("ORAFO_TEXT_ENDPOINT", "https://primary.fixture.invalid/v1/chat/completions")
			t.Setenv("ORAFO_TEXT_MODEL", "MiniMax-M3")
			t.Setenv("ORAFO_TEXT_"+side+"_ENDPOINT", server.URL)
			t.Setenv("ORAFO_TEXT_"+side+"_API_KEY", key)
			g := FromEnv()
			if g.Text.Endpoint != server.URL || g.Text.Model != "MiniMax-M3" {
				t.Fatal("secondary was not fixed before quotation")
			}
			result, err := g.Generate(context.Background(), Request{OperationID: "original-secondary-operation", Modality: "text", Count: 1, MaxOutputTokens: 128})
			if err != nil || result.Text != "selected output" || result.UsageCertainty != "reported" || posts.Load() != 1 {
				t.Fatal("selected secondary did not dispatch exactly once", err, posts.Load())
			}
			// Restoring the primary key restores its original endpoint, rather
			// than accidentally sending the primary credential to the secondary.
			t.Setenv("ORAFO_TEXT_API_KEY", "sk-api-primary-fixture")
			g.ReloadChannelKeysFromEnv()
			if !strings.HasPrefix(g.Text.Endpoint, "https://primary.fixture.invalid/") || g.Text.APIKey != "sk-api-primary-fixture" {
				t.Fatal("reload confused primary and secondary templates")
			}
		})
	}
}

func TestProductionTrackCannotSwitchModelOrInventConfiguration(t *testing.T) {
	for _, tc := range []struct{ name, endpoint, model, key string }{
		{"different-model", "https://secondary.fixture.invalid", "MiniMax-M3.1-Flash", "sk-api-fixture"},
		{"no-endpoint", "", "MiniMax-M3", "sk-api-fixture"},
		{"foreign-key", "https://secondary.fixture.invalid", "MiniMax-M3", "sk-sp-fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			singleBillingEnv(t)
			t.Setenv("ORAFO_TEXT_MODEL", "MiniMax-M3")
			t.Setenv("ORAFO_TEXT_PAYGO_ENDPOINT", tc.endpoint)
			t.Setenv("ORAFO_TEXT_PAYGO_MODEL", tc.model)
			t.Setenv("ORAFO_TEXT_PAYGO_API_KEY", tc.key)
			g := FromEnv()
			if channelValid(g.Text) {
				t.Fatal("invalid secondary enabled dispatch", tc.name)
			}
		})
	}
	for _, prefer := range []bool{false, true} {
		track := DualTrack{Vendor: "minimax", PreferPaygo: prefer, Subscription: Channel{Endpoint: "https://fixture.invalid", Model: "MiniMax-H3", APIKey: "sk-cp-fixture"}}
		if len(track.Ordered("MiniMax-H3")) != 0 {
			t.Fatal("unsupported subscription became last resort")
		}
	}
}

func TestDashScopeTextKeySlotsUseConfiguredVendor(t *testing.T) {
	singleBillingEnv(t)
	t.Setenv("ORAFO_TEXT_MODEL", "qwen3.8-max")
	t.Setenv("ORAFO_TEXT_API_KEY", "sk-sp-secret-fixture-tail")
	for _, slot := range ListChannelKeySlots() {
		if slot.Channel != "text" {
			continue
		}
		if slot.Vendor != "dashscope" {
			t.Fatal("text slot still claims MiniMax", slot.ID)
		}
		if slot.Side == "primary" && (!strings.Contains(slot.PrefixHint, "sk-sp-") || slot.BillingMode != "subscription") {
			t.Fatal("DashScope primary not identified")
		}
	}
	if err := validateChannelKeyValue("ORAFO_TEXT_SUBSCRIPTION_API_KEY", "sk-sp-token-fixture"); err != nil {
		t.Fatal(err)
	}
	if err := validateChannelKeyValue("ORAFO_TEXT_SUBSCRIPTION_API_KEY", "sk-cp-foreign-fixture"); err == nil {
		t.Fatal("foreign subscription accepted")
	}
	if err := validateChannelKeyValue("ORAFO_TEXT_PAYGO_API_KEY", "sk-dashscope-fixture"); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalTokenKeyDoesNotEnableUnconfiguredModalities(t *testing.T) {
	singleBillingEnv(t)
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-global-fixture")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT", "https://token-plan.fixture.invalid")
	g := FromEnv()
	for name, ch := range map[string]Channel{"speech": g.Speech, "dictation": g.Dictation, "image": g.QwenImage} {
		if channelValid(ch) {
			t.Fatal("global token key enabled an unconfigured modality", name)
		}
	}
}

func TestCatalogExcludesDifferentModelSecondaryAndKeepsPrimaryActive(t *testing.T) {
	singleBillingEnv(t)
	t.Setenv("ORAFO_TEXT_ENDPOINT", "https://primary.fixture.invalid")
	t.Setenv("ORAFO_TEXT_MODEL", "MiniMax-M3")
	t.Setenv("ORAFO_TEXT_API_KEY", "sk-api-primary-fixture")
	t.Setenv("ORAFO_TEXT_SUBSCRIPTION_ENDPOINT", "https://secondary.fixture.invalid")
	t.Setenv("ORAFO_TEXT_SUBSCRIPTION_MODEL", "MiniMax-M3.1-Flash")
	t.Setenv("ORAFO_TEXT_SUBSCRIPTION_API_KEY", "sk-cp-secondary-fixture")
	g := FromEnv()
	row := findManaged(t, g.ModelDesk(), "minimax-m3")
	if !row.Ready || len(row.BillingModes) != 1 || row.BillingModes[0] != "paygo" || row.ActiveBilling != "paygo" {
		t.Fatal("another model's secondary appeared dispatchable", row.BillingModes, row.ActiveBilling)
	}
}

func TestSecondaryReceiptSurvivesPrimaryRestorationWithoutAnotherPOST(t *testing.T) {
	singleBillingEnv(t)
	var posts, downloads atomic.Int32
	var downloadable atomic.Bool
	var secondary *httptest.Server
	secondary = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			if r.Header.Get("Authorization") != "Bearer sk-sp-secondary-fixture" {
				t.Error("secondary credential changed")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "original-secondary-receipt", "output": map[string]any{"audio": map[string]string{"url": secondary.URL + "/audio.wav"}}, "usage": map[string]int{"characters": 7}})
			return
		}
		downloads.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("recovery forwarded credentials or wrote")
		}
		if !downloadable.Load() {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write(mockWAV())
	}))
	defer secondary.Close()
	t.Setenv("ORAFO_TTS_ENDPOINT", "https://primary.fixture.invalid")
	t.Setenv("ORAFO_TTS_MODEL", "qwen3-tts-flash")
	t.Setenv("ORAFO_TTS_PROVIDER", "dashscope")
	t.Setenv("ORAFO_TTS_SUBSCRIPTION_ENDPOINT", secondary.URL)
	t.Setenv("ORAFO_TTS_SUBSCRIPTION_API_KEY", "sk-sp-secondary-fixture")
	var receipt ProviderJob
	req := Request{OperationID: "original-secondary-operation", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "原回执测试", Voice: "Cherry", Language: "Chinese"}, Checkpoint: func(_ context.Context, job ProviderJob) error { receipt = job; return nil }}
	g := FromEnv()
	g.DownloadClient = secondary.Client()
	_, err := g.Generate(context.Background(), req)
	if err == nil || receipt.ID != "original-secondary-receipt" || posts.Load() != 1 {
		t.Fatal("missing original accepted receipt", err)
	}
	t.Setenv("ORAFO_TTS_API_KEY", "sk-primary-fixture")
	restarted := FromEnv()
	restarted.DownloadClient = secondary.Client()
	if restarted.Speech.Endpoint == secondary.URL {
		t.Fatal("primary restoration not exercised")
	}
	downloadable.Store(true)
	result, err := restarted.ResumeProvider(context.Background(), req, receipt)
	if err != nil || result.Outcome != "confirmed_succeeded" || posts.Load() != 1 || downloads.Load() != 2 {
		t.Fatal("original secondary receipt not recovered read-only", err, posts.Load(), downloads.Load())
	}
	t.Setenv("ORAFO_TTS_SUBSCRIPTION_API_KEY", "sk-sp-wrong-account-fixture")
	wrong := FromEnv()
	wrong.DownloadClient = secondary.Client()
	_, err = wrong.ResumeProvider(context.Background(), req, receipt)
	if err == nil || posts.Load() != 1 || downloads.Load() != 2 {
		t.Fatal("receipt crossed accounts")
	}
}
