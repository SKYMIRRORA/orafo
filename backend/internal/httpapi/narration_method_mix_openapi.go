package httpapi

import (
	"orafo/internal/domain"
	"sort"
)

// Profile-local wire shape. Do not weaken the project/Film Snapshot schema.
func registerNarrationMixProjectionSchema(schemas domain.Row) {
	id := func() domain.Row { return domain.Row{"type": "string", "format": "uuid"} }
	integer := func(min int) domain.Row { return domain.Row{"type": "integer", "minimum": min} }
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
	row := func(extra domain.Row, optional ...string) domain.Row {
		p := domain.Row{"id": id(), "workspaceId": id(), "projectId": id(), "branchId": id(), "revision": integer(1)}
		for k, v := range extra {
			p[k] = v
		}
		required := []string{}
		for k := range p {
			keep := true
			for _, o := range optional {
				if k == o {
					keep = false
				}
			}
			if keep {
				required = append(required, k)
			}
		}
		sort.Strings(required)
		return obj(p, required...)
	}
	asset := row(domain.Row{"mimeType": domain.Row{"type": "string"}, "name": domain.Row{"type": "string"}, "sha256": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "size": integer(1)})
	delete(asset["properties"].(domain.Row), "revision")
	r := []string{}
	for _, k := range asset["required"].([]string) {
		if k != "revision" {
			r = append(r, k)
		}
	}
	asset["required"] = r
	entity := row(domain.Row{"type": constant("audio"), "title": domain.Row{"type": "string"}})
	take := row(domain.Row{"entityId": id(), "assetId": id(), "selected": constant(false), "status": constant("candidate")})
	track := row(domain.Row{"timelineId": id(), "kind": constant("audio"), "order": integer(0), "muted": constant(false), "locked": constant(false)})
	clip := row(domain.Row{"timelineId": id(), "entityId": id(), "takeId": id(), "trackId": id(), "kind": constant("media"), "startTick": integer(0), "sourceInTick": integer(0), "durationTick": integer(1), "timebase": constant(1000), "sourceTimebase": constant(1000), "playbackRate": obj(domain.Row{"numerator": constant(1), "denominator": constant(1)}, "numerator", "denominator"), "volume": domain.Row{"type": "number", "minimum": 0, "maximum": 4}, "audioFades": ref("ClipAudioFades")}, "audioFades")
	p := domain.Row{"project": ref("Project"), "timeline": row(domain.Row{"timebase": constant(1000)}), "entities": arr(entity), "assets": arr(asset), "takes": arr(take), "tracks": arr(track), "clips": arr(clip), "captions": domain.Row{"type": "array", "maxItems": 0}}
	for _, k := range []string{"brief", "boardItems", "relations", "comments", "checkpoints", "history", "constraints", "reviews"} {
		p[k] = domain.Row{"type": "null"}
	}
	required := []string{}
	for k := range p {
		required = append(required, k)
	}
	sort.Strings(required)
	schemas["NarrationMixProjectionV1"] = obj(p, required...)
}
