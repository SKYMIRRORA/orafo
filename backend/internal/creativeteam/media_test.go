package creativeteam

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/drama"
)

func mediaDefinition(t *testing.T, role, modality string) (Definition, string) {
	t.Helper()
	d := catalogDefinition(t, role)
	operationID, ok := MediaOperationFor(role, modality)
	if !ok {
		t.Fatal("test role has no channel", role, modality)
	}
	d.OperationIDs = append(d.OperationIDs, operationID)
	d.MediaLimits = &MediaLimits{MaxDurationSeconds: 60}
	switch modality {
	case "image":
		d.MediaLimits.MaxImages = 1
	case "speech":
		d.MediaLimits.MaxSpeechCharacters = 600
	case "video":
		d.MediaLimits.MaxVideoSeconds = 30
	}
	return d, operationID
}

func TestMediaDefaultsRemainOptInAndLegacyJSONStable(t *testing.T) {
	for _, persona := range Catalog().Personas {
		d := persona.Definition
		if d.MediaLimits != nil {
			t.Fatal("default media authority", persona.PersonaID)
		}
		for _, id := range d.OperationIDs {
			if drama.IsAgentMediaOperation(id) {
				t.Fatal("registered media permission automatically selected", persona.PersonaID, id)
			}
		}
		oldRaw, _ := json.Marshal(d)
		if bytes.Contains(oldRaw, []byte(`"mediaLimits"`)) {
			t.Fatal("nil field changed legacy serialization")
		}
		normalized, err := Normalize(DefinitionKind, persona.PersonaID, oldRaw)
		if err != nil || !bytes.Equal(oldRaw, normalized) || Digest(oldRaw) != Digest(normalized) {
			t.Fatalf("old definition changed: %s %v", persona.PersonaID, err)
		}
		for _, operation := range drama.AgentMediaOperations() {
			if CheckMediaDefinition(d, operation.OperationID) == nil {
				t.Fatal("legacy/default definition gained media authority", persona.PersonaID)
			}
		}
	}
}

func TestMediaExplicitPermissionAndIndependentLimits(t *testing.T) {
	for _, operation := range drama.AgentMediaOperations() {
		for _, role := range operation.AllowedRoles {
			modality := map[string]string{drama.AgentMediaImageOperation: "image", drama.AgentMediaSpeechOperation: "speech", drama.AgentMediaVideoOperation: "video"}[operation.OperationID]
			t.Run(role+"/"+modality, func(t *testing.T) {
				d, id := mediaDefinition(t, role, modality)
				r := ValidateDefinition(d)
				if !r.Valid || !r.Executable || CheckMediaDefinition(d, id) != nil {
					t.Fatalf("explicit media definition rejected %+v", r)
				}
				if d.Limits["maxAudioSeconds"] != 0 || d.Limits["maxObservationFrames"] != 0 || CheckTask(d, "professional."+role) != nil {
					t.Fatal("independent media limits changed text contract")
				}
				old := catalogDefinition(t, role)
				before, _ := json.Marshal(old)
				after, _ := json.Marshal(d)
				if Digest(before) == Digest(after) {
					t.Fatal("new permission did not require a new document digest")
				}
				for _, other := range drama.AgentMediaOperations() {
					if other.OperationID != id && CheckMediaDefinition(d, other.OperationID) == nil {
						t.Fatal("one permission unlocked another modality")
					}
				}
			})
		}
	}
	d, _ := mediaDefinition(t, "shot_execution", "image")
	d.OperationIDs = append(d.OperationIDs, drama.AgentMediaVideoOperation)
	d.MediaLimits.MaxVideoSeconds = 1
	d.MediaLimits.MaxDurationSeconds = 1800
	if !ValidateDefinition(d).Valid || CheckMediaDefinition(d, drama.AgentMediaVideoOperation) != nil {
		t.Fatal("explicitly configured combined channels rejected")
	}
}

func TestMediaLimitsRejectMissingHiddenAndExcessAuthority(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Definition)
	}{
		{"missing", func(d *Definition) { d.MediaLimits = nil }},
		{"zero images", func(d *Definition) { d.MediaLimits.MaxImages = 0 }},
		{"multiple images", func(d *Definition) { d.MediaLimits.MaxImages = 2 }},
		{"negative images", func(d *Definition) { d.MediaLimits.MaxImages = -1 }},
		{"hidden speech", func(d *Definition) { d.MediaLimits.MaxSpeechCharacters = 1 }},
		{"negative unselected speech", func(d *Definition) { d.MediaLimits.MaxSpeechCharacters = -1 }},
		{"hidden video", func(d *Definition) { d.MediaLimits.MaxVideoSeconds = 1 }},
		{"missing duration", func(d *Definition) { d.MediaLimits.MaxDurationSeconds = 0 }},
		{"excess duration", func(d *Definition) { d.MediaLimits.MaxDurationSeconds = 1801 }},
		{"role changed", func(d *Definition) { role := "director"; d.RoleID = &role }},
		{"old audio limit", func(d *Definition) { d.Limits["maxAudioSeconds"] = 1 }},
		{"duplicate permission", func(d *Definition) { d.OperationIDs = append(d.OperationIDs, drama.AgentMediaImageOperation) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, id := mediaDefinition(t, "art", "image")
			tc.edit(&d)
			if ValidateDefinition(d).Valid || CheckMediaDefinition(d, id) == nil {
				t.Fatal("media authority accepted", tc.name)
			}
		})
	}
	for _, modality := range []string{"speech", "video"} {
		role, maximum := "sound", 600
		if modality == "video" {
			role, maximum = "shot_execution", 30
		}
		for _, value := range []int{-1, 0, maximum + 1} {
			d, id := mediaDefinition(t, role, modality)
			if modality == "speech" {
				d.MediaLimits.MaxSpeechCharacters = value
			} else {
				d.MediaLimits.MaxVideoSeconds = value
			}
			if CheckMediaDefinition(d, id) == nil {
				t.Fatal("invalid selected media maximum", modality, value)
			}
		}
	}
	for _, role := range []string{"director", "image_prompt_compiler", "video_prompt_compiler", "animation_designer", "music_supervisor", "final_qc", "producer"} {
		d := catalogDefinition(t, role)
		d.OperationIDs = append(d.OperationIDs, drama.AgentMediaImageOperation)
		d.MediaLimits = &MediaLimits{MaxImages: 1, MaxDurationSeconds: 60}
		if ValidateDefinition(d).Valid || CheckMediaDefinition(d, drama.AgentMediaImageOperation) == nil {
			t.Fatal("role name granted generation", role)
		}
	}
	d := catalogDefinition(t, "art")
	d.MediaLimits = &MediaLimits{MaxDurationSeconds: 1}
	if ValidateDefinition(d).Valid {
		t.Fatal("hidden deadline without operation")
	}
	d.MediaLimits = &MediaLimits{}
	if !ValidateDefinition(d).Valid {
		t.Fatal("explicit all-zero disabled limits should be harmless")
	}
}

func TestMediaNormalizationIsStrictAndCannotInjectHiddenParameters(t *testing.T) {
	d, _ := mediaDefinition(t, "sound", "speech")
	raw, _ := json.Marshal(d)
	for _, replacement := range []string{
		`"maxSpeechCharacters":600.5`, `"maxSpeechCharacters":601`,
		`"maxSpeechCharacters":600,"providerUrl":"https://invalid.example"`,
		`"maxSpeechCharacters":600,"maxMusicSeconds":1`,
	} {
		bad := []byte(strings.Replace(string(raw), `"maxSpeechCharacters":600`, replacement, 1))
		if _, err := Normalize(DefinitionKind, d.PersonaID, bad); err == nil {
			t.Fatal("hidden media parameter accepted", replacement)
		}
	}
	if err := CheckMediaDefinition(d, "drama.media.music.create"); err == nil {
		t.Fatal("unknown media operation accepted")
	}
}
