package gateway

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestModelCatalogRecordsThe20261018MenuWithoutCredentials(t *testing.T) {
	g := &Gateway{Image: Channel{Endpoint: "https://example.test/image", Model: "image-01", APIKey: "secret-key", AllowHTTP: false}, ImageProtocol: "minimax"}
	raw, err := json.Marshal(g.ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-key") || strings.Contains(string(raw), "example.test") {
		t.Fatal(string(raw))
	}
	ids := map[string]bool{}
	for _, item := range g.ModelCatalog() {
		ids[item.ID] = true
		if item.RecordedOn != ModelCatalogRecordedOn {
			t.Fatal(item)
		}
	}
	for _, id := range []string{"seedance-2.5", "seedance-2.5-sample", "seedance-2.0", "wan-3.0", "wan-3.0-prime", "vidu-q4", "minimax-h3", "minimax-h3-highspeed", "minimax-h3-lite", "minimax-h3-max", "seedream-5.0-pro", "image-01", "image-01-live", "qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1", "seed-audio-1.0", "minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "minimax-speech-2.6-hd", "minimax-speech-2.6-turbo", "eleven-v3", "eleven-music-v3", "mureka-v8", "qwen3-tts"} {
		if !ids[id] {
			t.Fatal(id)
		}
	}
	// G-03: nil-endpoint placeholders stay on ModelDesk only, never the public menu.
	for _, id := range []string{"lib-image-2.5-pro", "lib-image-2.5-fast", "lib-image", "general-image-pro", "general-image-v2.1", "general-image-v2"} {
		if ids[id] {
			t.Fatalf("placeholder %s must not be in ModelCatalog", id)
		}
	}
	deskIDs := map[string]bool{}
	for _, item := range g.ModelDesk().Models {
		deskIDs[item.ID] = true
	}
	for _, id := range []string{"minimax-m3", "minimax-m3.1-flash", "qwen3.8-max", "qwen3.8-flash", "qwen3.7-max", "qwen3.7-plus", "qwen3.6-flash", "minimax-asr-1.0", "qwen3-asr-flash"} {
		if !deskIDs[id] {
			t.Fatal(id)
		}
	}
}

func TestModelCatalogReadyFollowsConfiguredAdapter(t *testing.T) {
	imageGate := &Gateway{Image: Channel{Endpoint: "https://example.test/image", Model: "image-01", APIKey: "k", AllowHTTP: false}}
	image := imageGate.ModelCatalog()
	if !ready(t, image, "image-01") || ready(t, image, "seedance-2.5") {
		t.Fatal(image)
	}
	for _, row := range image {
		if row.ID == "lib-image-2.5-pro" {
			t.Fatal("nil-endpoint placeholder must not be in ModelCatalog")
		}
	}
	if findManaged(t, imageGate.ModelDesk(), "lib-image-2.5-pro").Ready {
		t.Fatal("placeholder must not be Ready on desk")
	}
	custom := (&Gateway{Image: Channel{Endpoint: "https://example.test/image", Model: "studio-image", APIKey: "k", AllowHTTP: false}}).ModelCatalog()
	if ready(t, custom, "image-01") || !ready(t, custom, "configured-image") {
		t.Fatal(custom)
	}
	video := (&Gateway{Video: Channel{Endpoint: "https://example.test/video", Model: "MiniMax-H3-Max", APIKey: "k", AllowHTTP: false}, VideoProtocol: "minimax"}).ModelCatalog()
	item := findCatalog(t, video, "minimax-h3-max")
	if !item.Ready || item.ConfiguredModel != "MiniMax-H3-Max" || item.Capability != "video.generate" || !ready(t, video, "minimax-h3") || !ready(t, video, "minimax-h3-highspeed") || !ready(t, video, "minimax-h3-lite") {
		t.Fatal(item)
	}
	speech := (&Gateway{Speech: Channel{Endpoint: "https://example.test/speech", Model: "qwen3-tts-flash", APIKey: "k", AllowHTTP: false}, SpeechProtocol: "dashscope"}).ModelCatalog()
	if !ready(t, speech, "qwen3-tts") || ready(t, speech, "seed-audio-1.0") || ready(t, speech, "eleven-v3") {
		t.Fatal(speech)
	}
	seedream := (&Gateway{ImageEditProtocol: SeedreamEditProtocol, ImageEditModel: SeedreamEditModel, ImageEditEndpoint: "https://example.test/images/generations", ImageEditAPIKey: "k"}).ModelCatalog()
	edit := findCatalog(t, seedream, "seedream-5.0-pro")
	if !edit.Ready || edit.ConfiguredModel != SeedreamEditModel {
		t.Fatal(edit)
	}
	if slices.ContainsFunc(seedream, func(item CatalogModel) bool { return item.ID == "configured-image" }) {
		t.Fatal(seedream)
	}
}

func TestModelNameRuleMatchesTheChannelModel(t *testing.T) {
	caps := []Capability{{ID: "video.generate", Model: "MiniMax-H3-Max", Available: true}}
	exact := modelMeta{endpoints: []string{"video.generate"}, rule: nameExact, patterns: []string{"MiniMax-H3", "MiniMax-H3-Max"}}
	if cap, ok := (&Gateway{}).matchAbility(caps, exact); !ok || cap.Model != "MiniMax-H3-Max" {
		t.Fatal(cap, ok)
	}
	prefix := modelMeta{endpoints: []string{"video.generate"}, rule: namePrefix, patterns: []string{"MiniMax-H3"}}
	if _, ok := (&Gateway{}).matchAbility(caps, prefix); !ok {
		t.Fatal("prefix")
	}
	suffix := modelMeta{endpoints: []string{"video.generate"}, rule: nameSuffix, patterns: []string{"-Max"}}
	if _, ok := (&Gateway{}).matchAbility(caps, suffix); !ok {
		t.Fatal("suffix")
	}
	containsRule := modelMeta{endpoints: []string{"video.generate"}, rule: nameContains, patterns: []string{"H3-Max"}}
	if _, ok := (&Gateway{}).matchAbility(caps, containsRule); !ok {
		t.Fatal("contains")
	}
	miss := modelMeta{endpoints: []string{"video.generate"}, rule: nameExact, patterns: []string{"MiniMax-H3"}}
	if _, ok := (&Gateway{}).matchAbility(caps, miss); ok {
		t.Fatal("exact miss")
	}
}

func TestDisabledModelMetadataStaysOffTheMenu(t *testing.T) {
	meta := officialModels()[0]
	meta.status = 0
	if len(catalogFrom(&Gateway{}, []modelMeta{meta})) != 0 {
		t.Fatal("disabled metadata was listed")
	}
}

func TestCatalogAudioReadyFollowsTheChannelAbility(t *testing.T) {
	seed := (&Gateway{AudioSeed: Channel{Endpoint: "https://example.test/seed", Model: "seed-audio-1.0", APIKey: "k"}}).ModelCatalog()
	item := findCatalog(t, seed, "seed-audio-1.0")
	if !item.Ready || item.Capability != "audio.seed" || item.ConfiguredModel != "seed-audio-1.0" || ready(t, seed, "mureka-v8") || ready(t, seed, "qwen3-tts") {
		t.Fatal(item)
	}
	speech := (&Gateway{AudioMinimax: Channel{Endpoint: "https://example.test/speech", Model: "speech-2.8-hd", APIKey: "k"}}).ModelCatalog()
	if !ready(t, speech, "minimax-speech-2.8-hd") || !ready(t, speech, "minimax-speech-2.8-turbo") || !ready(t, speech, "minimax-speech-2.6-hd") || !ready(t, speech, "minimax-speech-2.6-turbo") || ready(t, speech, "eleven-v3") {
		t.Fatal(speech)
	}
}

func TestModelDeskSeparatesMetadataFromChannelAbilities(t *testing.T) {
	image := &Gateway{Image: Channel{Endpoint: "https://example.test/image", Model: "image-01", APIKey: "secret-key"}}
	raw, err := json.Marshal(image.ModelDesk())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-key") || strings.Contains(string(raw), "example.test") {
		t.Fatal(string(raw))
	}
	row := findManaged(t, image.ModelDesk(), "image-01")
	if !row.Ready || row.Vendor != "minimax" || row.SyncOfficial != 1 || row.NameRule != nameExact || row.Missing || row.Upstream != "image-01" || len(row.BoundChannels) != 1 || row.BoundChannels[0].Type != "image" {
		t.Fatal(row)
	}
	if findManaged(t, image.ModelDesk(), "lib-image").Ready || len(image.ModelDesk().Missing) != 0 {
		t.Fatal(image.ModelDesk())
	}
	custom := (&Gateway{Image: Channel{Endpoint: "https://example.test/image", Model: "studio-image", APIKey: "k"}}).ModelDesk()
	if len(custom.Missing) != 1 || custom.Missing[0] != "studio-image" || !findManaged(t, custom, "configured-image").Missing {
		t.Fatal(custom)
	}
	draft := (&Gateway{Video: Channel{Endpoint: "https://example.test/api/v3", Model: "doubao-seedance-2-5-260628", APIKey: "k"}, VideoProtocol: "seedance", VideoDraft: true}).ModelDesk()
	if findManaged(t, draft, "seedance-2.5").Ready || !findManaged(t, draft, "seedance-2.5-sample").Ready || len(draft.Missing) != 0 || findManaged(t, draft, "seedance-2.5-sample").BoundChannels[0].Type != "seedance" {
		t.Fatal(draft)
	}
	seed := (&Gateway{AudioSeed: Channel{Endpoint: "https://example.test/seed", Model: "seed-audio-1.0", APIKey: "k"}}).ModelDesk()
	audio := findManaged(t, seed, "seed-audio-1.0")
	if !audio.Ready || audio.Vendor != "bytedance" || audio.BoundChannels[0].Type != "seed" || findManaged(t, seed, "mureka-v8").Ready {
		t.Fatal(audio)
	}
}

func TestModelCatalogBillingPrefixProjectionKeepsTheActualActiveChannel(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	mini := func(key string) Channel {
		return Channel{Endpoint: "https://api.minimaxi.com/v1/images/generations", Model: "image-01", APIKey: key}
	}
	speech := func(endpoint, key string) *Gateway {
		return &Gateway{Speech: Channel{Endpoint: endpoint, Model: "qwen3-tts-flash", APIKey: key}, SpeechProtocol: "dashscope"}
	}
	cases := []struct {
		name, id, mode string
		gateway        *Gateway
		ready          bool
	}{
		{"track-only-does-not-activate", "image-01", "", &Gateway{billingTracks: map[string]DualTrack{"image.generate": {Subscription: mini("sk-cp-track-secret"), Paygo: mini("sk-api-track-secret")}}}, false},
		{"no-channel", "image-01", "", &Gateway{}, false},
		{"ordinary-subscription-over-conflicting-track", "image-01", "subscription", &Gateway{Image: mini("sk-cp-primary-secret"), ImageProtocol: "minimax", billingTracks: map[string]DualTrack{"image.generate": {Paygo: mini("sk-api-track-secret")}}}, true},
		{"ordinary-paygo-over-conflicting-track", "image-01", "paygo", &Gateway{Image: mini("sk-api-primary-secret"), ImageProtocol: "minimax", billingTracks: map[string]DualTrack{"image.generate": {Subscription: mini("sk-cp-track-secret")}}}, true},
		{"minimax-unknown-key", "image-01", "", &Gateway{Image: mini("custom-primary-secret"), ImageProtocol: "minimax"}, true},
		{"minimax-generic-sk-is-unknown", "image-01", "", &Gateway{Image: mini("sk-generic-secret"), ImageProtocol: "minimax"}, true},
		{"minimax-truncated-subscription-key", "image-01", "subscription", &Gateway{Image: mini("sk-cp-"), ImageProtocol: "minimax"}, true},
		{"minimax-truncated-paygo-key", "image-01", "paygo", &Gateway{Image: mini("sk-api-"), ImageProtocol: "minimax"}, true},
		{"dashscope-paygo", "qwen3-tts", "paygo", speech("https://dashscope.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation", "sk-primary-secret"), true},
		{"dashscope-subscription", "qwen3-tts", "subscription", speech("https://token-plan.cn-beijing.maas.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation", "sk-sp-primary-secret"), true},
		{"dashscope-truncated-subscription-key", "qwen3-tts", "subscription", speech("https://token-plan.cn-beijing.maas.aliyuncs.com/v1", "sk-sp-"), true},
		{"dashscope-wrong-paygo-host", "qwen3-tts", "subscription", speech("https://dashscope.aliyuncs.com/v1", "sk-sp-primary-secret"), true},
		{"dashscope-wrong-subscription-host", "qwen3-tts", "paygo", speech("https://token-plan.cn-beijing.maas.aliyuncs.com/v1", "sk-primary-secret"), true},
		{"dashscope-minimax-prefix-not-paygo", "qwen3-tts", "", speech("https://dashscope.aliyuncs.com/v1", "sk-api-primary-secret"), true},
		{"dashscope-custom-key", "qwen3-tts", "", speech("https://dashscope.aliyuncs.com/v1", "custom-primary-secret"), true},
		{"dashscope-unknown-host", "qwen3-tts", "paygo", speech("https://provider.example.test/v1", "sk-primary-secret"), true},
		{"dashscope-lookalike-host", "qwen3-tts", "paygo", speech("https://dashscope.aliyuncs.com.example.test/v1", "sk-primary-secret"), true},
		{"dashscope-nonstandard-port", "qwen3-tts", "paygo", speech("https://dashscope.aliyuncs.com:8443/v1", "sk-primary-secret"), true},
		{"dashscope-explicit-https-port", "qwen3-tts", "paygo", speech("https://dashscope.aliyuncs.com:443/v1", "sk-primary-secret"), true},
		{"decision-bailian-known-primary", "decision-model-preview", "", &Gateway{Decision: Channel{Endpoint: "https://dashscope.aliyuncs.com/compatible-mode/v1/systemone", Model: "decision-model-preview", APIKey: "sk-primary-secret"}, DecisionProvider: "bailian"}, false},
		{"decision-bailian-unknown-host", "decision-model-preview", "", &Gateway{Decision: Channel{Endpoint: "https://systemone.example.test/compatible-mode/v1/systemone", Model: "decision-model-preview", APIKey: "sk-primary-secret"}, DecisionProvider: "bailian"}, false},
		{"decision-jev-is-not-paygo", "jev-system-one", "", &Gateway{Decision: Channel{Endpoint: "https://jev.example.test/v1/systemone", Model: "jev-custom", APIKey: "sk-primary-secret"}, DecisionProvider: "jev"}, false},
		{"decision-jev-cannot-borrow-bailian-class", "jev-system-one", "", &Gateway{Decision: Channel{Endpoint: "https://dashscope.aliyuncs.com/v1/systemone", Model: "jev-custom", APIKey: "sk-primary-secret"}, DecisionProvider: "jev"}, false},
		{"decision-no-channel", "decision-model-preview", "", &Gateway{}, false},
	}
	for _, sample := range cases {
		t.Run(sample.name, func(t *testing.T) {
			row := findManaged(t, sample.gateway.ModelDesk(), sample.id)
			expectedModes := []string{sample.mode}
			if strings.Contains(sample.name, "over-conflicting-track") {
				expectedModes = []string{"subscription", "paygo"}
			}
			if row.Ready != sample.ready || row.ActiveBilling != sample.mode || (sample.mode == "" && len(row.BillingModes) != 0) || (sample.mode != "" && !reflect.DeepEqual(row.BillingModes, expectedModes)) {
				t.Fatalf("ordinary-channel prediction mismatch: %+v", row)
			}
			for _, menu := range sample.gateway.ModelCatalog() {
				if menu.ID == sample.id && (menu.Ready != row.Ready || menu.ActiveBilling != row.ActiveBilling || !reflect.DeepEqual(menu.BillingModes, row.BillingModes)) {
					t.Fatalf("menu and management disagree: menu=%+v managed=%+v", menu, row)
				}
			}
			for _, projection := range []any{sample.gateway.ModelCatalog(), sample.gateway.ModelDesk()} {
				raw, err := json.Marshal(projection)
				if err != nil || strings.Contains(string(raw), "primary-secret") || strings.Contains(string(raw), "track-secret") || strings.Contains(string(raw), "api.minimaxi.com") || strings.Contains(string(raw), "aliyuncs.com") || strings.Contains(string(raw), "example.test") {
					t.Fatalf("projection leaked channel data or failed to encode: %s %v", raw, err)
				}
			}
		})
	}
	t.Run("minimax-unknown-host", func(t *testing.T) {
		channel := mini("sk-cp-primary-secret")
		channel.Endpoint = "https://provider.example.test/v1"
		row := findManaged(t, (&Gateway{Image: channel}).ModelDesk(), "image-01")
		if !row.Ready || row.ActiveBilling != "" || len(row.BillingModes) != 0 {
			t.Fatal(row)
		}
	})
	t.Run("http-host-does-not-prove-provider", func(t *testing.T) {
		channel := mini("sk-cp-primary-secret")
		channel.Endpoint, channel.AllowHTTP = "http://api.minimaxi.com/v1", true
		row := findManaged(t, (&Gateway{Image: channel}).ModelDesk(), "image-01")
		if !row.Ready || row.ActiveBilling != "" || len(row.BillingModes) != 0 {
			t.Fatal(row)
		}
	})
}

func TestModelCatalogBillingUsesEachAdapterPrimary(t *testing.T) {
	mini := Channel{Endpoint: "https://api.minimaxi.com/v1", Model: "MiniMax-M3", APIKey: "sk-cp-private"}
	dash := Channel{Endpoint: "https://dashscope.aliyuncs.com/api/v1", APIKey: "sk-private"}
	g := &Gateway{Text: mini, Image: mini, Video: mini, VideoProtocol: "minimax", AudioMinimax: mini, ASR: mini, Dictation: dash, QwenImage: dash, ImageProtocol: "minimax"}
	g.Image.Model, g.Video.Model, g.AudioMinimax.Model, g.ASR.Model, g.Dictation.Model, g.QwenImage.Model = "image-01", "MiniMax-H3", "speech-2.8-hd", "asr-1.0", "qwen3-asr-flash", "qwen-image-3.0-pro"
	for _, id := range []string{"minimax-m3", "image-01", "image-01-live", "minimax-h3", "minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "minimax-speech-2.6-hd", "minimax-speech-2.6-turbo", "minimax-asr-1.0", "qwen3-asr-flash", "qwen-image-3.0-pro"} {
		t.Run(id, func(t *testing.T) {
			mode := "subscription"
			if strings.HasPrefix(id, "qwen") {
				mode = "paygo"
			}
			row := findManaged(t, g.ModelDesk(), id)
			if !row.Ready || row.ActiveBilling != mode || !reflect.DeepEqual(row.BillingModes, []string{mode}) {
				t.Fatal(row)
			}
		})
	}
	wan := &Gateway{Video: dash, VideoProtocol: "wan"}
	wan.Video.Model = "wan3.0-video"
	if row := findManaged(t, wan.ModelDesk(), "wan-3.0"); !row.Ready || row.ActiveBilling != "paygo" {
		t.Fatal(row)
	}
}

func TestModelCatalogBillingDoesNotAdvertiseDisabledOrUnboundMetadata(t *testing.T) {
	g := &Gateway{Image: Channel{Endpoint: "https://api.minimaxi.com/v1", Model: "image-01", APIKey: "sk-cp-private"}}
	meta, _ := OfficialModelMetadata("image-01")
	meta.Status = 0
	g = g.WithModelMetadata([]ModelMetadata{meta})
	row := findManaged(t, g.ModelDesk(), "image-01")
	if row.Ready || row.ActiveBilling != "" || len(row.BillingModes) != 0 {
		t.Fatal(row)
	}
	t.Setenv("ORAFO_DECISION_ENABLED", "false")
	decision := &Gateway{Decision: Channel{Endpoint: "https://dashscope.aliyuncs.com/compatible-mode/v1/systemone", Model: "decision-model-preview", APIKey: "sk-private"}, DecisionProvider: "bailian"}
	if row := findManaged(t, decision.ModelDesk(), "decision-model-preview"); row.Ready || row.ActiveBilling != "" || len(row.BillingModes) != 0 {
		t.Fatal(row)
	}
	for _, meta := range officialModels() {
		if strings.Contains(meta.tags, "billing=") || strings.Contains(meta.summary, "订阅优先") || strings.Contains(meta.summary, "paygo") || strings.Contains(meta.summary, "限时免费") {
			t.Fatalf("static metadata promises commercial routing or entitlement: %+v", meta)
		}
	}
}

func findManaged(t *testing.T, desk ModelDesk, id string) ManagedModel {
	t.Helper()
	for _, item := range desk.Models {
		if item.ID == id {
			return item
		}
	}
	t.Fatal(id)
	return ManagedModel{}
}

func findCatalog(t *testing.T, list []CatalogModel, id string) CatalogModel {
	t.Helper()
	for _, item := range list {
		if item.ID == id {
			return item
		}
	}
	t.Fatal(id)
	return CatalogModel{}
}

func ready(t *testing.T, list []CatalogModel, id string) bool {
	t.Helper()
	return findCatalog(t, list, id).Ready
}

func TestNilEndpointModelsNeverReadyOrPurchasable(t *testing.T) {
	g := &Gateway{}
	desk := g.ModelDesk()
	for _, id := range []string{"lib-image-2.5-pro", "lib-image-2.5-fast", "lib-image", "general-image-pro", "general-image-v2.1", "general-image-v2"} {
		row := findManaged(t, desk, id)
		if row.Ready || len(row.Endpoints) != 0 {
			t.Fatalf("%s should be placeholder: ready=%v endpoints=%v", id, row.Ready, row.Endpoints)
		}
	}
	for _, row := range g.ModelCatalog() {
		if row.Placeholder || strings.HasPrefix(row.ID, "lib-image") || strings.HasPrefix(row.ID, "general-image") {
			t.Fatalf("placeholder %s must not appear in public ModelCatalog", row.ID)
		}
		if row.Purchasable && (row.FixtureOnly || row.Placeholder || !row.Ready) {
			t.Fatalf("purchasable invariant broken for %s", row.ID)
		}
	}
}

func TestFixtureOnlyVideoModelsNotPurchasable(t *testing.T) {
	g := &Gateway{Video: Channel{Endpoint: "https://example.invalid", Model: "doubao-seedance-2-5-260628", APIKey: "k", AllowHTTP: true}}
	// Even if somehow ready via ability match, fixture-only must not be purchasable.
	for _, row := range catalogFrom(g, g.modelMetas()) {
		if !row.FixtureOnly {
			continue
		}
		if row.Purchasable {
			t.Fatalf("fixture-only %s must not be purchasable", row.ID)
		}
		if row.Verification == "" {
			t.Fatalf("fixture-only %s needs verification label", row.ID)
		}
	}
}
