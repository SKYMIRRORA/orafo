package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/pricelist"
)

func singleBillingEnv(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "ORAFO_") {
			t.Setenv(key, "")
		}
	}
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
}

type singleBillingTransport func(*http.Request) (*http.Response, error)

func (f singleBillingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBillingReadOnlyClassifiersKeepVendorsSeparate(t *testing.T) {
	for _, tc := range []struct {
		key                string
		minimax, dashscope BillingMode
	}{
		{"sk-cp-fixture", BillingSubscription, BillingUnknown},
		{"sk-api-fixture", BillingPaygo, BillingUnknown},
		{"sk-sp-fixture", BillingUnknown, BillingSubscription},
		{"sk-fixture", BillingUnknown, BillingPaygo},
		{"opaque-fixture", BillingUnknown, BillingUnknown},
		{"", BillingUnknown, BillingUnknown},
	} {
		if ClassifyMiniMaxKey(tc.key) != tc.minimax || ClassifyDashScopeKey(tc.key) != tc.dashscope {
			t.Fatal("vendor-specific classification changed")
		}
	}
}

func TestSingleBillingKeyOnlyDoesNotInventEndpointOrModel(t *testing.T) {
	singleBillingEnv(t)
	for _, prefix := range []string{"ORAFO_TEXT", "ORAFO_IMAGE", "ORAFO_ASR", "ORAFO_VIDEO", "ORAFO_TTS"} {
		t.Setenv(prefix+"_API_KEY", "sk-api-primary-fixture")
		t.Setenv(prefix+"_PAYGO_API_KEY", "sk-api-second-fixture")
		t.Setenv(prefix+"_SUBSCRIPTION_API_KEY", "sk-cp-second-fixture")
	}
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-second-fixture")
	g := FromEnv()
	for name, ch := range map[string]Channel{"text": g.Text, "image": g.Image, "asr": g.ASR, "video": g.Video, "tts": g.Speech, "dictation": g.Dictation, "qwen": g.QwenImage} {
		if channelValid(ch) || ch.Endpoint != "" {
			t.Fatalf("%s key-only configuration gained an endpoint", name)
		}
	}
	if g.Text.Model != "" || g.Image.Model != "" || g.ASR.Model != "" || g.Video.Model != "" || g.Speech.Model != "" {
		t.Fatal("legacy raw channel gained a default model")
	}
	var wires atomic.Int32
	g.Client = &http.Client{Transport: singleBillingTransport(func(*http.Request) (*http.Response, error) {
		wires.Add(1)
		return nil, errors.New("fixture blocks all network")
	})}
	_, err := g.Generate(context.Background(), Request{OperationID: "original-key-only", Modality: "text", Count: 1, MaxOutputTokens: 128})
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "not_dispatched" || wires.Load() != 0 {
		t.Fatal("key-only configuration dispatched", err, wires.Load())
	}
}

func TestSingleBillingFactoryPreservesOriginalChannels(t *testing.T) {
	singleBillingEnv(t)
	models := map[string]string{"ORAFO_TEXT": "MiniMax-M3", "ORAFO_IMAGE": "image-01", "ORAFO_ASR": "asr-1.0", "ORAFO_VIDEO": "MiniMax-H3", "ORAFO_TTS": "qwen3-tts-flash", "ORAFO_DICTATION": "qwen3-asr-flash", "ORAFO_QWEN_IMAGE": "qwen-image-3.0-pro", "ORAFO_AUDIO_MINIMAX": "speech-2.8-hd"}
	for prefix, model := range models {
		t.Setenv(prefix+"_ENDPOINT", "https://legacy.fixture.invalid/"+strings.TrimPrefix(prefix, "ORAFO_"))
		t.Setenv(prefix+"_MODEL", model)
		t.Setenv(prefix+"_API_KEY", "sk-api-original-fixture")
		for _, mode := range []string{"PAYGO", "SUBSCRIPTION"} {
			t.Setenv(prefix+"_"+mode+"_API_KEY", "sk-cp-second-fixture")
			t.Setenv(prefix+"_"+mode+"_ENDPOINT", "https://second.fixture.invalid")
			t.Setenv(prefix+"_"+mode+"_MODEL", "different-second-model")
		}
	}
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-global-second-fixture")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT", "https://second.fixture.invalid")
	g := FromEnv()
	for prefix, actual := range map[string]Channel{"ORAFO_TEXT": g.Text, "ORAFO_IMAGE": g.Image, "ORAFO_ASR": g.ASR, "ORAFO_VIDEO": g.Video, "ORAFO_TTS": g.Speech, "ORAFO_DICTATION": g.Dictation, "ORAFO_QWEN_IMAGE": g.QwenImage, "ORAFO_AUDIO_MINIMAX": g.AudioMinimax} {
		expected := Channel{Endpoint: os.Getenv(prefix + "_ENDPOINT"), Model: models[prefix], APIKey: "sk-api-original-fixture", AllowHTTP: true}
		if actual != expected {
			t.Fatalf("%s no longer uses its original complete channel", prefix)
		}
	}
}

func TestSingleBillingUnknownNeverDispatchesSecondTrack(t *testing.T) {
	for _, outcome := range []string{"disconnect", "500", "401", "429"} {
		t.Run(outcome, func(t *testing.T) {
			singleBillingEnv(t)
			var primaryPosts, secondPosts atomic.Int32
			second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { secondPosts.Add(1); w.WriteHeader(500) }))
			defer second.Close()
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				primaryPosts.Add(1)
				if r.Header.Get("X-Client-Request-Id") != "original-single-operation" || r.Header.Get("Authorization") != "Bearer sk-cp-original-fixture" {
					t.Error("original operation/account changed")
				}
				if outcome == "disconnect" {
					conn, _, _ := w.(http.Hijacker).Hijack()
					_ = conn.Close()
					return
				}
				switch outcome {
				case "500":
					w.WriteHeader(500)
				case "401":
					w.WriteHeader(401)
				case "429":
					w.WriteHeader(429)
				}
			}))
			defer primary.Close()
			t.Setenv("ORAFO_TEXT_ENDPOINT", primary.URL+"/v1/chat/completions")
			t.Setenv("ORAFO_TEXT_MODEL", "MiniMax-M3")
			t.Setenv("ORAFO_TEXT_API_KEY", "sk-cp-original-fixture")
			t.Setenv("ORAFO_TEXT_PAYGO_ENDPOINT", second.URL+"/v1/chat/completions")
			t.Setenv("ORAFO_TEXT_PAYGO_API_KEY", "sk-api-second-fixture")
			if len(resolveMiniMaxTrack("ORAFO_TEXT", false, "", "").ConfiguredModes()) != 2 {
				t.Fatal("fixture must contain two independently valid library tracks")
			}
			g := FromEnv()
			before := g.Text
			_, err := g.Generate(context.Background(), Request{OperationID: "original-single-operation", Modality: "text", Count: 1, MaxOutputTokens: 128})
			var ge *Error
			if !errors.As(err, &ge) || primaryPosts.Load() != 1 || secondPosts.Load() != 0 || g.Text != before {
				t.Fatal("request changed track or retried", err, primaryPosts.Load(), secondPosts.Load())
			}
			if (outcome == "disconnect" || outcome == "500") && (ge.Certainty != "unknown_outcome" || ge.Retryable) {
				t.Fatal("unknown outcome lost its stop boundary", err)
			}
		})
	}
}

func TestSingleBillingEmptyAudioNeverDispatchesSecondTrack(t *testing.T) {
	singleBillingEnv(t)
	var primaryPosts, secondPosts atomic.Int32
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { secondPosts.Add(1); w.WriteHeader(500) }))
	defer second.Close()
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryPosts.Add(1)
		if r.Header.Get("X-Client-Request-Id") != "original-empty-audio" {
			t.Error("operation identity changed")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"audio": "", "status": 2}})
	}))
	defer primary.Close()
	t.Setenv("ORAFO_AUDIO_MINIMAX_ENDPOINT", primary.URL)
	t.Setenv("ORAFO_AUDIO_MINIMAX_API_KEY", "sk-cp-original-fixture")
	t.Setenv("ORAFO_AUDIO_MINIMAX_VOICE", "fixture-voice")
	t.Setenv("ORAFO_AUDIO_MINIMAX_PAYGO_ENDPOINT", second.URL)
	t.Setenv("ORAFO_AUDIO_MINIMAX_PAYGO_API_KEY", "sk-api-second-fixture")
	g := FromEnv()
	before := g.AudioMinimax
	for index, model := range []string{"minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "minimax-speech-2.6-hd", "minimax-speech-2.6-turbo"} {
		checkpointed := false
		_, err := g.Generate(context.Background(), Request{OperationID: "original-empty-audio", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "fixture", Language: "English", Model: model, SampleRate: 24000, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { checkpointed = true; return nil }})
		if err == nil || primaryPosts.Load() != int32(index+1) || secondPosts.Load() != 0 || checkpointed || g.AudioMinimax != before {
			t.Fatal("empty audio changed account or dispatched twice", model, err, primaryPosts.Load(), secondPosts.Load(), checkpointed)
		}
	}
}

func TestSingleBillingReceiptRestartsOnOriginalAccount(t *testing.T) {
	singleBillingEnv(t)
	var posts, downloads, secondWires atomic.Int32
	var allowDownload atomic.Bool
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { secondWires.Add(1); w.WriteHeader(500) }))
	defer second.Close()
	var primary *httptest.Server
	primary = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			if r.Header.Get("X-Client-Request-Id") != "original-ticket-operation" || r.Header.Get("Authorization") != "Bearer sk-original-fixture" {
				t.Error("original generation account/operation changed")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "original-tts-ticket", "output": map[string]any{"audio": map[string]any{"url": primary.URL + "/audio.wav"}}, "usage": map[string]any{"characters": 7}})
			return
		}
		downloads.Add(1)
		if r.Method != "GET" || r.URL.Path != "/audio.wav" || r.Header.Get("Authorization") != "" {
			t.Error("recovery changed method/path or forwarded provider credential")
		}
		if !allowDownload.Load() {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write(mockWAV())
	}))
	defer primary.Close()
	t.Setenv("ORAFO_TTS_ENDPOINT", primary.URL)
	t.Setenv("ORAFO_TTS_MODEL", "qwen3-tts-flash")
	t.Setenv("ORAFO_TTS_PROVIDER", "dashscope")
	t.Setenv("ORAFO_TTS_API_KEY", "sk-original-fixture")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-second-fixture")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_ENDPOINT", second.URL)
	var ticket ProviderJob
	req := Request{OperationID: "original-ticket-operation", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "原回执测试", Voice: "Cherry", Language: "Chinese"}, Checkpoint: func(_ context.Context, job ProviderJob) error { ticket = job; return nil }}
	g := FromEnv()
	g.DownloadClient = primary.Client()
	before := g.Speech
	_, err := g.Generate(context.Background(), req)
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "accepted_pending" || ticket.ID != "original-tts-ticket" || ticket.ConfigurationID != channelFingerprint(before) || g.Speech != before {
		t.Fatal("original durable ticket changed", err)
	}
	restarted := FromEnv()
	restarted.DownloadClient = primary.Client()
	allowDownload.Store(true)
	result, err := restarted.ResumeProvider(context.Background(), req, ticket)
	if err != nil || result.Outcome != "confirmed_succeeded" || len(result.Artifacts) != 1 || posts.Load() != 1 || downloads.Load() != 2 || secondWires.Load() != 0 {
		t.Fatal("restart did not GET the original account receipt", err, posts.Load(), downloads.Load(), secondWires.Load())
	}
	t.Setenv("ORAFO_TTS_API_KEY", "sk-different-account-fixture")
	wrongAccount := FromEnv()
	wrongAccount.DownloadClient = primary.Client()
	_, err = wrongAccount.ResumeProvider(context.Background(), req, ticket)
	if err == nil || downloads.Load() != 2 || posts.Load() != 1 || secondWires.Load() != 0 {
		t.Fatal("receipt crossed accounts or regenerated", err)
	}
}

func TestSingleBillingCatalogReportsOnlyReadyLegacyChannel(t *testing.T) {
	singleBillingEnv(t)
	t.Setenv("ORAFO_IMAGE_ENDPOINT", "https://legacy.fixture.invalid/v1/image_generation")
	t.Setenv("ORAFO_IMAGE_MODEL", "image-01")
	t.Setenv("ORAFO_IMAGE_PROTOCOL", "minimax")
	t.Setenv("ORAFO_IMAGE_API_KEY", "sk-api-original-fixture")
	t.Setenv("ORAFO_IMAGE_SUBSCRIPTION_ENDPOINT", "https://second.fixture.invalid")
	t.Setenv("ORAFO_IMAGE_SUBSCRIPTION_API_KEY", "sk-cp-second-fixture")
	g := FromEnv()
	row := findManaged(t, g.ModelDesk(), "image-01")
	if !row.Ready || !reflect.DeepEqual(row.BillingModes, []string{"paygo"}) || row.ActiveBilling != "paygo" {
		t.Fatal("catalog did not project only the original channel")
	}
	menu := findCatalog(t, g.ModelCatalog(), "image-01")
	if !reflect.DeepEqual(menu.BillingModes, row.BillingModes) || menu.ActiveBilling != row.ActiveBilling {
		t.Fatal("catalogues disagree about the original channel")
	}
	raw, _ := json.Marshal(g.ModelDesk())
	for _, private := range []string{"sk-api-original-fixture", "sk-cp-second-fixture", "legacy.fixture.invalid", "second.fixture.invalid"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("catalog disclosed channel configuration")
		}
	}
	stopped, _ := OfficialModelMetadata("image-01")
	stopped.Status = 0
	row = findManaged(t, g.WithModelMetadata([]ModelMetadata{stopped}).ModelDesk(), "image-01")
	if row.Ready || len(row.BillingModes) != 0 || row.ActiveBilling != "" {
		t.Fatal("stopped model advertised active billing")
	}
	g.Image.APIKey = "opaque-fixture"
	row = findManaged(t, g.ModelDesk(), "image-01")
	encoded, _ := json.Marshal(row)
	if !row.Ready || len(row.BillingModes) != 0 || row.ActiveBilling != "" || strings.Contains(string(encoded), "billingModes") || strings.Contains(string(encoded), "activeBilling") {
		t.Fatal("unknown credential claimed a billing mode")
	}
	for _, row := range g.ModelDesk().Models {
		if !row.Ready && (len(row.BillingModes) != 0 || row.ActiveBilling != "") {
			t.Fatal("unavailable model claimed active billing")
		}
	}
	for _, tc := range []struct{ key, want string }{{"sk-sp-original-fixture", "subscription"}, {"sk-original-fixture", "paygo"}, {"sk-cp-foreign-fixture", ""}} {
		speech := &Gateway{Speech: Channel{Endpoint: "https://legacy.fixture.invalid", Model: "qwen3-tts-flash", APIKey: tc.key}, SpeechProtocol: "dashscope"}
		row := findManaged(t, speech.ModelDesk(), "qwen3-tts")
		if !row.Ready || row.ActiveBilling != tc.want || len(row.BillingModes) > 1 {
			t.Fatal("DashScope catalogue inferred a foreign or second mode")
		}
		if tc.want == "" && len(row.BillingModes) != 0 {
			t.Fatal("foreign credential claimed a DashScope billing mode")
		}
		if tc.want != "" && !reflect.DeepEqual(row.BillingModes, []string{tc.want}) {
			t.Fatal("DashScope catalogue lost its original single mode")
		}
	}
	// New menu identities describe the same explicitly configured legacy
	// channel. They never project a second credential or activate a price.
	channels := &Gateway{Text: Channel{Endpoint: "https://legacy.fixture.invalid", Model: "MiniMax-M3", APIKey: "sk-api-original-fixture"}, ASR: Channel{Endpoint: "https://legacy.fixture.invalid", Model: "asr-1.0", APIKey: "sk-cp-original-fixture"}, Dictation: Channel{Endpoint: "https://legacy.fixture.invalid", Model: "qwen-audio-3.0-asr-flash", APIKey: "sk-sp-original-fixture"}, AudioMinimax: Channel{Endpoint: "https://legacy.fixture.invalid", Model: "speech-2.8-hd", APIKey: "sk-api-original-fixture"}}
	for _, tc := range []struct{ id, mode string }{{"minimax-m3", "paygo"}, {"minimax-asr-1.0", "subscription"}, {"qwen3-asr-flash", "subscription"}, {"minimax-speech-2.6-hd", "paygo"}, {"minimax-speech-2.6-turbo", "paygo"}} {
		row := findManaged(t, channels.ModelDesk(), tc.id)
		if !row.Ready || row.ActiveBilling != tc.mode || !reflect.DeepEqual(row.BillingModes, []string{tc.mode}) {
			t.Fatal("new identity did not use its one legacy key", row.ID, row.Ready, row.ActiveBilling)
		}
	}
	for _, id := range []string{"qwen3.8-max", "qwen3.8-flash", "qwen3.7-max", "qwen3.7-plus", "qwen3.6-flash", "decision-model-preview", "jev-system-one"} {
		row := findManaged(t, channels.ModelDesk(), id)
		if row.Ready || len(row.BillingModes) != 0 || row.ActiveBilling != "" {
			t.Fatal("read-only model claimed executable billing", id)
		}
	}
	for _, call := range []pricelist.Call{
		{Modality: "text", Model: "MiniMax-M3.1-Flash", InputTokens: 100, OutputTokens: 100},
		{Modality: "speech", Model: "minimax-speech-2.6-hd", Characters: 40}, {Modality: "speech", Model: "minimax-speech-2.6-turbo", Characters: 40},
		{Modality: "speech", Model: "qwen-audio-3.0-tts-plus", Characters: 40},
		{Modality: "video", Model: "MiniMax-H3-Highspeed", DurationSeconds: 6, Resolution: "768P"}, {Modality: "video", Model: "MiniMax-H3-Lite", DurationSeconds: 6, Resolution: "480P"},
		{Modality: "dictation", Model: "qwen-audio-3.0-asr-flash"},
	} {
		_, err := pricelist.QuoteCall(call)
		var denied *domain.Error
		if !errors.As(err, &denied) || denied.Code != "price_unavailable" {
			t.Fatal("new catalogue entry activated an unpublished price", call.Model, err)
		}
	}
}

func TestSingleBillingProductionDoesNotCallDualTrackHelpers(t *testing.T) {
	blocked := map[string]bool{"DualTrack": true, "ChannelAttempt": true, "runBillingFailover": true, "resolveMiniMaxTrack": true, "resolveDashScopeSpeechTrack": true, "resolveDashScopeDictationTrack": true, "resolveDashScopeQwenImageTrack": true, "TextTrack": true, "ImageTrack": true, "ASRTrack": true, "VideoTrack": true, "SpeechTrack": true, "DictationTrack": true, "AudioMinimaxTrack": true, "QwenImageTrack": true}
	for _, file := range []string{"audio_providers.go", "dictation.go", "gateway.go", "image_providers.go", "media_provider.go", "model_catalog.go", "transcription.go", "video_providers.go"} {
		fset := token.NewFileSet()
		root, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(root, func(node ast.Node) bool {
			if name, ok := node.(*ast.Ident); ok && blocked[name.Name] {
				t.Errorf("standalone billing helper reached production at %s", fset.Position(name.Pos()))
			}
			return true
		})
	}
}
