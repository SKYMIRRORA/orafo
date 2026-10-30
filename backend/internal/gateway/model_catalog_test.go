package gateway

import (
	"encoding/json"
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

func TestModelDeskComfyLocalWaitAndBoundChannel(t *testing.T) {
	empty := findManaged(t, (&Gateway{}).ModelDesk(), "comfy-local")
	if empty.Ready || empty.Wait != "2min" || empty.Vendor != "selfhosted" || len(empty.Endpoints) != 1 || empty.Endpoints[0] != "image.comfy" || len(empty.BoundChannels) != 0 {
		t.Fatal(empty)
	}
	g := &Gateway{ComfyImage: Channel{Endpoint: "http://127.0.0.1:8188", Model: "comfy-local", APIKey: "k", AllowHTTP: true}}
	ready := findManaged(t, g.ModelDesk(), "comfy-local")
	if !ready.Ready || ready.Wait != "2min" || len(ready.BoundChannels) != 1 || ready.BoundChannels[0].Type != "comfy" || ready.BoundChannels[0].Name != "ComfyUI 本机" {
		t.Fatal(ready)
	}
	blocked := &Gateway{ComfyImage: Channel{Endpoint: "http://10.0.0.5:8188", Model: "comfy-local", APIKey: "k", AllowHTTP: true}}
	if findManaged(t, blocked.ModelDesk(), "comfy-local").Ready {
		t.Fatal("non-loopback http comfy must not be Ready on desk")
	}
}

func TestModelDeskGPTSovitsBoundChannel(t *testing.T) {
	empty := findManaged(t, (&Gateway{}).ModelDesk(), "gptsovits-v2")
	if empty.Ready || empty.Wait != "" || empty.Vendor != "selfhosted" || len(empty.Endpoints) != 1 || empty.Endpoints[0] != "audio.sovits" || len(empty.BoundChannels) != 0 {
		t.Fatal(empty)
	}
	g := &Gateway{AudioSovits: Channel{Endpoint: "https://sovits.example.test", Model: "gptsovits-v2"}, AudioSovitsVoices: []string{"v1"}}
	ready := findManaged(t, g.ModelDesk(), "gptsovits-v2")
	if !ready.Ready || ready.Wait != "" || len(ready.BoundChannels) != 1 || ready.BoundChannels[0].Type != "sovits" || ready.BoundChannels[0].Name != "GPT-SoVITS 配音" {
		t.Fatal(ready)
	}
	noVoices := &Gateway{AudioSovits: Channel{Endpoint: "https://sovits.example.test", Model: "gptsovits-v2"}}
	if findManaged(t, noVoices.ModelDesk(), "gptsovits-v2").Ready {
		t.Fatal("sovits without preset voices must not be Ready on desk")
	}
}

func TestModelDeskProjectsTimedWaitRows(t *testing.T) {
	row := findManaged(t, (&Gateway{}).ModelDesk(), "seedance-2.5")
	if row.Wait != "2min" {
		t.Fatalf("expected seedance desk wait 2min, got %#v", row.Wait)
	}
	comfy := findManaged(t, (&Gateway{}).ModelDesk(), "comfy-local")
	if comfy.Wait != "2min" {
		t.Fatalf("expected comfy desk wait 2min, got %#v", comfy.Wait)
	}
}

func TestModelDeskProjectsWaitForDecisionRows(t *testing.T) {
	g := &Gateway{}
	row := findManaged(t, g.ModelDesk(), "decision-model-preview")
	if row.Wait == "" || !strings.Contains(row.Wait, "决策") {
		t.Fatalf("expected decision wait note, got %#v", row.Wait)
	}
}
