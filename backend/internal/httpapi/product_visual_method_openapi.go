package httpapi

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerProductVisualMethodsOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{
		"ProductVisualSourceSelectionV1": domain.ProductVisualSourceSelectionV1{}, "FrozenProductVisualSourceV1": domain.FrozenProductVisualSourceV1{}, "ProductVisualInputV1": domain.ProductVisualInputV1{}, "ProductVisualPlanV1": domain.ProductVisualPlanV1{}, "ProductVisualActionV1": domain.ProductVisualActionV1{},
		"ProductVisualInvocationRequestV1": harness.ProductVisualInvocationRequestV1{}, "ProductVisualInvocationPreviewV1": harness.ProductVisualInvocationPreviewV1{}, "CreateProductVisualInvocationV1": harness.CreateProductVisualInvocationV1{}, "ProductVisualInvocationReceiptV1": harness.ProductVisualInvocationReceiptV1{},
		"ProductVisualMethodViewV1": harness.ProductVisualMethodViewV1{}, "ProductVisualHistoryV1": harness.ProductVisualHistoryV1{},
		"ProductVisualReadinessV1": harness.ProductVisualReadinessV1{}, "ProductVisualRendererReadinessV1": harness.ProductVisualRendererReadinessV1{}, "ProductVisualDesignTemplateV1": harness.ProductVisualDesignTemplateV1{}, "ProductVisualRequiredCheckV1": domain.ProductVisualRequiredCheckV1{},
		"ProductVisualBackgroundRequestV1": harness.ProductVisualBackgroundRequestV1{}, "ProductVisualBackgroundPreviewV1": harness.ProductVisualBackgroundPreviewV1{}, "CreateProductVisualBackgroundV1": harness.CreateProductVisualBackgroundV1{}, "ProductVisualBackgroundReceiptV1": harness.ProductVisualBackgroundReceiptV1{}, "ProductVisualBackgroundActionV1": domain.ProductVisualBackgroundActionV1{}, "ProductVisualBackgroundActionReceiptV1": data.ProductVisualBackgroundActionReceiptV1{},
		"ProductVisualDesignRequestV1": domain.ProductVisualDesignRequestV1{}, "ProductVisualDesignPlanV1": domain.ProductVisualDesignPlanV1{}, "ExecuteProductVisualDesignV1": data.ExecuteProductVisualDesignV1{}, "ProductVisualDesignReceiptV1": data.ProductVisualDesignReceiptV1{},
		"ProductVisualMethodRenderRequestV1": harness.ProductVisualMethodRenderRequestV1{}, "ProductVisualMethodRenderPreviewV1": harness.ProductVisualMethodRenderPreviewV1{}, "CreateProductVisualMethodRenderV1": harness.CreateProductVisualMethodRenderV1{}, "ProductVisualMethodRenderReceiptV1": harness.ProductVisualMethodRenderReceiptV1{}, "ProductVisualOutputPinV1": domain.ProductVisualOutputPinV1{},
		"ProductVisualReviewRequestV1": domain.ProductVisualReviewRequestV1{}, "ProductVisualReviewReceiptV1": data.ProductVisualReviewReceiptV1{}, "ProductVisualPackageRequestV1": domain.ProductVisualPackageRequestV1{}, "ProductVisualPackagePreviewV1": domain.ProductVisualPackagePreviewV1{}, "ProductVisualPackageHTTPV1": ProductVisualPackageHTTPV1{}, "ProductVisualPackageReceiptV1": data.ProductVisualPackageReceiptV1{},
		"ProductVisualCandidateV1": domain.ProductVisualCandidateV1{}, "ProductVisualReviewV1": domain.ProductVisualReviewV1{}, "ProductVisualPackageManifestV1": domain.ProductVisualPackageManifestV1{},
		"ProductVisualControlV1": harness.ProductVisualControlV1{}, "ProductVisualControlReceiptV1": harness.ProductVisualControlReceiptV1{},
	} {
		schemas[name] = characterTypeSchema(reflect.TypeOf(value))
	}
	// The same closed design union is used in requests, previews and receipts.
	// A receipt's request may be null; a supplied create/update properties value may not.
	for name, value := range schemas {
		if len(name) >= 13 && name[:13] == "ProductVisual" || name == "ExecuteProductVisualDesignV1" || name == "CreateProductVisualInvocationV1" || name == "CreateProductVisualBackgroundV1" || name == "CreateProductVisualMethodRenderV1" {
			raw, _ := json.Marshal(value)
			var shape any
			_ = json.Unmarshal(raw, &shape)
			schemas[name] = productVisualSchemaUnions(shape)
		}
	}
	setEnum := func(schema, field string, values ...string) {
		v := schemas[schema].(map[string]any)
		p := v["properties"].(map[string]any)
		p[field] = domain.Row{"type": "string", "enum": values}
	}
	for _, name := range []string{"ProductVisualInvocationReceiptV1", "ProductVisualBackgroundReceiptV1", "ProductVisualBackgroundActionReceiptV1", "ProductVisualMethodRenderReceiptV1", "ProductVisualReviewReceiptV1", "ProductVisualControlReceiptV1"} {
		setEnum(name, "state", "accepted", "rejected", "not_found")
	}
	for _, name := range []string{"ProductVisualDesignReceiptV1", "ProductVisualPackageReceiptV1"} {
		setEnum(name, "state", "received", "applied", "rejected", "not_found")
	}
	setEnum("ProductVisualControlV1", "kind", "pause", "resume", "cancel")
	setEnum("ProductVisualBackgroundActionV1", "kind", "background.select", "background.reject")
	put := func(path, method string, op domain.Row) {
		entry, _ := paths[path].(domain.Row)
		if entry == nil {
			entry = domain.Row{}
		}
		entry[method] = op
		paths[path] = entry
	}
	response := func(name string) domain.Row {
		return domain.Row{"description": "Exact current projection or immutable original operation receipt", "content": domain.Row{"application/json": domain.Row{"schema": ref(name)}}}
	}
	responses := func(name string) domain.Row {
		return domain.Row{"200": response(name), "400": domain.Row{"description": "Invalid strict request"}, "403": domain.Row{"description": "Current access denied"}, "404": domain.Row{"description": "Requested scope or method is not visible"}, "409": domain.Row{"description": "Conflict; retain original request and receipt"}, "503": domain.Row{"description": "Temporary dependency failure; outcome remains unknown, query original ID"}}
	}
	post := func(path, input, output, summary string) {
		put(path, "post", domain.Row{"summary": summary, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(input)}}}, "responses": responses(output)})
	}
	get := func(path, output, summary string) {
		put(path, "get", domain.Row{"summary": summary, "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": domain.Row{"type": "string", "format": "uuid"}}}, "responses": responses(output)})
	}
	base := "/projects/{projectID}/product-visual-methods"
	get(base+"/readiness", "ProductVisualReadinessV1", "Read fixed local renderer readiness with current viewer access; no install, profile creation, render or provider request; readiness does not grant execution")
	post(base+"/source-preview", "ProductVisualSourceSelectionV1", "FrozenProductVisualSourceV1", "Logical read for current project viewers: verify actual originals and confirmed facts without requiring a renderer or sending a provider request")
	post(base+"/preview", "ProductVisualInvocationRequestV1", "ProductVisualInvocationPreviewV1", "Preview fixed source, installed method, explicit budget and deterministic renderer dependencies")
	post(base+"/invocations", "CreateProductVisualInvocationV1", "ProductVisualInvocationReceiptV1", "Admit one original Production method; same complete canonical request and ID are idempotent")
	get(base+"/invocations", "ProductVisualHistoryV1", "Read this actor's scoped history; stable cursor pagination without creation or recovery writes")
	list := paths[base+"/invocations"].(domain.Row)["get"].(domain.Row)
	list["parameters"] = append(list["parameters"].([]domain.Row), domain.Row{"name": "cursor", "in": "query", "schema": domain.Row{"type": "string", "format": "uuid"}}, domain.Row{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50, "default": 20}})
	inv := base + "/invocations/{invocationID}"
	get(inv, "ProductVisualMethodViewV1", "Current source validity and original objects; never infer successful adoption or replace historical receipts")
	get(inv+"/admission", "ProductVisualInvocationReceiptV1", "Read original admission; typed not_found only describes the visible snapshot")
	for _, route := range [][4]string{
		{"background-preview", "ProductVisualBackgroundRequestV1", "ProductVisualBackgroundPreviewV1", "Read exact visual-only background prompt and original budget; no generation"},
		{"backgrounds", "CreateProductVisualBackgroundV1", "ProductVisualBackgroundReceiptV1", "Register one original background Run; product pixels and authored copy are never sent"},
		{"background-decisions", "ProductVisualBackgroundActionV1", "ProductVisualBackgroundActionReceiptV1", "Explicitly select or reject one actual background candidate; preserve history"},
		{"design-preview", "ProductVisualDesignRequestV1", "ProductVisualDesignPlanV1", "Rollback-only original design command preview with complete changes"},
		{"designs", "ExecuteProductVisualDesignV1", "ProductVisualDesignReceiptV1", "Apply the original design command and retain full semantic receipt; lease proofs are renewable"},
		{"render-preview", "ProductVisualMethodRenderRequestV1", "ProductVisualMethodRenderPreviewV1", "Preview the exact saved design and fixed local Canvas output"},
		{"renders", "CreateProductVisualMethodRenderV1", "ProductVisualMethodRenderReceiptV1", "Admit original local Production Activity with frozen persistent source binding"},
		{"reviews", "ProductVisualReviewRequestV1", "ProductVisualReviewReceiptV1", "Record explicit per-output human QC and close the original local task; no machine quality claim"},
		{"package-preview", "ProductVisualPackageRequestV1", "ProductVisualPackagePreviewV1", "Build and hash actual PNG/source ZIP package without registering an asset"},
		{"packages", "ProductVisualPackageHTTPV1", "ProductVisualPackageReceiptV1", "Recheck current originals and complete package bytes under the original asset.import command"},
		{"controls", "ProductVisualControlV1", "ProductVisualControlReceiptV1", "Record pause/resume/cancel on original runs and local tasks; unknown external outcomes never resume or disappear"},
	} {
		post(inv+"/"+route[0], route[1], route[2], route[3])
	}
	for _, route := range [][2]string{{"backgrounds", "ProductVisualBackgroundReceiptV1"}, {"background-decisions", "ProductVisualBackgroundActionReceiptV1"}, {"designs", "ProductVisualDesignReceiptV1"}, {"renders", "ProductVisualMethodRenderReceiptV1"}, {"reviews", "ProductVisualReviewReceiptV1"}, {"packages", "ProductVisualPackageReceiptV1"}, {"controls", "ProductVisualControlReceiptV1"}} {
		get(inv+"/"+route[0]+"/{messageID}", route[1], "Read original complete canonical receipt with current access; never re-POST, apply, dispatch or infer success")
	}
	get(inv+"/outputs/{renderID}", "ProductVisualOutputPinV1", "Read retained actual PNG identity; current review eligibility is separately checked")
	put(inv+"/package-files/{packageID}", "get", domain.Row{"summary": "Download actual registered ZIP after permission, SHA256 and byte-length verification", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": domain.Row{"type": "string", "format": "uuid"}}}, "responses": domain.Row{"200": domain.Row{"description": "Exact registered archive bytes", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}, "403": domain.Row{"description": "Current access denied"}, "404": domain.Row{"description": "Package not visible"}, "409": domain.Row{"description": "Actual bytes no longer match"}, "503": domain.Row{"description": "Temporary read failure"}}})
}

func productVisualSchemaUnions(value any) any {
	switch v := value.(type) {
	case []any:
		for i, item := range v {
			v[i] = productVisualSchemaUnions(item)
		}
	case map[string]any:
		if props, ok := v["properties"].(map[string]any); ok && props["expectedDesignRevision"] != nil && props["outputSize"] != nil && props["originalCommandId"] != nil && props["properties"] != nil && props["action"] != nil {
			choices := []any{}
			for _, kind := range []string{"design.create", "design.update", "design.undo"} {
				p := map[string]any{}
				for _, key := range []string{"action", "outputSize", "reason"} {
					p[key] = props[key]
				}
				p["kind"] = domain.Row{"type": "string", "const": kind}
				p["expectedDesignRevision"] = domain.Row{"type": "integer", "minimum": 1}
				required := []string{"action", "kind", "outputSize", "expectedDesignRevision", "reason"}
				if kind == "design.undo" {
					p["originalCommandId"] = props["originalCommandId"]
					required = append(required, "originalCommandId")
				} else {
					// The reflected pointer uses anyOf(object,null); strict input forbids null.
					nullable := props["properties"].(map[string]any)
					for _, key := range []string{"anyOf", "oneOf"} {
						if choices, ok := nullable[key].([]any); ok {
							for _, choice := range choices {
								if object, ok := choice.(map[string]any); ok && object["type"] == "object" {
									p["properties"] = object
								}
							}
						}
					}
					if p["properties"] == nil {
						p["properties"] = nullable
					}
					required = append(required, "properties")
					if kind == "design.create" {
						p["expectedDesignRevision"] = domain.Row{"type": "integer", "const": 0}
					}
				}
				choices = append(choices, domain.Row{"type": "object", "properties": p, "required": required, "additionalProperties": false})
			}
			return map[string]any{"oneOf": choices}
		}
		for k, item := range v {
			v[k] = productVisualSchemaUnions(item)
		}
	}
	return value
}
