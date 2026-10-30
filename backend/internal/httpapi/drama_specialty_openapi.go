package httpapi

import "orafo/internal/domain"

// Independent exact specialties share the original prepare/admit/Run receipts,
// never a name-prefix permission or a generic role's output contract.
func registerDramaSpecialtyOpenAPI(paths, schemas domain.Row) {
	ids := func(min, max int) domain.Row {
		return domain.Row{"type": "array", "items": UUIDSchema(), "minItems": min, "maxItems": max, "uniqueItems": true}
	}
	tasks := rwfEnum("canon.knowledge.audit", "canon.change_impact", "delivery.spec.compile", "delivery.reopen.review", "evaluation.case.design", "evaluation.version.compare")
	schemas["SpecialtyProfileRef"] = obj(domain.Row{"kind": rwfEnum("specialty_profile"), "id": rwfEnum("continuity/canon_epistemic", "edit_delivery/delivery_technical", "final_qc/capability_evaluation"), "revision": domain.Row{"type": "integer", "const": 1}, "digest": rwfHash()}, "kind", "id", "revision", "digest")
	schemas["DramaSpecialtyStoryPoint"] = obj(domain.Row{"blockId": UUIDSchema(), "order": rwfInt(0, 1000000)}, "blockId", "order")
	schemas["DramaSpecialtyCanonSelection"] = obj(domain.Row{"storyPoint": ref("DramaSpecialtyStoryPoint"), "factIds": ids(0, 200), "proposedChange": rwfNonblank(2000)}, "storyPoint", "factIds")
	schemas["DramaSpecialtyDeliverySelection"] = obj(domain.Row{"deliveryRevisionId": UUIDSchema(), "reopenedProjectId": UUIDSchema()}, "deliveryRevisionId")
	schemas["DramaSpecialtyEvaluationSelection"] = obj(domain.Row{"evaluationIds": ids(1, 16), "deidentifiedConfirmed": domain.Row{"type": "boolean", "const": true}}, "evaluationIds", "deidentifiedConfirmed")
	schemas["DramaSpecialtySelection"] = obj(domain.Row{"profileRef": ref("SpecialtyProfileRef"), "canon": ref("DramaSpecialtyCanonSelection"), "delivery": ref("DramaSpecialtyDeliverySelection"), "evaluation": ref("DramaSpecialtyEvaluationSelection")}, "profileRef")
	if row, ok := schemas["DramaProductionPrepareRequest"].(domain.Row); ok {
		row["properties"].(domain.Row)["specialtySelection"] = nullable(ref("DramaSpecialtySelection"))
	}
	if row, ok := schemas["DramaPreparePolicy"].(domain.Row); ok {
		row["properties"].(domain.Row)["specialtyProfileRef"] = ref("SpecialtyProfileRef")
	}
	if methods, ok := paths["/runtime/drama-agents/v1/prepare-policy"].(domain.Row); ok {
		if op, ok := methods["get"].(domain.Row); ok {
			params, _ := op["parameters"].([]domain.Row)
			op["parameters"] = append(params, domain.Row{"name": "specialtySelection", "in": "query", "required": false, "schema": domain.Row{"type": "string", "minLength": 2, "maxLength": 65536}, "description": "JSON of the exact selected SpecialtyProfileRef and typed actual source; mutually exclusive with teamRecipeSelection. Required for the six independent specialty tasks, never inferred for a generic role."})
		}
	}
	schemas["DramaSpecialtyBlockChoice"] = obj(domain.Row{"blockId": UUIDSchema(), "label": domain.Row{"type": "string", "maxLength": 48}}, "blockId", "label")
	schemas["DramaSpecialtyFactChoice"] = obj(domain.Row{"id": UUIDSchema(), "claim": rwfNonblank(2000)}, "id", "claim")
	schemas["DramaSpecialtyCanonChoices"] = obj(domain.Row{"blocks": arr(ref("DramaSpecialtyBlockChoice")), "facts": arr(ref("DramaSpecialtyFactChoice"))}, "blocks", "facts")
	schemas["DramaSpecialtyDeliveryChoice"] = obj(domain.Row{"id": UUIDSchema(), "ordinal": rwfInt(1, 9007199254740991)}, "id", "ordinal")
	schemas["DramaSpecialtyReopenChoice"] = obj(domain.Row{"projectId": UUIDSchema(), "name": rwfNonblank(2000), "importRecordId": UUIDSchema(), "sourceRevision": rwfInt(1, 9007199254740991)}, "projectId", "name", "importRecordId", "sourceRevision")
	schemas["DramaSpecialtyDeliveryChoices"] = obj(domain.Row{"revisions": arr(ref("DramaSpecialtyDeliveryChoice")), "reopenedProjects": arr(ref("DramaSpecialtyReopenChoice"))}, "revisions", "reopenedProjects")
	schemas["DramaSpecialtyEvaluationChoice"] = obj(domain.Row{"evaluationId": UUIDSchema(), "taskId": UUIDSchema(), "generation": rwfInt(1, 9007199254740991), "runId": UUIDSchema(), "taskType": rwfNonblank(128), "definitionRef": obj(domain.Row{"kind": rwfEnum("definition"), "id": rwfNonblank(80), "revision": rwfInt(1, 9007199254740991), "digest": rwfHash()}, "kind", "id", "revision", "digest"), "sourceDigest": rwfHash(), "score": rwfInt(0, 5), "verdict": rwfEnum("pass", "needs_revision", "reject")}, "evaluationId", "taskId", "generation", "runId", "taskType", "definitionRef", "sourceDigest", "score", "verdict")
	schemas["DramaSpecialtyEvaluationChoices"] = obj(domain.Row{"items": arr(ref("DramaSpecialtyEvaluationChoice"))}, "items")
	schemas["DramaSpecialtySources"] = obj(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema(), "targetObjectId": UUIDSchema(), "taskType": tasks, "profileRef": ref("SpecialtyProfileRef"), "sourceKind": rwfEnum("canon.v1", "delivery.v1", "evaluation.v1"), "available": domain.Row{"type": "boolean"}, "blockingCodes": arr(domain.Row{"type": "string"}), "coverage": obj(domain.Row{"complete": domain.Row{"type": "boolean"}, "limit": rwfInt(1, 20000), "returned": rwfInt(0, 20000)}, "complete", "limit", "returned"), "canon": ref("DramaSpecialtyCanonChoices"), "delivery": ref("DramaSpecialtyDeliveryChoices"), "evaluation": ref("DramaSpecialtyEvaluationChoices")}, "projectId", "branchId", "targetObjectId", "taskType", "profileRef", "sourceKind", "available", "blockingCodes", "coverage")
	params := []domain.Row{}
	for _, name := range []string{"projectId", "branchId", "targetObjectId", "taskType"} {
		schema := UUIDSchema()
		if name == "taskType" {
			schema = tasks
		}
		params = append(params, domain.Row{"name": name, "in": "query", "required": true, "schema": schema})
	}
	paths["/runtime/drama-agents/v1/specialty-sources"] = domain.Row{"get": domain.Row{
		"summary": "Read exact developer-authorized original specialty source choices; no Run, model call or source substitution",
		"parameters": params,
		"security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"responses": domain.Row{"200": domain.Row{"description": "Actual scoped choices and precise missing-source boundaries; original author ratings are not an experiment or causal quality proof", "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaSpecialtySources")}}}},
	}}
}
