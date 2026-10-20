package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"sort"
)

// Internal primitive plans have an exact profile-local wire shape. Never
// broaden the public Command endpoint or mutate its shared schema in place.
func registerNarrationCommandSchema(schemas domain.Row) {
	raw, err := json.Marshal(schemas["Command"])
	if err != nil {
		panic(err)
	}
	var copied map[string]any
	if err = json.Unmarshal(raw, &copied); err != nil {
		panic(err)
	}
	allowed := map[string]bool{"entity.create": true, "take.select": true, "speech.initialize": true, "speech.voice.create": true, "speech.save": true, "speech.adopt": true, "pronunciation.confirm": true, "pronunciation.entry.save": true, "pronunciation.entry.withdraw": true, "transcript.start": true, "transcript.correct": true, "transcript.speakers": true}
	variants := []any{}
	var envelope map[string]any
	for _, item := range copied["oneOf"].([]any) {
		branch := item.(map[string]any)
		props := branch["properties"].(map[string]any)
		kind, _ := props["type"].(map[string]any)["const"].(string)
		if !allowed[kind] {
			continue
		}
		if kind == "entity.create" {
			bytes, _ := json.Marshal(branch)
			_ = json.Unmarshal(bytes, &envelope)
		}
		if kind == "pronunciation.entry.save" {
			payload := props["payload"].(map[string]any)["properties"].(map[string]any)
			entry := payload["entry"].(map[string]any)
			entry["properties"].(map[string]any)["version"] = domain.Row{"type": "integer", "const": 0}
			entry["required"] = append(entry["required"].([]any), "version")
		}
		variants = append(variants, branch)
	}
	if envelope == nil {
		panic("Narration command schema requires the existing command envelope")
	}
	full := func(props domain.Row) domain.Row {
		keys := []string{}
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return obj(props, keys...)
	}
	id := func() domain.Row { return domain.Row{"type": "string", "format": "uuid"} }
	sha := func() domain.Row { return domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"} }
	zero := func() domain.Row { return domain.Row{"type": "integer", "const": 0} }
	text := func() domain.Row { return domain.Row{"type": "string", "minLength": 1} }
	props := envelope["properties"].(map[string]any)
	props["type"] = domain.Row{"type": "string", "const": "asset.import"}
	props["payload"] = full(domain.Row{
		"asset": full(domain.Row{"id": id(), "duration_ms": zero(), "width": zero(), "height": zero(), "mime_type": domain.Row{"const": "application/zip"}, "name": text(), "size": domain.Row{"type": "integer", "minimum": 1}, "sha256": sha(), "storage_key": text(), "metadata": full(domain.Row{"format": domain.Row{"const": "zip"}})}),
		"take":  full(domain.Row{"id": id(), "entity_id": id(), "asset_id": id(), "label": text(), "provenance": full(domain.Row{"kind": domain.Row{"const": "narration-audio-subtitle-package"}, "invocationId": id(), "planDigest": sha(), "manifestSHA256": sha()})}),
	})
	variants = append(variants, envelope)
	schemas["NarrationDomainCommandV1"] = domain.Row{"oneOf": variants}
	schemas["NarrationStepPlanV1"].(domain.Row)["properties"].(domain.Row)["command"] = ref("NarrationDomainCommandV1")
}
