package httpapi

import "orafo/internal/domain"

func registerCharacterIdentityOpenAPI(paths, schemas domain.Row) {
	id := UUIDSchema()
	text := domain.Row{"type": "string"}
	boundedText := func(max int) domain.Row { return domain.Row{"type": "string", "minLength": 1, "maxLength": max} }
	num := domain.Row{"type": "integer", "minimum": 1}
	date := domain.Row{"type": "string", "format": "date-time"}
	invariants := obj(domain.Row{"face": boundedText(1000), "hair": boundedText(1000), "body": boundedText(1000), "marks": boundedText(1000)}, "face", "hair", "body", "marks")
	source := obj(domain.Row{"projectId": id, "branchId": id, "entityId": id, "takeId": id, "assetId": id, "sha256": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "mime": domain.Row{"type": "string", "enum": []string{"image/png", "image/jpeg"}}, "size": domain.Row{"type": "integer", "minimum": 1, "maximum": 10000000}, "width": num, "height": num}, "projectId", "branchId", "entityId", "takeId", "assetId", "sha256", "mime", "size", "width", "height")
	schemas["CharacterIdentityInvariants"] = invariants
	schemas["CharacterIdentitySource"] = source
	schemas["CharacterIdentityVersion"] = obj(domain.Row{"id": id, "identityId": id, "number": num, "name": boundedText(100), "invariants": ref("CharacterIdentityInvariants"), "source": ref("CharacterIdentitySource"), "reviewNote": boundedText(1000), "createdAt": date}, "id", "identityId", "number", "name", "invariants", "source", "reviewNote", "createdAt")
	schemas["CharacterIdentity"] = obj(domain.Row{"id": id, "name": text, "revision": num, "latestVersionId": id, "versions": domain.Row{"type": "array", "items": ref("CharacterIdentityVersion")}}, "id", "name", "revision", "latestVersionId", "versions")
	schemas["CharacterIdentitySave"] = obj(domain.Row{"requestId": id, "identityId": id, "expectedRevision": domain.Row{"type": "integer", "minimum": 0}, "name": boundedText(100), "sourceProjectId": id, "sourceBranchId": id, "sourceEntityId": id, "sourceTakeId": id, "invariants": ref("CharacterIdentityInvariants"), "reviewConfirmed": domain.Row{"type": "boolean", "enum": []bool{true}}, "reviewNote": boundedText(1000)}, "requestId", "identityId", "expectedRevision", "name", "sourceProjectId", "sourceBranchId", "sourceEntityId", "sourceTakeId", "invariants", "reviewConfirmed", "reviewNote")
	schemas["CharacterIdentityBind"] = obj(domain.Row{"requestId": id, "versionId": id, "projectId": id, "branchId": id, "targetEntityId": id, "expectedBindingId": id}, "requestId", "versionId", "projectId", "branchId", "targetEntityId")
	schemas["CharacterIdentityBinding"] = obj(domain.Row{"id": id, "identityId": id, "versionId": id, "projectId": id, "branchId": id, "targetEntityId": id, "number": num, "referenceAssetId": id, "referenceTakeId": id, "reuseRequestId": id, "registeredBytes": domain.Row{"type": "integer", "minimum": 0}, "generationPrefix": text, "version": ref("CharacterIdentityVersion"), "createdAt": date}, "id", "identityId", "versionId", "projectId", "branchId", "targetEntityId", "number", "referenceAssetId", "referenceTakeId", "registeredBytes", "generationPrefix", "version", "createdAt")
	response := func(name string) domain.Row {
		return domain.Row{"200": domain.Row{"description": "Original immutable version or binding; no model calls, no automatic adoption or visual quality claim", "content": domain.Row{"application/json": domain.Row{"schema": ref(name)}}}, "400": domain.Row{"description": "Invalid or withdrawn source; keep original request identity after uncertain writes"}, "401": domain.Row{"description": "Unauthenticated"}, "403": domain.Row{"description": "CSRF, stale session or read-only membership"}, "404": domain.Row{"description": "Original receipt or scoped source missing"}, "409": domain.Row{"description": "Version or binding revision conflict"}}
	}
	parameter := func(name string) domain.Row {
		return domain.Row{"name": name, "in": "path", "required": true, "schema": id}
	}
	body := func(name string) domain.Row {
		return domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(name)}}}
	}
	schemas["CharacterIdentityList"] = obj(domain.Row{"items": domain.Row{"type": "array", "items": ref("CharacterIdentity")}, "limit": domain.Row{"type": "integer", "enum": []int{200}}}, "items", "limit")
	paths["/character-identities"] = domain.Row{"get": domain.Row{"summary": "Read workspace persistent personas and immutable versions (up to 200)", "responses": response("CharacterIdentityList")}, "post": domain.Row{"summary": "Explicitly reviewed canonical original and invariants; append immutable version with expectedRevision, original request receipt; old works stay pinned", "requestBody": body("CharacterIdentitySave"), "responses": response("CharacterIdentity")}}
	paths["/character-identities/{identityID}"] = domain.Row{"get": domain.Row{"summary": "Read persistent persona and all versions", "parameters": []domain.Row{parameter("identityID")}, "responses": response("CharacterIdentity")}}
	paths["/character-identities/saves/{requestID}"] = domain.Row{"get": domain.Row{"summary": "Read original author's fixed save receipt; never resubmit", "parameters": []domain.Row{parameter("requestID")}, "responses": response("CharacterIdentity")}}
	paths["/character-identities/{identityID}/bindings"] = domain.Row{"post": domain.Row{"summary": "Explicit fixed version binding to character; uses original quota-accounted cross-project reuse, original SHA and unadopted reference; expectedBindingId prevents silent updates", "parameters": []domain.Row{parameter("identityID")}, "requestBody": body("CharacterIdentityBind"), "responses": response("CharacterIdentityBinding")}}
	paths["/character-identities/bindings/{requestID}"] = domain.Row{"get": domain.Row{"summary": "Read original immutable binding; never imports or generates", "parameters": []domain.Row{parameter("requestID")}, "responses": response("CharacterIdentityBinding")}}
	paths["/projects/{projectID}/character-identities/{entityID}"] = domain.Row{"get": domain.Row{"summary": "Read currently pinned character version and actual reference; no following latest version", "parameters": []domain.Row{parameter("projectID"), parameter("entityID"), {"name": "branchId", "in": "query", "required": true, "schema": id}}, "responses": response("CharacterIdentityBinding")}}
}
