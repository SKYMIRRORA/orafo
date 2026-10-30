package httpapi

import "orafo/internal/domain"

func registerKnowledgeRetrieveOpenAPI(paths, schemas domain.Row) {
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	schemas["KnowledgeRetrieveRequest"] = obj(domain.Row{
		"query":   text(200),
		"purpose": domain.Row{"type": "string", "enum": []string{"model_input"}, "description": "Batch1 only model_input. Denied/unknown never fake-sends body."},
		"limit":   domain.Row{"type": "integer", "minimum": 1, "maximum": 20},
	}, "query")
	schemas["KnowledgeRetrieveRequest"].(domain.Row)["description"] = "Permission-filtered retrieve against curated workspace corpus chunks. Engine is local_keyword_standin until a durable vector index and key exist. Reuses KnowledgeReference from drama knowledge OpenAPI."
	schemas["KnowledgeRetrieveHit"] = obj(domain.Row{
		"chunkId": text(200), "field": text(40), "text": text(4000), "score": domain.Row{"type": "integer", "minimum": 1},
		"reference": ref("KnowledgeReference"),
	}, "chunkId", "field", "text", "score", "reference")
	schemas["KnowledgeRetrieveResponse"] = obj(domain.Row{
		"status":                 domain.Row{"type": "string", "enum": []string{"ok", "no_hit"}},
		"engine":                 domain.Row{"type": "string", "const": "local_keyword_standin"},
		"query":                  text(200),
		"purpose":                domain.Row{"type": "string", "const": "model_input"},
		"hits":                   domain.Row{"type": "array", "items": ref("KnowledgeRetrieveHit"), "maxItems": 20},
		"matchedDocuments":       domain.Row{"type": "integer", "minimum": 0},
		"deniedOrUnknownMatched": domain.Row{"type": "integer", "minimum": 0},
	}, "status", "engine", "query", "purpose", "hits", "matchedDocuments", "deniedOrUnknownMatched")
	schemas["KnowledgeRetrieveResponse"].(domain.Row)["description"] = "Successful keyword retrieve. no_hit returns empty hits. knowledge_permission_unavailable is an error response when matches exist but none have current model_input permission; body is never included."
	responses := domain.Row{
		"200":     domain.Row{"description": "Retrieve result; Cache-Control: private, no-store.", "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeRetrieveResponse")}}},
		"default": domain.Row{"description": "invalid_argument, forbidden, knowledge_permission_unavailable, or unavailable store", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
	}
	for _, status := range []string{"400", "401", "403", "503"} {
		responses[status] = domain.Row{"description": "Structured error; denied/unknown never upgrades to allowed body.", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}
	}
	op := domain.Row{
		"summary":                       "Permission-filtered knowledge retrieve (Batch1 keyword stand-in)",
		"description":                   "Query curated verified corpus; index/search only chunks with current explicit model_input permission. No cloud vector claim, no model dispatch, no payment/G-04/GPU. Empty query -> invalid_argument. No lexical hits -> 200 status=no_hit. Lexical hits without permission -> knowledge_permission_unavailable and empty hits.",
		"requestBody":                   domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeRetrieveRequest")}}},
		"responses":                     responses,
		"security":                      []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"x-orafo-request-body-max-bytes": 64 << 10,
	}
	paths["/knowledge/retrieve"] = domain.Row{"post": op}
}