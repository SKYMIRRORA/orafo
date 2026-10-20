package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestMethodDomainUnionRetainsIndependentProfiles(t *testing.T) {
	profiles := []struct {
		field string
		key   string
		value MethodDomainExecutionV1
	}{
		{"Story", "story", MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Story: &StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: ScriptHash("story"), MaxShots: 36, Stages: StoryMethodStageDefinitionsV1()}}},
		{"Comic", "comic", MethodDomainExecutionV1{SchemaVersion: 1, Kind: "comic-structure", Comic: &ComicMethodExecutionV1{SchemaVersion: 1, Adapter: ComicMethodProfileV1, PackageSHA256: ScriptHash("comic")}}},
		{"SeriesAdaptation", "seriesAdaptation", MethodDomainExecutionV1{SchemaVersion: 1, Kind: "series-adaptation", SeriesAdaptation: &SeriesAdaptationExecutionV1{SchemaVersion: 1, Kind: "series-adaptation", Adapter: SeriesAdaptationProfileV1, PackageSHA256: ScriptHash("series"), MaxVariants: 24, MaxSourceMilliseconds: 500000, OutputKind: "multiversion-editable-package", Stages: SeriesAdaptationStagesV1()}}},
		{"Interview", "interview", MethodDomainExecutionV1{SchemaVersion: 1, Kind: "interview-program", Interview: &InterviewMethodExecutionV1{SchemaVersion: 1, Adapter: InterviewMethodProfileV1, PackageSHA256: ScriptHash("interview")}}},
		{"LongVideo", "longVideo", MethodDomainExecutionV1{SchemaVersion: 1, Kind: "long-video-recut", LongVideo: &LongVideoMethodExecutionV1{SchemaVersion: 1, Adapter: LongVideoMethodProfileV1, PackageSHA256: ScriptHash("long-video")}}},
	}
	for _, profile := range profiles {
		t.Run(profile.value.Kind, func(t *testing.T) {
			raw, err := json.Marshal(profile.value)
			if err != nil {
				t.Fatal(err)
			}
			var restored MethodDomainExecutionV1
			if err = json.Unmarshal(raw, &restored); err != nil || !reflect.DeepEqual(restored, profile.value) {
				t.Fatal("independent method no longer round trips", err)
			}
			for _, other := range profiles {
				if other.field == profile.field {
					continue
				}
				t.Run("reject-"+other.value.Kind, func(t *testing.T) {
					mixed := profile.value
					reflect.ValueOf(&mixed).Elem().FieldByName(other.field).Set(reflect.ValueOf(other.value).FieldByName(other.field))
					if mixed.Validate() == nil {
						t.Fatal("in-process method borrowed another execution profile")
					}
					var wire map[string]json.RawMessage
					if err := json.Unmarshal(raw, &wire); err != nil {
						t.Fatal(err)
					}
					wire[other.key], err = json.Marshal(reflect.ValueOf(other.value).FieldByName(other.field).Interface())
					if err != nil {
						t.Fatal(err)
					}
					mixedRaw, err := json.Marshal(wire)
					if err != nil {
						t.Fatal(err)
					}
					if json.Unmarshal(mixedRaw, &restored) == nil {
						t.Fatal("wire accepted two independent execution profiles")
					}
				})
			}
		})
	}
}
