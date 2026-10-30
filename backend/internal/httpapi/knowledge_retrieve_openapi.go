package httpapi

import "orafo/internal/domain"

func registerKnowledgeRetrieveOpenAPI(paths, schemas domain.Row) {
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	schemas["KnowledgeRetrieveRequest"] = obj(domain.Row{
		"query":   text(200),
		"purpose": domain.Row{"type": "string", "enum": []string{"model_input"}, "description": "Only model_input until per-axis grants exist. Denied/unknown never fake-sends body."},
		"limit":   domain.Row{"type": "integer", "minimum": 1, "maximum": 20},
	}, "query")
	schemas["KnowledgeRetrieveRequest"].(domain.Row)["description"] = "Permission-filtered retrieve against durable PG keyword/tsvector chunks (engine local_keyword_standin — not vector RAG). Reuses KnowledgeReference from drama knowledge OpenAPI."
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
	schemas["KnowledgeRetrieveResponse"].(domain.Row)["description"] = "Successful keyword retrieve. no_hit returns empty hits (HTTP 200). knowledge_permission_unavailable is HTTP 403 when matches exist but none have current model_input permission; body is never included."
	responses := domain.Row{
		"200": domain.Row{"description": "Retrieve result; Cache-Control: private, no-store.", "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeRetrieveResponse")}}},
		"400": domain.Row{"description": "invalid_argument (empty/bad query, unsupported purpose, bad limit)", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"401": domain.Row{"description": "Unauthenticated", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"403": domain.Row{"description": "forbidden or knowledge_permission_unavailable (lexical matches without current model_input; hits empty; never fake-send)", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"503": domain.Row{"description": "Store/dependency unavailable", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
	}
	op := domain.Row{
		"summary":                        "Permission-filtered knowledge retrieve (durable PG keyword/tsvector stand-in)",
		"description":                    "Query curated verified corpus via durable knowledge_retrieve_chunks (keyword + tsvector simple). engine=local_keyword_standin — never claim vector RAG. Only chunks with current explicit model_input are indexed. Empty query -> 400 invalid_argument. No lexical hits -> 200 status=no_hit. Lexical hits without permission -> 403 knowledge_permission_unavailable.",
		"requestBody":                    domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeRetrieveRequest")}}},
		"responses":                      responses,
		"security":                       []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"x-orafo-request-body-max-bytes": 64 << 10,
	}
	paths["/knowledge/retrieve"] = domain.Row{"post": op}
}