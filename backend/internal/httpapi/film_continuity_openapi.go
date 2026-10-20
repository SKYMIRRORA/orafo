package httpapi

import "orafo/internal/domain"

func filmImageReviewsPropertySchema() domain.Row {
	hash := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	issues := domain.Row{"type": "array", "maxItems": 12, "uniqueItems": true, "items": domain.Row{"type": "string", "minLength": 1, "maxLength": 500}}
	review := obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "takeId": UUIDSchema(), "assetId": UUIDSchema(), "sha256": hash, "sourceDigest": hash, "decision": domain.Row{"type": "string", "enum": []string{"approved", "rejected"}}, "issues": issues, "reviewedAt": domain.Row{"type": "string", "format": "date-time"}}, "schemaVersion", "takeId", "assetId", "sha256", "sourceDigest", "decision", "issues", "reviewedAt")
	review["description"] = "Same takeId+sourceDigest is unique; replace that entry to change its decision, with command events retaining history. Rejected requires at least one nonempty issue. Take, original image SHA and server sourceDigest must match the same entity/branch. Only projection v2 can be approved; changed canon makes old approvals stale, never re-signs them."
	return domain.Row{"type": "array", "maxItems": 32, "items": review}
}

func filmContinuityPropertySchema() domain.Row {
	text := func(max int) domain.Row { return domain.Row{"type": "string", "minLength": 1, "maxLength": max} }
	list := func(item domain.Row, max int) domain.Row {
		return domain.Row{"type": "array", "items": item, "maxItems": max}
	}
	slug := domain.Row{"type": "string", "pattern": "^[a-z][a-z0-9_-]{0,39}$"}
	variant := func(kind string, props domain.Row, required ...string) domain.Row {
		props["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		props["kind"] = domain.Row{"type": "string", "const": kind}
		props["visualStyle"] = text(120)
		return obj(props, append([]string{"schemaVersion", "kind", "visualStyle"}, required...)...)
	}
	actor := obj(domain.Row{"actorId": UUIDSchema(), "position": text(80), "pose": text(100), "facing": text(60), "heldFixtureIds": list(slug, 4)}, "actorId", "position", "pose", "facing")
	fixtureState := obj(domain.Row{"fixtureId": slug, "state": text(40)}, "fixtureId", "state")
	frame := obj(domain.Row{"actors": list(actor, 4), "fixtures": list(fixtureState, 6)}, "actors", "fixtures")
	target := obj(domain.Row{"kind": domain.Row{"type": "string", "enum": []string{"actor", "fixture"}}, "id": text(100)}, "kind", "id")
	action := obj(domain.Row{"actorId": UUIDSchema(), "verb": text(160), "target": target, "hand": domain.Row{"type": "string", "enum": []string{"left", "right", "both", "none"}}, "phase": domain.Row{"type": "string", "enum": []string{"prepare", "perform", "complete", "hold"}}}, "verb", "hand", "phase")
	fixture := obj(domain.Row{"id": slug, "description": text(100), "placement": text(80), "movable": boolSchema(), "initialState": text(40), "allowedStates": list(text(40), 8), "controlsFixtureId": slug}, "id", "description", "placement", "movable", "initialState", "allowedStates")
	fixture["description"] = "Optional controlsFixtureId points from controller to controlled fixture in the same scene (switch.controlsFixtureId=lamp). No self, missing target or cycle. A changed controlled fixture requires the action to target its direct controller unless timeJump is explicitly true. Fixture slugs are never UUID-remapped."
	character := variant("character", domain.Row{"identity": text(180), "silhouette": text(100), "face": text(100), "palette": text(80), "clothing": text(100), "distinctiveFeatures": list(text(60), 4)}, "identity", "silhouette", "face", "palette", "clothing", "distinctiveFeatures")
	scene := variant("scene", domain.Row{"layout": text(180), "lighting": text(100), "landmarks": list(text(80), 4), "fixtures": list(fixture, 6)}, "layout", "lighting", "landmarks", "fixtures")
	shot := variant("shot", domain.Row{"sceneId": UUIDSchema(), "startState": frame, "endState": frame, "action": action, "camera": obj(domain.Row{"framing": text(80), "movement": text(160)}, "framing", "movement"), "screenDirection": text(100), "timeJump": boolSchema(), "timeJumpReason": text(120)}, "sceneId", "startState", "endState", "action", "camera", "screenDirection", "timeJump")
	return domain.Row{"oneOf": []domain.Row{character, scene, shot}, "description": "Persisted production continuity v1: character only on character, scene only on location, shot only on shot. Actor/scene UUIDs must resolve in this project and branch. Fixture slugs are scene-local, not entity IDs. Server enforces unique sets, fixture legal states, immutable fixtures not held, causal state changes, hold invariance and time-jump reason. This is structural validation, never visual approval."}
}
