package harness

import (
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/data"
)

func TestDramaDirectorCapabilitiesAreFrozenPlanningOnly(t *testing.T) {
	resource := dramaDirectorCapabilityResource()
	if resource.InputRefID != "director-capabilities" || resource.ID != "director-text-planning-v1" || resource.Kind != "capabilities" || resource.Revision != 1 || resource.Digest != dramaHash(resource.Data) {
		t.Fatal(resource)
	}
	if err := data.ValidateDramaDirectorCapabilities(resource.Data); err != nil {
		t.Fatal(err)
	}
	binding := DramaTaskBinding{RoleID: "director", Resources: []DramaFrozenResource{resource}}
	for _, features := range [][]string{{"planning.text"}, {"media.production"}, {"media.observation", "audio.observation"}} {
		args := marshal(map[string]any{"inputRefId": "director-capabilities", "requiredFeatureIds": features})
		got, err := dramaDirectorReadCapabilities(binding, args)
		if err != nil || !reflect.DeepEqual(json.RawMessage(resource.Data), got) {
			t.Fatal("capability read must preserve the whole original snapshot", err)
		}
	}
	for _, mutate := range []func(*DramaTaskBinding){
		func(b *DramaTaskBinding) { b.RoleID = "episode_writer" },
		func(b *DramaTaskBinding) { b.Resources = nil },
		func(b *DramaTaskBinding) { b.Resources[0].Digest = "forged" },
	} {
		copy := binding
		copy.Resources = append([]DramaFrozenResource{}, binding.Resources...)
		mutate(&copy)
		if _, err := dramaDirectorReadCapabilities(copy, marshal(map[string]any{"inputRefId": "director-capabilities", "requiredFeatureIds": []string{"planning.text"}})); err == nil {
			t.Fatal("role/resource/digest bypass")
		}
	}
	if _, err := dramaDirectorReadCapabilities(binding, marshal(map[string]any{"inputRefId": "director-capabilities", "requiredFeatureIds": []string{"unregistered-feature"}})); err == nil {
		t.Fatal("invented capability accepted")
	}
}
