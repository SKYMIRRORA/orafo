package gateway

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestModelMetadataDisableRemovesMenuWithoutConfiguredAliasAndPreservesDesk(t *testing.T) {
	base := &Gateway{Image: Channel{Endpoint: "https://provider.test", Model: "image-01", APIKey: "private-key"}}
	row, _ := OfficialModelMetadata("image-01")
	row.Status = 0
	row.Summary = "人工说明"
	row.Tags = "portrait"
	row.Revision = 2
	g := base.WithModelMetadata([]ModelMetadata{row})
	for _, model := range g.ModelCatalog() {
		if model.ID == "image-01" || model.ID == "configured-image" {
			t.Fatal("disabled upstream returned through selection fallback", model)
		}
	}
	managed := findManaged(t, g.ModelDesk(), "image-01")
	if managed.Status != 0 || managed.Ready || managed.Revision != 2 || managed.SyncOfficial != 0 || managed.Summary != "人工说明" || managed.Tags != "portrait" {
		t.Fatal(managed)
	}
	if len(g.ModelDesk().Missing) != 0 {
		t.Fatal("disabled metadata became missing", g.ModelDesk())
	}
	if err := g.CheckModelAdmission(Request{Modality: "image"}); err == nil {
		t.Fatal("raw new request bypassed disabled menu model")
	}
	if err := g.CheckModelAdmission(Request{Modality: "image", ImageEdit: &ImageEditInput{}}); err == nil {
		t.Fatal("fallback image-edit path bypassed disabled model")
	}
	if !findCatalog(t, base.ModelCatalog(), "image-01").Ready {
		t.Fatal("metadata mutated original channel")
	}
	oldModel, oldConfiguration, oldErr := base.MethodConfiguration("image.generate")
	newModel, newConfiguration, newErr := g.MethodConfiguration("image.generate")
	if oldErr != nil || newErr != nil || !reflect.DeepEqual(oldModel, newModel) || oldConfiguration != newConfiguration {
		t.Fatal("presentation/status changed frozen provider configuration", oldModel, newModel, oldErr, newErr)
	}
	raw, _ := json.Marshal(g.ModelDesk())
	if strings.Contains(string(raw), "private-key") || strings.Contains(string(raw), "provider.test") {
		t.Fatal("credentials or endpoint exposed")
	}
}

func TestModelMetadataCustomRegistrationKeepsRealAdapterAndMissingIdentity(t *testing.T) {
	base := &Gateway{Image: Channel{Endpoint: "https://provider.test", Model: "studio-image", APIKey: "private-key"}}
	missing := base.MissingModelMetadata()
	if len(missing) != 1 {
		t.Fatal(missing)
	}
	row := missing[0]
	row.Name = "工作室模型"
	row.Summary = "只补资料"
	row.Revision = 1
	if err := base.ValidateModelMetadata(row); err != nil {
		t.Fatal(err)
	}
	g := base.WithModelMetadata([]ModelMetadata{row})
	selected := findCatalog(t, g.ModelCatalog(), row.ID)
	if !selected.Ready || selected.ConfiguredModel != "studio-image" || selected.Capability != "image.generate" || len(g.MissingModelMetadata()) != 0 {
		t.Fatal(selected, g.ModelDesk())
	}
	row.Status = 0
	stopped := base.WithModelMetadata([]ModelMetadata{row})
	if len(stopped.MissingModelMetadata()) != 0 || stopped.CheckModelAdmission(Request{Modality: "image"}) == nil {
		t.Fatal("custom disable lost ownership or dispatch guard")
	}
	row.Endpoint = "audio.tts"
	if err := g.ValidateModelMetadata(row); err == nil {
		t.Fatal("custom metadata changed adapter routing")
	}
}

func TestModelMetadataDraftAndNamedProviderAdmission(t *testing.T) {
	g := &Gateway{Video: Channel{Endpoint: "https://provider.test/api/v3", Model: "doubao-seedance-2-5-260628", APIKey: "k"}, VideoProtocol: "seedance", VideoDraft: true}
	row, _ := OfficialModelMetadata("seedance-2.5")
	row.Status = 0
	sample := g.WithModelMetadata([]ModelMetadata{row})
	if err := sample.CheckModelAdmission(Request{Modality: "video"}); err != nil {
		t.Fatal("full model disabled the independently registered sample", err)
	}
	row, _ = OfficialModelMetadata("seedance-2.5-sample")
	row.Status = 0
	if err := g.WithModelMetadata([]ModelMetadata{row}).CheckModelAdmission(Request{Modality: "video"}); err == nil {
		t.Fatal("draft request ignored stopped sample")
	}
	named := &Gateway{QwenImage: Channel{Endpoint: "https://provider.test", Model: "qwen-image-3.0-pro", APIKey: "k"}}
	row, _ = OfficialModelMetadata("qwen-image-3.0")
	row.Status = 0
	if err := named.WithModelMetadata([]ModelMetadata{row}).CheckModelAdmission(Request{Modality: "image", ImageProvider: "qwen-image-3.0"}); err == nil {
		t.Fatal("named image model bypassed disable")
	}
}

func TestModelMetadataDirectSpeechAdaptersAreManagedWithoutAddingMediaMenuChoices(t *testing.T) {
	g := &Gateway{Dictation: Channel{Endpoint: "https://provider.test", Model: "qwen3-asr-flash", APIKey: "k"}, ASR: Channel{Endpoint: "https://provider.test", Model: "asr-1.0", APIKey: "k"}}
	// Official catalog now covers the wired ASR/dictation upstreams for ModelDesk.
	for _, row := range g.MissingModelMetadata() {
		if row.Endpoint == "audio.dictate" || row.Endpoint == "audio.asr" {
			t.Fatal("official speech input still reported missing", row)
		}
	}
	for _, choice := range g.ModelCatalog() {
		if choice.ID == "minimax-asr-1.0" || choice.ID == "qwen3-asr-flash" || choice.Modality == "dictation" || choice.Modality == "transcription" {
			t.Fatal("speech input/transcription was offered as a media generation route", choice)
		}
	}
	desk := map[string]bool{}
	for _, item := range g.ModelDesk().Models {
		desk[item.ID] = true
	}
	if !desk["minimax-asr-1.0"] || !desk["qwen3-asr-flash"] {
		t.Fatal("official speech input missing from ModelDesk", desk)
	}
	for _, row := range []ModelMetadata{
		{ID: "minimax-asr-1.0", Modality: "transcription", Name: "MiniMax ASR 1.0", Vendor: "minimax", Endpoint: "audio.asr", Upstream: "asr-1.0", Status: 0},
		{ID: "qwen3-asr-flash", Modality: "dictation", Name: "Qwen dictation ASR Flash", Vendor: "aliyun", Endpoint: "audio.dictate", Upstream: "qwen3-asr-flash", Status: 0},
	} {
		managed := g.WithModelMetadata([]ModelMetadata{row})
		if managed.CheckNamedModelAdmission(row.Endpoint, row.Upstream) == nil {
			t.Fatal("direct adapter bypassed disable", row)
		}
	}
	// Persisted custom identities from before these official rows were added
	// still enforce their stop and remain editable as existing registrations.
	for _, row := range []ModelMetadata{
		{ID: CustomModelID("audio.asr", "asr-1.0"), Modality: "transcription", Name: "原转写资料", Vendor: "custom", Endpoint: "audio.asr", Upstream: "asr-1.0", Status: 0},
		{ID: CustomModelID("audio.dictate", "qwen3-asr-flash"), Modality: "dictation", Name: "原听写资料", Vendor: "custom", Endpoint: "audio.dictate", Upstream: "qwen3-asr-flash", Status: 0},
	} {
		managed := g.WithModelMetadata([]ModelMetadata{row})
		if err := managed.ValidateModelMetadata(row); err != nil {
			t.Fatal("old registration became uneditable", err)
		}
		if managed.CheckNamedModelAdmission(row.Endpoint, row.Upstream) == nil {
			t.Fatal("official name bypassed old custom stop", row.ID)
		}
	}
}

func TestModelMetadataSameUpstreamAcrossAdaptersHasIndependentIdentity(t *testing.T) {
	// Direct dictation and ASR currently allow distinct fixed upstream names.
	// The shared-name case is exercised on two real configurable adapters.
	g := &Gateway{Image: Channel{Endpoint: "https://provider.test", Model: "shared-model", APIKey: "k"}, Text: Channel{Endpoint: "https://provider.test", Model: "shared-model", APIKey: "k"}}
	rows := g.MissingModelMetadata()
	if len(rows) != 2 || rows[0].ID == rows[1].ID {
		t.Fatal("different adapter identities were collapsed", rows)
	}
	for _, row := range rows {
		if err := g.ValidateModelMetadata(row); err != nil {
			t.Fatal(err)
		}
		row.Status = 0
		managed := g.WithModelMetadata([]ModelMetadata{row})
		if err := managed.CheckNamedModelAdmission(row.Endpoint, row.Upstream); err == nil {
			t.Fatal("disabled adapter remained admitted", row)
		}
		otherEndpoint := "text.generate"
		if row.Endpoint == otherEndpoint {
			otherEndpoint = "image.generate"
		}
		if err := managed.CheckNamedModelAdmission(otherEndpoint, row.Upstream); err != nil {
			t.Fatal("same upstream incorrectly disabled a different adapter", row, err)
		}
		missing := managed.MissingModelMetadata()
		if len(missing) != 1 || missing[0].Endpoint != otherEndpoint {
			t.Fatal("remaining adapter disappeared after first registration", missing)
		}
	}
}

func TestModelMetadataNamedImageIdentityCannotBeShadowedBySameNameEdit(t *testing.T) {
	g := &Gateway{Image: Channel{Endpoint: "https://provider.test/v1/images/generations", Model: "qwen-image-3.0", APIKey: "general"}, QwenImage: Channel{Endpoint: "https://qwen.test", Model: "qwen-image-3.0", APIKey: "named"}}
	request := Request{Modality: "image", ImageProvider: "qwen-image-3.0"}
	row, _ := OfficialModelMetadata("qwen-image-3.0")
	row.Status = 0
	managed := g.WithModelMetadata([]ModelMetadata{row})
	if err := managed.CheckModelAdmission(request); err == nil {
		t.Fatal("disabled named provider was admitted through the same-name edit capability")
	}
	endpoint, model := managed.requestModelIdentity(request)
	if endpoint != "image.qwen" || model != "qwen-image-3.0" {
		t.Fatalf("named provider resolved to a same-name neighbor: %s %s", endpoint, model)
	}
	for _, other := range []Request{{Modality: "image"}, {Modality: "image", ImageEdit: &ImageEditInput{}}} {
		if err := managed.CheckModelAdmission(other); err != nil {
			t.Fatal("stopping the named route blocked the independent general/edit route", err)
		}
	}
}

func TestModelMetadataEveryNamedImageRouteUsesItsOwnCapability(t *testing.T) {
	for _, sample := range []struct{ id, capability string }{
		{"image-01-live", "image.live"},
		{"qwen-image-3.0-pro", "image.qwen-pro"},
		{"qwen-image-3.0", "image.qwen"},
		{"qwen-image-2.1", "image.local"},
	} {
		t.Run(sample.id, func(t *testing.T) {
			g := &Gateway{Image: Channel{Endpoint: "https://provider.test/v1/images/generations", Model: sample.id, APIKey: "general"}, ImageProtocol: "minimax", QwenImage: Channel{Endpoint: "https://qwen.test", Model: "qwen-image-3.0", APIKey: "named"}, LocalImage: Channel{Endpoint: "https://local.test", Model: "qwen-image-2.1", APIKey: "local"}}
			if _, ok := g.OpenImageProvider(sample.id); !ok {
				t.Fatal("test did not configure the implemented route", sample.id)
			}
			row, ok := OfficialModelMetadata(sample.id)
			if !ok {
				t.Fatal("route has no fixed metadata", sample.id)
			}
			row.Status = 0
			managed := g.WithModelMetadata([]ModelMetadata{row})
			request := Request{Modality: "image", ImageProvider: sample.id}
			endpoint, model := managed.requestModelIdentity(request)
			if endpoint != sample.capability || model != sample.id || managed.CheckModelAdmission(request) == nil {
				t.Fatal("named route used another same-name channel", endpoint, model)
			}
			if err := managed.CheckModelAdmission(Request{Modality: "image"}); err != nil {
				t.Fatal("named-route status leaked to the independent general route", err)
			}
		})
	}
}

func TestModelMetadataSeedreamEditAndReferenceResolveTheirImplementedCapability(t *testing.T) {
	g := &Gateway{Image: Channel{Endpoint: "https://general.test/v1/images/generations", Model: SeedreamEditModel, APIKey: "general"}, ImageEditEndpoint: "https://seedream.test", ImageEditProtocol: SeedreamEditProtocol, ImageEditModel: SeedreamEditModel, ImageEditAPIKey: "dedicated"}
	row, _ := OfficialModelMetadata("seedream-5.0-pro")
	row.Status = 0
	managed := g.WithModelMetadata([]ModelMetadata{row})
	for _, sample := range []struct {
		name, endpoint string
		request        Request
	}{
		{"edit", "image.edit", Request{Modality: "image", ImageEdit: &ImageEditInput{}}},
		{"reference", "image.multireference", Request{Modality: "image", ImageReferencePlan: &ImageReferenceProviderPlanV1{}}},
	} {
		t.Run(sample.name, func(t *testing.T) {
			endpoint, model := managed.requestModelIdentity(sample.request)
			if endpoint != sample.endpoint || model != SeedreamEditModel {
				t.Fatal("dedicated request used another capability identity", endpoint, model)
			}
			if err := managed.CheckModelAdmission(sample.request); err == nil {
				t.Fatal("stopped dedicated Seedream request admitted")
			}
		})
	}
	if err := managed.CheckModelAdmission(Request{Modality: "image"}); err != nil {
		t.Fatal("stopping dedicated Seedream blocked an independent same-name general route", err)
	}
}

func TestModelMetadataCustomFallbackEditStopChecksTheRegisteredEditIdentity(t *testing.T) {
	g := &Gateway{Image: Channel{Endpoint: "https://provider.test/v1/images/generations", Model: "studio-image", APIKey: "shared"}}
	var row ModelMetadata
	for _, missing := range g.MissingModelMetadata() {
		if missing.Endpoint == "image.edit" {
			row = missing
		}
	}
	if row.ID == "" || g.ValidateModelMetadata(row) != nil {
		t.Fatal("fixture did not register the real fallback edit adapter", row)
	}
	row.Status = 0
	managed := g.WithModelMetadata([]ModelMetadata{row})
	request := Request{Modality: "image", ImageEdit: &ImageEditInput{}}
	if err := managed.CheckModelAdmission(request); err == nil {
		t.Fatal("stopped custom edit was admitted through its same-name general channel")
	}
	if err := managed.CheckModelAdmission(Request{Modality: "image"}); err != nil {
		t.Fatal("edit-only status blocked an independent ordinary generation", err)
	}
}
