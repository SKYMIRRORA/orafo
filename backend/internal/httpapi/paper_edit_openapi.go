package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func paperEditCommandPayloadSchemas() map[string]domain.Row {
	return map[string]domain.Row{
		"paperEdit.save":  obj(domain.Row{"id": UUIDSchema(), "transcriptId": UUIDSchema(), "specification": briefTypeSchema(reflect.TypeOf(domain.PaperEditSpec{})), "rebase": boolSchema()}, "id", "transcriptId", "specification"),
		"paperEdit.apply": obj(domain.Row{"id": UUIDSchema(), "previewDigest": StringSchema(), "acknowledgedDiagnosticIds": arr(StringSchema())}, "id", "previewDigest", "acknowledgedDiagnosticIds"),
	}
}
func registerPaperEditOpenAPI(paths, schemas domain.Row) {
	schemas["PaperEditSpec"] = briefTypeSchema(reflect.TypeOf(domain.PaperEditSpec{}))
	schemas["PaperEditPlan"] = briefTypeSchema(reflect.TypeOf(domain.PaperEditPlan{}))
	paths["/projects/{projectID}/paper-edits"] = domain.Row{"get": domain.Row{"summary": "Read scoped durable paper-edit proposals; original transcript and assets preserved", "responses": domain.Row{"200": domain.Row{"description": "Proposal revisions and applied usage provenance"}}}}
	paths["/projects/{projectID}/paper-edits/{proposalID}/preview"] = domain.Row{"post": domain.Row{"summary": "Deterministic rough-cut proposal preview with source, project and proposal revision digest; no model/render request", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"branchId": UUIDSchema()}, "branchId")}}}, "responses": domain.Row{"200": domain.Row{"description": "Exact source and timeline ranges, cut diagnostics and expected revisions"}}}}
}
