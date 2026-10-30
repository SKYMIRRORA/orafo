package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestBillingSafetyLoopbackOriginalPostNeverUsesSecondTrack(t *testing.T) {
	for _, scenario := range []string{"401", "429", "500", "timeout"} {
		t.Run(scenario, func(t *testing.T) {
			var firstPosts, secondPosts atomic.Int32
			second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				secondPosts.Add(1)
				t.Error("second independently billable POST escaped original route")
				w.Write([]byte("{}"))
			}))
			defer second.Close()
			first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				firstPosts.Add(1)
				if r.Method != "POST" || r.Header.Get("X-Client-Request-Id") != "frozen-original-operation" || r.Header.Get("Authorization") != "Bearer sk-cp-original" {
					t.Error("original request identity changed", r.Method, r.Header)
				}
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "frozen-original-model" {
					t.Error("unapproved model", body)
				}
				if scenario == "timeout" {
					time.Sleep(80 * time.Millisecond)
					return
				}
				w.Header().Set("X-Request-Id", "first-provider-receipt")
				switch scenario {
				case "401":
					w.WriteHeader(401)
				case "429":
					w.WriteHeader(429)
				case "500":
					w.WriteHeader(500)
				}
			}))
			defer first.Close()
			original := Channel{Endpoint: first.URL, Model: "frozen-original-model", APIKey: "sk-cp-original", AllowHTTP: true}
			g := &Gateway{Text: original, billingTracks: map[string]DualTrack{"text.generate": {Vendor: "minimax", Subscription: original, Paygo: Channel{Endpoint: second.URL, Model: "unapproved-paid-model", APIKey: "sk-api-other", AllowHTTP: true}}}, Client: first.Client()}
			g.Client.Timeout = 25 * time.Millisecond
			_, frozen, e := g.MethodConfiguration("text.generate")
			if e != nil {
				t.Fatal(e)
			}
			result, e := g.Generate(context.Background(), Request{OperationID: "frozen-original-operation", Modality: "text", Count: 1, MaxOutputTokens: 10, Messages: []Message{{Role: "user", Content: "private frozen source"}}})
			if e == nil || firstPosts.Load() != 1 || secondPosts.Load() != 0 || g.Text != original || result.Execution == nil || result.Execution.OperationID != "frozen-original-operation" || result.Execution.ProviderModel != "frozen-original-model" {
				t.Fatal(scenario, result, e, firstPosts.Load(), secondPosts.Load())
			}
			if scenario != "timeout" && result.ProviderRequestID != "first-provider-receipt" {
				t.Fatal("first receipt was replaced", result)
			}
			var classified *Error
			if !errors.As(e, &classified) {
				t.Fatal(e)
			}
			if (scenario == "500" || scenario == "timeout") && classified.Certainty != "unknown_outcome" {
				t.Fatal(classified)
			}
			_, after, e := g.MethodConfiguration("text.generate")
			if e != nil || after != frozen {
				t.Fatal("frozen method configuration changed", e)
			}
		})
	}
}
func TestBillingSafetyVideoReceiptRestartsOnlyOriginalGET(t *testing.T) {
	var posts, gets, other atomic.Int32
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other.Add(1)
		t.Error("original video escaped frozen account")
		w.WriteHeader(500)
	}))
	defer fallback.Close()
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-api-original" || r.Header.Get("X-Client-Request-Id") != "original-video-operation" {
			t.Error("identity changed", r.Header)
		}
		if r.Method == "POST" {
			posts.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"task_id": "original-video-job", "base_resp": map[string]any{"status_code": 0}})
			return
		}
		gets.Add(1)
		if r.URL.Path != "/v2/query/video_generation/original-video-job" {
			t.Error("queried replacement job", r.URL.Path)
		}
		w.WriteHeader(503)
	}))
	defer primary.Close()
	channel := Channel{Endpoint: primary.URL, Model: "MiniMax-H3", APIKey: "sk-api-original", AllowHTTP: true}
	track := DualTrack{Vendor: "minimax", PreferPaygo: true, Paygo: channel, Subscription: Channel{Endpoint: fallback.URL, Model: "MiniMax-H3", APIKey: "sk-cp-other", AllowHTTP: true}}
	g := &Gateway{Video: channel, VideoProtocol: "minimax", billingTracks: map[string]DualTrack{"video.generate": track}, Client: primary.Client()}
	var original ProviderJob
	request := Request{OperationID: "original-video-operation", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "original frozen prompt"}}, Video: &VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}, Checkpoint: func(_ context.Context, job ProviderJob) error {
		original = job
		return errors.New("fixture lost durable receipt response")
	}}
	result, e := g.Generate(context.Background(), request)
	if e == nil || result.ProviderJob == nil || original.ID != "original-video-job" || original.ConfigurationID != channelFingerprint(channel) || posts.Load() != 1 || other.Load() != 0 || g.Video != channel {
		t.Fatal(result, e, original, posts.Load(), other.Load())
	}
	restarted := &Gateway{Video: channel, VideoProtocol: "minimax", billingTracks: map[string]DualTrack{"video.generate": track}, Client: primary.Client()}
	recovered, e := restarted.ResumeProvider(context.Background(), request, original)
	if e == nil || recovered.ProviderJob == nil || recovered.ProviderJob.ID != original.ID || gets.Load() != 1 || posts.Load() != 1 || other.Load() != 0 {
		t.Fatal("recovery dispatched or lost original job", recovered, e, gets.Load(), posts.Load(), other.Load())
	}
}
func TestBillingSafetyOptionalKeysDoNotEnableUnconfiguredCapabilities(t *testing.T) {
	for _, prefix := range []string{"ORAFO_TEXT", "ORAFO_IMAGE", "ORAFO_ASR", "ORAFO_VIDEO", "ORAFO_TTS", "ORAFO_DICTATION", "ORAFO_QWEN_IMAGE", "ORAFO_AUDIO_MINIMAX"} {
		for _, suffix := range []string{"_ENDPOINT", "_MODEL", "_API_KEY", "_PAYGO_ENDPOINT", "_PAYGO_MODEL", "_PAYGO_API_KEY", "_SUBSCRIPTION_ENDPOINT", "_SUBSCRIPTION_MODEL", "_SUBSCRIPTION_API_KEY"} {
			t.Setenv(prefix+suffix, "")
		}
	}
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "false")
	t.Setenv("ORAFO_TTS_PROVIDER", "")
	t.Setenv("ORAFO_VIDEO_PROVIDER", "")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-configured-only")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT", "")
	for _, prefix := range []string{"ORAFO_TEXT", "ORAFO_IMAGE", "ORAFO_ASR", "ORAFO_VIDEO", "ORAFO_AUDIO_MINIMAX"} {
		t.Setenv(prefix+"_PAYGO_API_KEY", "sk-api-optional-only")
		t.Setenv(prefix+"_SUBSCRIPTION_API_KEY", "sk-cp-optional-only")
	}
	g := gatewayFromEnv()
	for _, id := range []string{"text.generate", "image.generate", "video.generate", "audio.tts", "audio.asr", "audio.dictate", "image.qwen", "image.qwen-pro", "audio.minimax-hd"} {
		for _, cap := range g.Capabilities() {
			if cap.ID == id && cap.Available {
				t.Fatal("optional credentials expanded an unconfigured ordinary route", id)
			}
		}
	}
}

func TestBillingSafetySpeechExistingIDsKeepModelsAndNewIDsAreExplicit(t *testing.T) {
	var expected string
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != expected {
			t.Error("existing voice profile changed upstream model", body["model"], expected)
		}
		if r.Header.Get("X-Client-Request-Id") == "" {
			t.Error("original operation identity lost")
		}
		json.NewEncoder(w).Encode(map[string]any{"base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"audio": "52494646", "status": 2}})
	}))
	defer server.Close()
	g := &Gateway{AudioMinimax: Channel{Endpoint: server.URL, Model: "speech-2.8-hd", APIKey: "explicit-original-key", AllowHTTP: true}, AudioMinimaxVoice: "original-voice", Client: server.Client()}
	original := g.AudioMinimax
	cases := []struct{ id, model string }{{"", "speech-2.8-turbo"}, {"minimax-speech-2.8-hd", "speech-2.8-hd"}, {"minimax-speech-2.8-turbo", "speech-2.8-turbo"}, {"minimax-speech-2.6-hd", "speech-2.6-hd"}, {"minimax-speech-2.6-turbo", "speech-2.6-turbo"}}
	for _, c := range cases {
		t.Run(c.model, func(t *testing.T) {
			expected = c.model
			operation := "original-" + c.model
			job, inline, e := g.createMinimaxSpeech(context.Background(), Request{OperationID: operation, Speech: &SpeechInput{Text: "Original quoted text", Model: c.id, Language: "English", SampleRate: 24000, Format: "wav"}})
			if e != nil || job.ID != operation || inline == nil || g.AudioMinimax != original {
				t.Fatal(job, inline, e)
			}
		})
	}
	if posts.Load() != int32(len(cases)) {
		t.Fatal("more than one dispatch per explicit model", posts.Load())
	}
	old := &Gateway{Speech: Channel{Endpoint: "https://original.invalid", Model: "qwen3-tts-flash", APIKey: "old-key"}, SpeechProtocol: "dashscope"}
	_, frozen, e := old.SpeechConfiguration()
	if e != nil {
		t.Fatal(e)
	}
	old.Speech.Model = "qwen-audio-3.0-tts-plus"
	_, changed, e := old.SpeechConfiguration()
	if e != nil || changed == frozen {
		t.Fatal("model switch did not change frozen configuration", e)
	}
	if e = old.ValidateSpeechVoice("qwen3-tts-flash", "Cherry"); e == nil {
		t.Fatal("new model accepted an old frozen voice version")
	}
}
