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
	rows := g.MissingModelMetadata()
	found := 0
	for _, row := range rows {
		if row.Endpoint != "audio.dictate" && row.Endpoint != "audio.asr" {
			continue
		}
		found++
		row.Status = 0
		if err := g.ValidateModelMetadata(row); err != nil {
			t.Fatal(err)
		}
		managed := g.WithModelMetadata([]ModelMetadata{row})
		if managed.CheckNamedModelAdmission(row.Endpoint, row.Upstream) == nil {
			t.Fatal("direct adapter bypassed disable", row)
		}
		for _, choice := range managed.ModelCatalog() {
			if choice.ID == row.ID {
				t.Fatal("speech input/transcription was offered as a media generation route", choice)
			}
		}
	}
	if found != 2 {
		t.Fatal("direct adapter metadata missing", rows)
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
