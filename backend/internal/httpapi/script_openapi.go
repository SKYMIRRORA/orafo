package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"time"
)

// This describes the existing immutable revision response. documentSha256 is
// computed from Document when read; no second document or mutable head is stored.
type ScriptRevisionSnapshot struct {
	ID               string                `json:"id"`
	WorkspaceID      string                `json:"workspaceId"`
	ProjectID        string                `json:"projectId"`
	BranchID         string                `json:"branchId"`
	EntityID         string                `json:"entityId"`
	OriginalDocument domain.ScriptOriginal `json:"originalDocument"`
	Document         domain.ScriptDocument `json:"document"`
	DocumentSHA256   string                `json:"documentSha256"`
	Revision         int64                 `json:"revision"`
	CreatedAt        time.Time             `json:"createdAt"`
	UpdatedAt        time.Time             `json:"updatedAt"`
}

func scriptCommandPayloadSchemas() map[string]domain.Row {
	id, str := UUIDSchema(), StringSchema()
	blocks := arr(briefTypeSchema(reflect.TypeOf(domain.ScriptBlock{})))
	scenes := arr(briefTypeSchema(reflect.TypeOf(domain.ScriptScene{})))
	return map[string]domain.Row{
		"script.story-state.save":     obj(domain.Row{"id": id, "state": briefTypeSchema(reflect.TypeOf(domain.StoryState{}))}, "id", "state"),
		"script.import":               obj(domain.Row{"id": id, "entityId": id, "sourceAssetId": id, "sourceSha256": str, "mode": str, "title": str, "confirmed": boolSchema()}, "id", "entityId", "sourceAssetId", "sourceSha256", "mode", "confirmed"),
		"script.initialize":           obj(domain.Row{"id": id, "entityId": id, "blocks": blocks, "scenes": scenes}, "id", "entityId", "blocks", "scenes"),
		"script.save":                 obj(domain.Row{"id": id, "blocks": blocks, "scenes": scenes, "storySubject": briefTypeSchema(reflect.TypeOf(domain.StoryMethodSubjectCommandV1{})), "storySubjectUpdate": briefTypeSchema(reflect.TypeOf(domain.StoryMethodSubjectUpdateV1{})), "storySubjectRemove": briefTypeSchema(reflect.TypeOf(domain.StoryMethodSubjectRemoveV1{}))}, "id", "blocks", "scenes"),
		"coverage.requirement.upsert": obj(domain.Row{"id": id, "requirementId": id, "text": str, "blockId": id, "start": intSchema(), "end": intSchema(), "disposition": str, "reason": str}, "id", "requirementId", "text", "blockId", "start", "end"),
		"coverage.link.upsert":        obj(domain.Row{"id": id, "linkId": id, "requirementId": id, "targetEntityId": id, "takeId": str, "remove": boolSchema()}, "id", "linkId"),
		"coverage.confirm":            obj(domain.Row{"id": id, "linkId": id, "reason": str}, "id", "linkId", "reason"),
		"script.shots.propose":        obj(domain.Row{"id": id, "proposalId": id, "requirementId": id, "title": str, "description": str, "durationSeconds": numberSchema()}, "id", "proposalId", "requirementId", "title", "description", "durationSeconds"),
		"script.shots.apply":          obj(domain.Row{"id": id, "proposalId": id, "confirmed": boolSchema()}, "id", "proposalId", "confirmed"),
	}
}
func registerScriptOpenAPI(paths, schemas domain.Row) {
	schemas["StoryStateContext"] = briefTypeSchema(reflect.TypeOf(data.StoryStateContext{}))
	paths["/projects/{projectID}/scripts/{scriptID}/story-state"] = domain.Row{"get": domain.Row{"summary": "Read current canonical story facts, knowledge and obligations with version-derived stale and premature-knowledge issues; never dispatch or adopt", "parameters": []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "scriptID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Current original script and derived story-state projection", "content": domain.Row{"application/json": domain.Row{"schema": ref("StoryStateContext")}}}}}}
	for p, method := range map[string]string{"/projects/{projectID}/scripts/file-capabilities": "get", "/projects/{projectID}/scripts/file-preview": "post", "/projects/{projectID}/scripts/import": "post", "/projects/{projectID}/scripts/{scriptID}/export": "get"} {
		paths[p] = domain.Row{method: domain.Row{"summary": "Strict UTF-8 original file import or fixed revision export; source bytes and existing script identities remain separate", "responses": domain.Row{"200": domain.Row{"description": "Verified preview, original import receipt or fixed export"}}}}
	}
	schemas["ScriptDocument"] = briefTypeSchema(reflect.TypeOf(domain.ScriptDocument{}))
	schemas["ScriptCoverageState"] = briefTypeSchema(reflect.TypeOf(domain.ScriptCoverageState{}))
	paths["/projects/{projectID}/scripts/parse"] = domain.Row{"post": domain.Row{"summary": "Read-only conservative Fountain preview; unknown paragraphs remain raw", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"text": StringSchema(), "fountain": boolSchema()}, "text")}}}, "responses": domain.Row{"200": domain.Row{"description": "Unsaved candidate blocks and scenes"}}}}
	for p, summary := range map[string]string{"/projects/{projectID}/scripts/{scriptID}/revisions/{revision}": "Read immutable source revision in the current project and branch", "/projects/{projectID}/scripts/commands/{commandID}": "Read the original command receipt without submitting another command"} {
		paths[p] = domain.Row{"get": domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Authenticated scoped historical result"}, "404": domain.Row{"description": "No recorded result; absence does not establish that the request never arrived"}}}}
	}
	schemas["ScriptRevisionSnapshot"] = briefTypeSchema(reflect.TypeOf(ScriptRevisionSnapshot{}))
	revisionProperties := schemas["ScriptRevisionSnapshot"].(domain.Row)["properties"].(domain.Row)
	revisionProperties["createdAt"] = domain.Row{"type": "string", "format": "date-time"}
	revisionProperties["updatedAt"] = domain.Row{"type": "string", "format": "date-time"}
	paths["/projects/{projectID}/scripts/{scriptID}/revisions/{revision}"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["200"] = domain.Row{"description": "Original immutable Script revision with server canonical document SHA; read-only", "content": domain.Row{"application/json": domain.Row{"schema": ref("ScriptRevisionSnapshot")}}}
}
