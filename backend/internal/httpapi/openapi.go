package httpapi

import (
	"orafo/internal/domain"
	"sort"
)

func StringSchema() domain.Row    { return domain.Row{"type": "string"} }
func UUIDSchema() domain.Row      { return domain.Row{"type": "string", "format": "uuid"} }
func numberSchema() domain.Row    { return domain.Row{"type": "number"} }
func intSchema() domain.Row       { return domain.Row{"type": "integer", "format": "int64"} }
func boolSchema() domain.Row      { return domain.Row{"type": "boolean"} }
func arr(s domain.Row) domain.Row { return domain.Row{"type": "array", "items": s} }
func obj(properties domain.Row, required ...string) domain.Row {
	if required == nil {
		required = []string{}
	}
	return domain.Row{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}
func ref(s string) domain.Row          { return domain.Row{"$ref": "#/components/schemas/" + s} }
func nullable(s domain.Row) domain.Row { return domain.Row{"anyOf": []domain.Row{s, {"type": "null"}}} }
func CommandPayloadSchemas() map[string]domain.Row {
	id := UUIDSchema()
	str := StringSchema()
	num := numberSchema()
	integer := intSchema()
	object := domain.Row{"type": "object"}
	entityProperties := domain.Row{"type": "object", "properties": domain.Row{"dialogueSpeakerId": nullable(id), "filmContinuity": filmContinuityPropertySchema(), "filmImageReviews": filmImageReviewsPropertySchema(), "novelCanonSources": novelPropSourcesSchema()}, "description": "Versioned entity properties. dialogueSpeakerId is allowed only on shot: a character UUID in the same project and branch, or null for explicit narration. Dialogue text remains in notes. filmContinuity and filmImageReviews are strict versioned properties on character/location/shot; remove a property to clear it, null is invalid. novelCanonSources is prop-only original source provenance; new or changed entries require three actual source/canon/review note revisions in scope and expectedRevisions. Per project/branch/script scope the last entry is current; earlier entries retain history without adoption authority."}
	rat := obj(domain.Row{"numerator": integer, "denominator": integer}, "numerator", "denominator")
	position := obj(domain.Row{"id": id, "x": num, "y": num, "width": num, "height": num}, "id", "x", "y")
	m := map[string]domain.Row{
		"branch.create":            obj(domain.Row{"id": id, "name": str}, "name"),
		"branch.merge":             obj(domain.Row{"sourceBranchId": id, "selections": arr(obj(domain.Row{"resourceType": domain.Row{"type": "string", "enum": []string{"board", "brief", "entity", "timeline", "track", "take", "boardItem", "relation", "caption", "clip", "constraint"}}, "logicalId": id, "fields": arr(str)}, "resourceType", "logicalId", "fields"))}, "sourceBranchId", "selections"),
		"entity.create":            obj(domain.Row{"id": id, "type": domain.Row{"type": "string", "enum": []string{"note", "text", "script", "character", "location", "shot", "design", "audio", "video", "image", "reference", "sequence", "panel", "product", "prop"}}, "title": str, "content": str, "properties": entityProperties, "x": num, "y": num}, "type", "title"),
		"entity.update":            obj(domain.Row{"id": id, "title": str, "content": str, "properties": entityProperties}, "id"),
		"board.item.create":        obj(domain.Row{"id": id, "entityId": id, "x": num, "y": num, "width": num, "height": num}, "entityId"),
		"board.move":               obj(domain.Row{"items": arr(position)}, "items"),
		"relation.create":          obj(domain.Row{"id": id, "sourceId": id, "targetId": id, "type": str, "role": str, "order": integer, "versionPolicy": str, "sourceRevision": integer}, "sourceId", "targetId", "type"),
		"brief.revise":             obj(domain.Row{"id": id, "goal": str, "audience": str, "channel": str, "aspectRatio": str, "durationSeconds": integer, "style": str, "deliverables": arr(str)}, "id"),
		"take.select":              obj(domain.Row{"id": id}, "id"),
		"take.reuse":               obj(domain.Row{"id": id, "entityId": id, "sourceEntityId": id, "sourceTakeId": id, "assetId": id, "sha256": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "label": domain.Row{"type": "string", "maxLength": 300}}, "id", "entityId", "sourceEntityId", "sourceTakeId", "assetId", "sha256"),
		"novel.episode.link":       obj(domain.Row{"id": id, "parentProjectId": id, "parentBranchId": id, "parentScriptId": id, "handoffNoteId": id}, "id", "parentProjectId", "parentBranchId", "parentScriptId", "handoffNoteId"),
		"novel.episode.prop.reuse": obj(domain.Row{"id": id, "entityId": id, "linkId": id, "sourceEntityId": id, "sourceTakeId": id, "assetId": id, "sha256": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "label": domain.Row{"type": "string", "maxLength": 300}, "x": num, "y": num}, "id", "entityId", "linkId", "sourceEntityId", "sourceTakeId", "assetId", "sha256"),
		"take.clear":               obj(domain.Row{"entityId": id}, "entityId"),
		"clip.upsert":              obj(domain.Row{"id": id, "timelineId": id, "entityId": id, "takeId": nullable(id), "kind": domain.Row{"type": "string", "enum": []string{"media", "placeholder"}}, "trackId": id, "startTick": integer, "sourceInTick": integer, "durationTick": integer, "sourceTimebase": domain.Row{"type": "integer", "const": 1000}, "timebase": domain.Row{"type": "integer", "const": 1000}, "playbackRate": rat, "volume": num}, "entityId", "kind", "trackId", "startTick", "durationTick"),
		"caption.upsert":           obj(domain.Row{"id": id, "startTick": integer, "endTick": integer, "timebase": integer, "text": str, "style": domain.Row{"anyOf": []domain.Row{ref("CaptionStyle"), {"type": "null"}}}}, "startTick", "endTick", "text"),
		"constraint.set":           obj(domain.Row{"id": id, "entityId": id, "field": domain.Row{"type": "string", "enum": []string{"title", "content", "properties"}}, "reason": str, "enabled": boolSchema()}, "entityId", "field"),
		"comment.create":           obj(domain.Row{"id": id, "entityId": id, "roundId": id, "reviewedRevision": integer, "text": str, "anchor": object}, "text"),
		"comment.resolve":          obj(domain.Row{"id": id, "resolved": boolSchema()}, "id", "resolved"),
		"checkpoint.create":        obj(domain.Row{"name": str}, "name"),
		"review.openRound":         obj(domain.Row{"title": str, "reviewerIds": arr(id)}, "title"),
		"review.decide":            obj(domain.Row{"roundId": id, "note": domain.Row{"type": "string", "maxLength": 500}, "decision": domain.Row{"type": "string", "enum": []string{"approved", "changes_requested"}}}, "roundId", "decision"),
		"project.update":           obj(domain.Row{"name": str, "description": str, "tags": arr(str)}),
		"project.archive":          obj(domain.Row{"archived": boolSchema()}, "archived"),
		"command.undo":             obj(domain.Row{"commandId": id}, "commandId"),
	}
	for _, name := range []string{"entity.delete", "board.item.delete", "relation.delete", "clip.delete", "caption.delete"} {
		m[name] = obj(domain.Row{"id": id}, "id")
	}
	m["clip.replaceTake"] = obj(domain.Row{"usageId": id, "oldTakeId": id, "newTakeId": id, "sourceMap": obj(domain.Row{"oldStartTick": integer, "oldEndTick": integer, "newStartTick": integer, "newEndTick": integer, "evidence": str}, "oldStartTick", "oldEndTick", "newStartTick", "newEndTick", "evidence")}, "usageId", "oldTakeId", "newTakeId", "sourceMap")
	m["track.update"] = obj(domain.Row{"id": id, "locked": boolSchema(), "muted": boolSchema()}, "id")
	timelineVariants := []domain.Row{}
	for _, variant := range []struct {
		name     string
		props    domain.Row
		required []string
	}{
		{"split", domain.Row{"usageId": id, "atTick": integer}, []string{"usageId", "atTick"}},
		{"trim", domain.Row{"usageId": id, "startTick": integer, "endTick": integer}, []string{"usageId", "startTick", "endTick"}},
		{"slip", domain.Row{"usageId": id, "sourceInTick": integer}, []string{"usageId", "sourceInTick"}},
		{"move", domain.Row{"usageId": id, "startTick": integer, "trackId": id}, []string{"usageId", "startTick"}},
		{"delete", domain.Row{"usageId": id}, []string{"usageId"}},
		{"rippleDelete", domain.Row{"startTick": integer, "endTick": integer, "trackIds": arr(id)}, []string{"startTick", "endTick", "trackIds"}},
		{"insert", domain.Row{"clip": m["clip.upsert"]}, []string{"clip"}},
		{"overwrite", domain.Row{"clip": m["clip.upsert"]}, []string{"clip"}},
	} {
		variant.props["operation"] = domain.Row{"type": "string", "const": variant.name}
		timelineVariants = append(timelineVariants, obj(variant.props, append([]string{"operation"}, variant.required...)...))
	}
	m["timeline.edit"] = domain.Row{"type": "object", "oneOf": timelineVariants}
	for kind, schema := range scriptCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range mediaCandidateReviewCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range storySeriesCommandPayloadSchemas() {
		m[kind] = schema
	}
	m["clip.replaceTake"]["properties"].(domain.Row)["changeSet"] = ref("ChangeSetPlanV1")
	m["clip.replaceTake"]["properties"].(domain.Row)["mediaReview"] = ref("MediaCandidateReviewUsePin")
	for kind, schema := range deliveryCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range briefCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range entityDetailPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range transcriptCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range paperEditCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range speechCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range lifecycleCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range pronunciationCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range collectionCommandPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range assetOrganizationPayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range assetUsePayloadSchemas() {
		m[kind] = schema
	}
	for kind, schema := range brandCommandPayloadSchemas() {
		m[kind] = schema
	}
	registerCreativeToolsPayloadSchema(m)
	registerTextRevisionPayloads(m)
	registerProjectRecipePayloads(m)
	registerPaperExistingPayloads(m)
	registerStoryOutlinePayloads(m)
	registerFilmPayloads(m)
	registerComicPayloads(m)
	registerClipVisualPayloadSchemas(m)
	registerClipPictureMotionPayloadSchema(m)
	registerClipRatePayloadSchema(m)
	registerClipAudioDetachPayloadSchema(m)
	registerClipAudioFadesPayloadSchema(m)
	m[domain.GraphicClipApplyCommandV1] = ref("GraphicClipApplyV1")
	for kind, schema := range emotionDesignPayloadSchemas() {
		m[kind] = schema
	}
	return m
}
func emotionDesignPayloadSchemas() map[string]domain.Row {
	id := UUIDSchema()
	text := func(n int) domain.Row { return domain.Row{"type": "string", "maxLength": n} }
	list := func(item domain.Row, n int) domain.Row {
		return domain.Row{"type": "array", "items": item, "maxItems": n, "uniqueItems": true}
	}
	revision := domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	hash := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	kind := domain.Row{"type": "string", "enum": []string{"entity", "script"}}
	source := obj(domain.Row{"kind": kind, "id": id, "revision": revision, "sha256": hash}, "kind", "id", "revision", "sha256")
	intent := obj(domain.Row{"audience": text(1000), "context": text(1000), "medium": domain.Row{"type": "string", "enum": []string{"text", "image", "image_sequence", "audio", "video", "mixed"}}, "primary": list(text(500), 2), "secondary": list(text(500), 3), "aftertaste": text(500), "constraints": list(text(500), 20)}, "audience", "context", "medium", "primary", "secondary", "aftertaste", "constraints")
	anchor := obj(domain.Row{"sourceKind": kind, "sourceId": id, "sourceRevision": revision, "blockId": id, "blockRevision": revision, "blockSHA256": hash, "start": domain.Row{"type": "integer", "minimum": 0, "maximum": 10000000}, "end": domain.Row{"type": "integer", "minimum": 1, "maximum": 10000000}, "quote": text(4000), "sha256": hash}, "sourceKind", "sourceId", "sourceRevision", "start", "end", "quote", "sha256")
	beat := obj(domain.Row{"id": id, "title": text(120), "anchor": anchor, "event": text(1000), "choice": text(500), "cost": text(500), "feeling": text(200)}, "id", "title", "anchor", "event", "choice", "cost", "feeling")
	reveal := obj(domain.Row{"id": id, "fact": text(1000), "setupBeatIds": list(id, 16), "revealBeatId": id, "payoffBeatIds": list(id, 16), "audienceBefore": text(1000), "audienceAfter": text(1000)}, "id", "fact", "setupBeatIds", "revealBeatId", "payoffBeatIds", "audienceBefore", "audienceAfter")
	selected := list(id, domain.EmotionDesignMaxBeats)
	selected["minItems"] = 1
	return map[string]domain.Row{
		domain.EmotionDesignSave:          obj(domain.Row{"entityId": id, "recordId": id, "source": nullable(source), "intent": intent, "beats": list(beat, domain.EmotionDesignMaxBeats), "reveals": list(reveal, domain.EmotionDesignMaxReveals), "rebind": boolSchema()}, "entityId", "recordId", "source", "intent", "beats", "reveals"),
		domain.EmotionDesignReviewCommand: obj(domain.Row{"entityId": id, "recordId": id, "source": source, "beatIds": selected}, "entityId", "recordId", "source", "beatIds"),
	}
}
func CommandSchema() domain.Row {
	variants := []domain.Row{}
	payloads := CommandPayloadSchemas()
	kinds := []string{}
	for kind := range payloads {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		payload := payloads[kind]
		properties := domain.Row{"commandId": UUIDSchema(), "type": domain.Row{"type": "string", "const": kind}, "schemaVersion": domain.Row{"type": "integer", "const": 1}, "workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "actor": obj(domain.Row{"kind": domain.Row{"type": "string", "const": "user"}, "id": UUIDSchema()}, "kind", "id"), "scope": obj(domain.Row{"entityIds": arr(UUIDSchema()), "assetIds": arr(UUIDSchema()), "usageIds": arr(UUIDSchema()), "boardItemIds": arr(UUIDSchema())}, "entityIds"), "expectedRevisions": domain.Row{"type": "object", "additionalProperties": intSchema()}, "payload": payload, "correlationId": StringSchema(), "causationId": StringSchema(), "editLeases": arr(leaseProofSchema())}
		required := []string{"commandId", "type", "schemaVersion", "workspaceId", "projectId", "branchId", "actor", "scope", "expectedRevisions", "payload", "correlationId"}
		if kind == "clip.visual.set" || kind == "clip.picture-motion.set" || kind == "clip.rate.set" || kind == "clip.audio.detach" || kind == "clip.audio.fades.set" {
			properties["scope"].(domain.Row)["required"] = []string{"entityIds", "usageIds"}
			properties["scope"].(domain.Row)["properties"].(domain.Row)["usageIds"].(domain.Row)["minItems"] = 1
			properties["editLeases"].(domain.Row)["minItems"] = 1
			required = append(required, "editLeases")
		}
		variants = append(variants, obj(properties, required...))
	}
	return domain.Row{"type": "object", "oneOf": variants}
}
func OpenAPI() domain.Row {
	id, str, integer, num := UUIDSchema(), StringSchema(), intSchema(), numberSchema()
	stamp := domain.Row{"type": "string", "format": "date-time"}
	anyObj := domain.Row{"type": "object", "additionalProperties": true}
	schemas := domain.Row{
		"Command":       CommandSchema(),
		"Error":         obj(domain.Row{"code": str, "message": str, "retryable": boolSchema(), "requestId": str, "details": domain.Row{}, "currentRevision": integer}, "code", "message", "retryable", "requestId"),
		"CommandResult": obj(domain.Row{"branchId": id, "branchHeadRevision": integer, "commandId": id, "projectRevision": integer, "changes": arr(obj(domain.Row{"resourceType": str, "resourceId": id, "before": nullable(anyObj), "after": nullable(anyObj), "fields": arr(str)}, "resourceType", "resourceId", "before", "after", "fields")), "revisions": domain.Row{"type": "object", "additionalProperties": integer}, "eventId": integer, "replayed": boolSchema()}, "commandId", "projectRevision", "changes", "revisions", "eventId"),
		"Project":       obj(domain.Row{"defaultBranchId": id, "branchHeadRevision": integer, "id": id, "workspaceId": id, "branchId": id, "boardId": id, "timelineId": id, "name": str, "kind": domain.Row{"type": "string", "enum": []string{"blank", "visual", "narrative", "audio"}}, "description": str, "status": domain.Row{"type": "string", "enum": []string{"active", "archived"}}, "revision": integer, "tags": arr(str), "createdAt": stamp, "updatedAt": stamp}, "id", "workspaceId", "branchId", "boardId", "timelineId", "name", "kind", "description", "status", "revision", "createdAt", "updatedAt"),
		"Entity":        obj(domain.Row{"id": id, "workspaceId": id, "projectId": id, "branchId": id, "type": str, "title": str, "content": str, "properties": anyObj, "revision": integer, "createdAt": stamp, "updatedAt": stamp}, "id", "workspaceId", "projectId", "branchId", "type", "title", "content", "properties", "revision", "createdAt", "updatedAt"),
		"BoardItem":     obj(domain.Row{"id": id, "workspaceId": id, "projectId": id, "branchId": id, "boardId": id, "entityId": id, "x": num, "y": num, "width": num, "height": num, "zIndex": integer, "revision": integer}, "id", "boardId", "entityId", "x", "y", "width", "height", "revision"),
		"Asset":         obj(domain.Row{"id": id, "workspaceId": id, "projectId": id, "name": str, "mimeType": str, "size": integer, "sha256": str, "width": integer, "height": integer, "durationMs": integer, "metadata": anyObj, "url": str, "createdAt": stamp}, "id", "projectId", "name", "mimeType", "size", "sha256", "width", "height", "durationMs", "url", "createdAt"),
		"Take":          obj(domain.Row{"id": id, "workspaceId": id, "projectId": id, "branchId": id, "entityId": id, "assetId": id, "label": str, "status": str, "selected": boolSchema(), "provenance": anyObj, "revision": integer, "createdAt": stamp}, "id", "entityId", "assetId", "label", "status", "selected", "revision", "createdAt"),
		"Session":       obj(domain.Row{"role": str, "developer": domain.Row{"type": "boolean", "description": "Server-managed developer user allowlist; independent of workspace role and billing plan. Bearer access keys always return false."}, "user": obj(domain.Row{"id": id, "name": str, "role": str}, "id", "name", "role"), "workspace": obj(domain.Row{"id": id, "name": str, "role": str}, "id", "name", "role"), "csrfToken": str}, "role", "developer", "user", "workspace", "csrfToken"),
	}
	snapProps := domain.Row{"project": ref("Project"), "brief": anyObj, "timeline": anyObj, "entities": arr(ref("Entity")), "boardItems": arr(ref("BoardItem")), "assets": arr(ref("Asset")), "assetMetadata": arr(anyObj), "takes": arr(ref("Take"))}
	required := []string{}
	for _, k := range []string{"relations", "referenceBindings", "transcripts", "scripts", "tracks", "clips", "captions", "comments", "checkpoints", "history", "constraints", "reviews"} {
		snapProps[k] = arr(anyObj)
	}
	snapProps["referenceBindings"].(domain.Row)["description"] = "New project/branch reads always return the complete collection, including an explicit empty array, so a shot can freeze its empty prop-binding set. Optional only for compatibility with legacy imported snapshots."
	for k := range snapProps {
		// Snapshot omits these collections when empty. Keep the wire contract
		// compatible with both empty projects and projects containing content.
		if k == "assetMetadata" || k == "referenceBindings" || k == "transcripts" || k == "scripts" {
			continue
		}
		required = append(required, k)
	}
	sort.Strings(required)
	schemas["Snapshot"] = obj(snapProps, required...)
	jsonContent := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	response := func(schema domain.Row) domain.Row {
		return domain.Row{"description": "Success", "content": jsonContent(schema)}
	}
	operation := func(summary string, request, responseSchema domain.Row) domain.Row {
		o := domain.Row{"summary": summary, "responses": domain.Row{"200": response(responseSchema), "default": domain.Row{"description": "Structured error", "content": jsonContent(ref("Error"))}}}
		if request != nil {
			o["requestBody"] = domain.Row{"required": true, "content": jsonContent(request)}
		}
		return o
	}
	paths := domain.Row{}
	paths["/auth/status"] = domain.Row{"get": operation("Read initial account setup status", nil, obj(domain.Row{"needsSetup": boolSchema()}, "needsSetup"))}
	paths["/auth/status"].(domain.Row)["get"].(domain.Row)["security"] = []domain.Row{}
	for _, n := range []string{"setup", "login"} {
		credentials := domain.Row{"name": str, "password": passwordByteSchema(10)}
		if n == "login" {
			credentials["password"] = passwordByteSchema(1)
			credentials["workspaceId"] = id
		}
		op := operation("Authenticate or initialize local owner", obj(credentials, "name", "password"), ref("Session"))
		op["security"] = []domain.Row{}
		if n == "setup" {
			op["responses"].(domain.Row)["201"] = response(ref("Session"))
		}
		paths["/auth/"+n] = domain.Row{"post": op}
	}
	registerAccount := operation("Create an account and a separate workspace; an invitation is not required", obj(domain.Row{"name": str, "password": passwordByteSchema(10)}, "name", "password"), ref("Session"))
	registerAccount["security"] = []domain.Row{}
	registerAccount["responses"].(domain.Row)["201"] = response(ref("Session"))
	paths["/auth/register"] = domain.Row{"post": registerAccount}
	paths["/auth/session"] = domain.Row{"get": operation("Read authenticated session", nil, ref("Session"))}
	registerPersonalAgentOpenAPI(paths, schemas)
	registerBotsOpenAPI(paths, schemas)
	registerBotAcceptancesOpenAPI(paths, schemas)
	registerNovelSourcePreviewOpenAPI(paths, schemas)
	registerKnowledgeMemesOpenAPI(paths, schemas)
	registerKnowledgeModelInputOpenAPI(paths, schemas)
	registerKnowledgeRetrieveOpenAPI(paths, schemas)
	registerPlatformMessagesOpenAPI(paths, schemas)
	registerSupportFeedbackOpenAPI(paths, schemas)
	registerStorageSpaceOpenAPI(paths, schemas)
	registerUserProfileOpenAPI(paths, schemas)
	registerAccountAuthoringFeaturesOpenAPI(paths, schemas)
	registerProjectSpendingOpenAPI(paths, schemas)
	registerAccountSecurityOpenAPI(paths, schemas)
	registerAssetTrashOpenAPI(paths, schemas)
	registerAssetReuseOpenAPI(paths, schemas)
	registerCreativeToolsOpenAPI(paths, schemas)
	registerCharacterIdentityOpenAPI(paths, schemas)
	registerUgcLipsyncOpenAPI(paths, schemas)
	registerCouncilOpenAPI(paths, schemas)
	registerCommunityOpenAPI(paths, schemas)
	tokenProps := domain.Row{"id": id, "name": str, "scope": domain.Row{"type": "string", "enum": []string{"read", "write"}}, "expiresAt": stamp, "revokedAt": nullable(stamp), "createdAt": stamp}
	token := obj(tokenProps, "id", "name", "scope", "expiresAt", "revokedAt", "createdAt")
	schemas["AccessTokenMetadata"] = token
	tokenCreation := func(replayed bool) domain.Row {
		props := domain.Row{}
		for k, v := range tokenProps {
			props[k] = v
		}
		props["replayed"] = domain.Row{"type": "boolean", "const": replayed}
		required := []string{"id", "name", "scope", "expiresAt", "revokedAt", "createdAt", "replayed"}
		if !replayed {
			props["token"] = str
			required = append(required, "token")
		}
		return obj(props, required...)
	}
	issuedToken := domain.Row{"oneOf": []domain.Row{tokenCreation(false), tokenCreation(true)}}
	issueToken := operation("Issue a 30-day token; clientRequestId reuses the original metadata and never returns its secret again", obj(domain.Row{"name": str, "scope": domain.Row{"type": "string", "enum": []string{"read", "write"}}, "clientRequestId": id}, "name", "scope"), issuedToken)
	issueToken["responses"].(domain.Row)["201"] = response(issuedToken)
	paths["/auth/tokens"] = domain.Row{"get": operation("List own API token metadata", nil, obj(domain.Row{"items": arr(token)}, "items")), "post": issueToken}
	paths["/auth/tokens/{tokenID}"] = domain.Row{"get": operation("Read original own API token metadata without its secret or hash", nil, ref("AccessTokenMetadata")), "delete": operation("Any active member with a writable session may revoke their own API token", nil, obj(domain.Row{"revoked": boolSchema()}, "revoked"))}
	role := domain.Row{"type": "string", "enum": []string{"owner", "editor", "reviewer", "viewer"}}
	inviteRole := domain.Row{"type": "string", "enum": []string{"editor", "reviewer", "viewer"}}
	member := obj(domain.Row{"id": id, "workspaceId": id, "userId": id, "name": str, "role": role, "disabledAt": nullable(stamp), "revision": integer, "createdAt": stamp, "updatedAt": stamp}, "id", "workspaceId", "userId", "name", "role", "disabledAt", "revision", "createdAt", "updatedAt")
	invitation := obj(domain.Row{"id": id, "workspaceId": id, "createdBy": id, "role": inviteRole, "expiresAt": stamp, "revokedAt": nullable(stamp), "acceptedAt": nullable(stamp), "acceptedBy": nullable(id), "createdAt": stamp, "status": domain.Row{"type": "string", "enum": []string{"active", "expired", "revoked", "used"}}}, "id", "workspaceId", "createdBy", "role", "expiresAt", "revokedAt", "acceptedAt", "acceptedBy", "createdAt", "status")
	schemas["Member"] = member
	schemas["Invitation"] = invitation
	paths["/members"] = domain.Row{"get": operation("List current workspace members", nil, obj(domain.Row{"items": arr(ref("Member"))}, "items"))}
	paths["/members/{memberID}"] = domain.Row{"get": operation("Read an original member in the current workspace", nil, ref("Member")), "patch": operation("Owner changes ordinary roles or enabled status with a positive expectedRevision; ownership transfer is unsupported, and last active owner is preserved", obj(domain.Row{"role": role, "disabled": boolSchema(), "expectedRevision": domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}}, "expectedRevision"), ref("Member"))}
	createdInvite := domain.Row{"oneOf": []domain.Row{obj(domain.Row{"invitation": ref("Invitation"), "token": str, "acceptUrl": str, "replayed": domain.Row{"type": "boolean", "const": false}}, "invitation", "token", "acceptUrl", "replayed"), obj(domain.Row{"invitation": ref("Invitation"), "replayed": domain.Row{"type": "boolean", "const": true}}, "invitation", "replayed")}}
	createInvite := operation("Owner creates a one-use invitation; clientRequestId recovers original metadata without returning its token again", obj(domain.Row{"role": inviteRole, "expiresInHours": domain.Row{"type": "integer", "minimum": 1, "maximum": 168}, "clientRequestId": id}, "role"), createdInvite)
	createInvite["responses"].(domain.Row)["201"] = createInvite["responses"].(domain.Row)["200"]
	paths["/invitations"] = domain.Row{"get": operation("Owner lists invitation metadata without tokens", nil, obj(domain.Row{"items": arr(ref("Invitation"))}, "items")), "post": createInvite}
	paths["/invitations/{invitationID}"] = domain.Row{"get": operation("Owner reads an original invitation metadata without token, link, or hash", nil, ref("Invitation")), "delete": operation("Owner revokes an unused invitation", nil, ref("Invitation"))}
	inspectInvite := operation("Inspect a public invitation without member identity disclosure", nil, obj(domain.Row{"workspaceName": str, "role": inviteRole, "expiresAt": stamp, "status": str}, "workspaceName", "role", "expiresAt", "status"))
	inspectInvite["security"] = []domain.Row{}
	inspectInvite["parameters"] = []domain.Row{{"name": "token", "in": "query", "required": true, "schema": str}}
	paths["/invitations/inspect"] = domain.Row{"get": inspectInvite}
	acceptInviteRequest := obj(domain.Row{"token": str, "name": str, "password": passwordByteSchema(1), "accountMode": domain.Row{"type": "string", "enum": []string{"existing", "new"}}}, "token", "name", "password")
	acceptInviteRequest["oneOf"] = []domain.Row{
		{"type": "object", "properties": domain.Row{"accountMode": domain.Row{"type": "string", "const": "existing"}}, "required": []string{"accountMode"}},
		{"type": "object", "properties": domain.Row{"accountMode": domain.Row{"type": "string", "const": "new"}, "password": passwordByteSchema(10)}},
	}
	acceptInvite := operation("Atomically consume invitation and create a browser session; existing mode requires an existing account and original password, new mode never reuses an account, omission preserves legacy auto behavior", acceptInviteRequest, ref("Session"))
	acceptInvite["security"] = []domain.Row{}
	acceptInvite["responses"].(domain.Row)["201"] = response(ref("Session"))
	paths["/invitations/accept"] = domain.Row{"post": acceptInvite}
	paths["/workspace/audit"] = domain.Row{"get": operation("Owner reads durable membership and invitation audit", nil, obj(domain.Row{"items": arr(anyObj)}, "items"))}
	paths["/workspaces"] = domain.Row{"get": operation("List active workspaces for current account", nil, obj(domain.Row{"workspaces": arr(obj(domain.Row{"id": id, "name": str, "role": role}, "id", "name", "role"))}, "workspaces"))}
	paths["/workspaces/{workspaceID}/switch"] = domain.Row{"post": operation("Switch a browser session to another active membership", nil, ref("Session"))}
	paths["/auth/logout"] = domain.Row{"post": operation("Revoke current session", obj(domain.Row{}), obj(domain.Row{"signedOut": boolSchema()}, "signedOut"))}
	dictate := operation("Transcribe one short microphone clip with Qwen ASR. The audio is not stored.", nil, obj(domain.Row{"text": str}, "text"))
	dictate["requestBody"] = domain.Row{"required": true, "content": domain.Row{"multipart/form-data": domain.Row{"schema": obj(domain.Row{"audio": domain.Row{"type": "string", "format": "binary", "contentMediaType": "audio/wav"}}, "audio")}}}
	paths["/dictation"] = domain.Row{"post": dictate}
	createProject := operation("Create a project; supports Idempotency-Key", obj(domain.Row{"name": str, "kind": domain.Row{"type": "string", "enum": []string{"blank", "visual", "narrative", "audio"}}, "description": str}, "name", "kind"), ref("Project"))
	createProject["responses"].(domain.Row)["201"] = response(ref("Project"))
	paths["/projects"] = domain.Row{"get": operation("List current workspace projects", nil, obj(domain.Row{"projects": arr(ref("Project"))}, "projects")), "post": createProject}
	importResult := obj(domain.Row{"project": ref("Project"), "idMap": domain.Row{"type": "object", "additionalProperties": id}, "warnings": arr(str), "replayed": boolSchema()}, "project", "idMap", "warnings", "replayed")
	schemas["ProjectImportResult"] = importResult
	importProject := operation("Validate an editable ZIP, remap IDs, atomically create a new project; supports Idempotency-Key", nil, ref("ProjectImportResult"))
	importProject["requestBody"] = domain.Row{"required": true, "content": domain.Row{"multipart/form-data": domain.Row{"schema": obj(domain.Row{"file": domain.Row{"type": "string", "format": "binary"}, "name": str}, "file")}}}
	importProject["responses"].(domain.Row)["201"] = response(ref("ProjectImportResult"))
	importProject["parameters"] = []domain.Row{{"name": "Idempotency-Key", "in": "header", "schema": str}}
	paths["/projects/import"] = domain.Row{"post": importProject}
	registerArchivePublicationOpenAPI(paths, schemas)
	paths["/projects/{projectID}"] = domain.Row{"get": operation("Read consistent project snapshot", nil, ref("Snapshot"))}
	paths["/projects/{projectID}/import-source"] = domain.Row{"get": operation("Read source snapshot and historical evidence of an imported project", nil, anyObj)}
	paths["/projects/{projectID}/commands"] = domain.Row{"post": operation("Execute one atomic, scoped, version-checked domain command", ref("Command"), ref("CommandResult"))}
	uploadResult := obj(domain.Row{"asset": ref("Asset"), "take": nullable(ref("Take")), "entityId": nullable(id)}, "asset", "take", "entityId")
	upload := operation("Verify immutable original and candidate Take, or source-bound auxiliary mask without Take", nil, uploadResult)
	fileSchema := domain.Row{"type": "string", "format": "binary"}
	upload["requestBody"] = domain.Row{"required": true, "content": domain.Row{"multipart/form-data": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{obj(domain.Row{"file": fileSchema, "branchId": id, "entityId": id}, "file"), obj(domain.Row{"file": fileSchema, "branchId": id, "purpose": domain.Row{"type": "string", "const": "mask"}, "sourceAssetId": id}, "file", "purpose", "sourceAssetId")}}}}}
	upload["responses"].(domain.Row)["201"] = response(uploadResult)
	paths["/projects/{projectID}/assets"] = domain.Row{"post": upload}
	for _, name := range []string{"entities", "board-items", "relations", "assets", "takes", "timelines", "clips", "captions", "checkpoints", "reviews", "history", "constraints", "branches"} {
		path := "/projects/{projectID}/" + name
		v, ok := paths[path].(domain.Row)
		if !ok {
			v = domain.Row{}
		}
		v["get"] = operation("List scoped "+name, nil, obj(domain.Row{"items": arr(anyObj)}, "items"))
		paths[path] = v
	}
	for _, name := range []string{"checkpoints", "reviews"} {
		paths["/projects/{projectID}/"+name+"/{resourceID}"] = domain.Row{"get": operation("Read a frozen version with authenticated access", nil, anyObj)}
	}
	paths["/projects/{projectID}/events"] = domain.Row{"get": domain.Row{"summary": "Replay committed events using Last-Event-ID or cursor", "description": "Project-wide durable changes, not branch-filtered. This is a continuous SSE connection; clients must bound reads and preserve exact decimal int64 IDs. An interrupted or bounded read is not proof of complete history. Last-Event-ID takes precedence over cursor; the existing handler validates nonnegative int64 values.", "parameters": []domain.Row{{"name": "cursor", "in": "query", "schema": str, "description": "Exact decimal nonnegative int64 sequence; never round through a JSON number."}, {"name": "Last-Event-ID", "in": "header", "schema": str, "description": "Exact original sequence, taking precedence over cursor."}}, "responses": domain.Row{"200": domain.Row{"description": "SSE change events with durable sequence IDs", "content": domain.Row{"text/event-stream": domain.Row{"schema": str}}}}}}
	paths["/assets/{assetID}/file"] = domain.Row{"get": domain.Row{"summary": "Read authorized immutable file, supports byte Range", "responses": domain.Row{"200": domain.Row{"description": "File bytes", "content": domain.Row{"application/octet-stream": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}, "206": domain.Row{"description": "Partial content"}}}}
	paths["/projects/{projectID}/export"] = domain.Row{"get": domain.Row{"summary": "Export current consistent editable project or captions", "parameters": []domain.Row{{"name": "format", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"zip", "json", "srt", "vtt"}}}}, "responses": domain.Row{"200": domain.Row{"description": "ZIP or captions", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}, "text/plain": domain.Row{"schema": str}, "application/json": domain.Row{"schema": ref("Snapshot")}}}}}}
	branchSummary := obj(domain.Row{"id": id, "name": str, "headRevision": integer}, "id", "name", "headRevision")
	branchField := obj(domain.Row{"field": str, "path": str, "base": domain.Row{}, "source": domain.Row{}, "target": domain.Row{}, "conflict": boolSchema()}, "field", "path", "base", "source", "target", "conflict")
	branchItem := obj(domain.Row{"title": str, "resourceType": str, "logicalId": id, "sourceId": id, "targetId": id, "operation": domain.Row{"type": "string", "enum": []string{"create", "delete", "update"}}, "conflict": boolSchema(), "fields": arr(branchField)}, "title", "resourceType", "logicalId", "operation", "conflict", "fields")
	schemas["BranchDiff"] = obj(domain.Row{"source": branchSummary, "target": branchSummary, "baseBranchId": id, "baseHeadRevision": integer, "sourceBranchId": id, "targetBranchId": id, "sourceHeadRevision": integer, "targetHeadRevision": integer, "scope": obj(domain.Row{"entityIds": arr(id), "usageIds": arr(id), "boardItemIds": arr(id)}, "entityIds"), "items": arr(branchItem)}, "source", "target", "baseBranchId", "baseHeadRevision", "sourceBranchId", "targetBranchId", "sourceHeadRevision", "targetHeadRevision", "scope", "items")
	paths["/projects/{projectID}/branches/{branchID}/diff"] = domain.Row{"get": operation("Compare immutable fork base, source and target creative facts", nil, ref("BranchDiff"))}
	paths["/projects/{projectID}/branches/{branchID}/diff"].(domain.Row)["get"].(domain.Row)["parameters"] = []domain.Row{{"name": "targetBranchId", "in": "query", "schema": id}}
	paths["/projects/{projectID}/exports"] = domain.Row{"post": operation("Prepare a download URL for the requested branch; files verified when downloaded", obj(domain.Row{"format": domain.Row{"type": "string", "enum": []string{"zip", "json", "srt", "vtt"}}, "branchId": id}), obj(domain.Row{"format": str, "url": str, "status": str, "note": str}, "format", "url", "status", "note"))}
	for _, name := range []string{"", "/entities", "/board-items", "/relations", "/assets", "/takes", "/timelines", "/clips", "/captions", "/checkpoints", "/reviews", "/history", "/constraints", "/export"} {
		item := paths["/projects/{projectID}"+name].(domain.Row)
		get := item["get"].(domain.Row)
		params, _ := get["parameters"].([]domain.Row)
		get["parameters"] = append(params, domain.Row{"name": "branchId", "in": "query", "schema": id, "description": "Selected creative branch; omission selects project default main branch."})
	}
	paths["/mcp"] = domain.Row{"post": operation("MCP 2025-11-25 stateless JSON-RPC tools endpoint", obj(domain.Row{"jsonrpc": domain.Row{"type": "string", "const": "2.0"}, "id": domain.Row{"oneOf": []domain.Row{str, integer}}, "method": str, "params": anyObj}, "jsonrpc", "method"), anyObj)}
	registerDeliveryOpenAPI(paths, schemas)
	registerStorySeriesOpenAPI(paths, schemas)
	registerMediaCandidateReviewsOpenAPI(paths, schemas)
	registerChangeSetOpenAPI(paths, schemas)
	registerLifecycleOpenAPI(paths, schemas)
	registerProjectTeamOpenAPI(paths, schemas)
	registerBriefOpenAPI(paths, schemas)
	registerEntityDetailsOpenAPI(paths, schemas)
	registerCharacterMethodSourcesOpenAPI(paths, schemas)
	registerResearchMethodSourcesOpenAPI(paths, schemas)
	registerCharacterMethodsOpenAPI(paths, schemas)
	registerProductVisualMethodsOpenAPI(paths, schemas)
	registerReferenceVideoOpenAPI(paths, schemas)
	registerTranscriptOpenAPI(paths, schemas)
	registerAssetSearchOpenAPI(paths, schemas)
	registerAssetUsageImpactOpenAPI(paths, schemas)
	registerAssetReferenceScanOpenAPI(paths, schemas)
	registerAssetUseRecordsOpenAPI(paths, schemas)
	registerCreationProcessOpenAPI(paths, schemas)
	registerProjectListOpenAPI(paths, schemas)
	registerProjectCreationOpenAPI(paths, schemas)
	registerRenderPlanOpenAPI(paths, schemas)
	registerProgramPreviewOpenAPI(paths, schemas)
	registerRenderPlanV3OpenAPI(paths, schemas)
	registerRenderPlanV4OpenAPI(paths, schemas)
	registerClipPictureMotionOpenAPI(paths, schemas)
	registerRenderPlanV5OpenAPI(paths, schemas)
	registerRenderPlanV6OpenAPI(paths, schemas)
	registerAudioDeliveryOpenAPI(paths, schemas)
	registerClipRateOpenAPI(paths, schemas)
	registerClipAudioDetachOpenAPI(paths, schemas)
	registerClipAudioFadesOpenAPI(paths, schemas)
	registerWaveformOpenAPI(paths, schemas)
	registerCaptionLayoutOpenAPI(paths, schemas)
	registerCollectionOpenAPI(paths, schemas)
	registerAssetOrganizationOpenAPI(paths, schemas)
	registerBrandOpenAPI(paths, schemas)
	registerPaperEditOpenAPI(paths, schemas)
	registerScriptOpenAPI(paths, schemas)
	registerCollaborationOpenAPI(paths, schemas)
	registerUploadsOpenAPI(paths, schemas)
	registerMethodInstallOpenAPI(paths, schemas)
	registerSkillAuthoringOperationsOpenAPI(paths, schemas)
	registerMCPReadOpenAPI(paths, schemas)
	registerTextRevisionOpenAPI(paths, schemas)
	registerProjectRecipeOpenAPI(paths, schemas)
	registerPaperExistingOpenAPI(paths, schemas)
	registerStoryOutlineOpenAPI(paths, schemas)
	registerHarnessTextProposalOpenAPI(paths, schemas)
	registerHarnessStoryOutlineOpenAPI(paths, schemas)
	registerFilmOpenAPI(paths, schemas)
	registerComicOpenAPI(paths, schemas)
	registerStoryMethodSourceOpenAPI(paths, schemas)
	registerStoryMethodExecutionOpenAPI(paths, schemas)
	registerNarrationMethodOpenAPI(paths, schemas)
	registerSeriesAdaptationOpenAPI(paths, schemas)
	registerCompleteReceiptsOpenAPI(paths, schemas)
	registerSkillInvocationOpenAPI(paths, schemas)
	registerAuthorSkillCatalogOpenAPI(paths, schemas)
	registerMemoryRetrievalOpenAPI(paths, schemas)
	registerContextCompactionOpenAPI(paths, schemas)
	registerCreativeDecisionOpenAPI(paths, schemas)
	registerRunDisplayOpenAPI(paths, schemas)
	registerResearchMethodsOpenAPI(paths, schemas)
	registerComicMethodOpenAPI(paths, schemas)
	registerInterviewMethodOpenAPI(paths, schemas)
	registerLongVideoMethodOpenAPI(paths, schemas)
	registerRuntimeCoreOpenAPI(paths, schemas)
	registerRuntimeNodeConversationOpenAPI(paths, schemas)
	registerRunTraceOpenAPI(paths, schemas)
	registerRunDiagnosticsOpenAPI(paths, schemas)
	registerRuntimeReferenceFenceOpenAPI(paths, schemas)
	registerRuntimeWorkflowOpenAPI(paths, schemas)
	registerDramaProductionOpenAPI(paths, schemas)
	registerDramaKnowledgeOpenAPI(paths, schemas)
	registerSupplementalAPIOpenAPI(paths, schemas)
	registerRuntimePersonalOpenAPI(paths, schemas)
	registerRuntimeNodeConversationOpenAPI(paths, schemas)
	registerCacheDraftsOpenAPI(paths, schemas)
	registerRuntimeSandboxOpenAPI(paths, schemas)
	registerRuntimeRequestDefaultsOpenAPI(schemas)
	registerScriptSetterOpenAPI(paths, schemas)
	registerNovelEpisodePropsOpenAPI(paths, schemas)
	registerCreativeTeamOpenAPI(paths, schemas)
	registerModelMetadataOpenAPI(paths, schemas)
	registerConsoleObservationsOpenAPI(paths, schemas)
	registerAgentMediaOpenAPI(paths, schemas)
	registerImageBatchOpenAPI(paths, schemas)
	registerFeatureProgressOpenAPI(paths, schemas)
	registerContactAuthOpenAPI(paths, schemas)
	registerDecisionRuntimeOpenAPI(paths, schemas)
	registerLayerAnimationOpenAPI(paths, schemas)
	registerWorkspaceCompletionOpenAPI(paths, schemas)
	completeRuntimeDependencyErrorResponses(paths)
	completeOpenAPIPathParameters(paths)
	return domain.Row{"openapi": "3.1.0", "info": domain.Row{"title": "ORAFO Command API", "version": "0.1.0", "description": "Implemented creative API contract. Cookie writes require X-CSRF-Token. API tokens are hashed, expiring, and scoped to read or write. Runtime/media have additional module contracts."}, "servers": []domain.Row{{"url": "/api/v1"}}, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "paths": paths, "components": domain.Row{"securitySchemes": domain.Row{"sessionCookie": domain.Row{"type": "apiKey", "in": "cookie", "name": "orafo_session"}, "bearerAuth": domain.Row{"type": "http", "scheme": "bearer"}}, "schemas": schemas}}
}
func contains(s, part string) bool {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
