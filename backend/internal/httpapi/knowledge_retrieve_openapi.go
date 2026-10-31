package httpapi

import "orafo/internal/domain"

// knowledgeTrackAErrorCodeTable documents Track A knowledge Error.code → HTTP status
// as mapped by fail()/server.go. Only codes knowledge handlers actually emit.

func knowledgeTrackARetrieveOutcomesTable() []domain.Row {
	row := func(outcome, httpStatus, when string) domain.Row {
		return domain.Row{"outcome": outcome, "http": httpStatus, "when": when}
	}
	return []domain.Row{
		row("ok", "200", "At least one hit from verified+unexpired corpus with current model_input and successful chunk index"),
		row("no_hit", "200", "Empty corpus, no lexical match, or only archived/expired/candidate docs (excluded from live corpus) — hits empty; NOT an error"),
		row("invalid_argument", "400", "Empty/whitespace query, unsupported purpose (!=model_input), limit outside 1..20"),
		row("knowledge_unavailable", "400", "Lexical matches with model_input failed chunk/index build; hits empty; never fake no_hit"),
		row("knowledge_permission_unavailable", "403", "Lexical matches exist but none have current model_input; hits empty; never fake-send body"),
		row("unauthenticated", "401", "Missing/invalid session or bearer"),
		row("forbidden", "403", "Authenticated but principal cannot access workspace knowledge"),
	}
}

func knowledgeTrackAErrorCodeTable() []domain.Row {
	row := func(code string, httpStatus int, when string) domain.Row {
		return domain.Row{"code": code, "http": httpStatus, "when": when}
	}
	return []domain.Row{
		row("knowledge_permission_unavailable", 403, "POST /knowledge/retrieve: lexical matches exist but none have current model_input; hits empty; never fake-send body"),
		row("knowledge_unavailable", 400, "POST /knowledge/retrieve: allowed matches failed chunk/index build; no fake hits. Also POST /knowledge/memes/{id}/model-input/commands grant when BuildKnowledgeRetrieveChunks fails (e.g. empty searchable body) — never fake-succeed ingest"),
		row("not_implemented", 404, "DELETE /knowledge/memes/{id} hard delete; POST /knowledge/upload dedicated upload — never fake success"),
		row("invalid_argument", 400, "Malformed/empty retrieve query, unsupported purpose, bad limit, bad meme JSON/fields/status filter"),
		row("forbidden", 403, "Invalid principal or insufficient membership/editor role for knowledge mutations"),
		row("not_found", 404, "GET/PATCH meme id missing in workspace"),
		row("revision_conflict", 409, "Meme/import/model-input CAS conflict or refresh lease takeover"),
		row("unauthenticated", 401, "Missing/invalid session or bearer (middleware)"),
	}
}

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
		"status": domain.Row{"type": "string", "enum": []string{"ok", "no_hit"}},
		"engine": domain.Row{"type": "string", "const": "local_keyword_standin"},
		"matchStrategy": domain.Row{
			"type": "string", "const": "strpos_and_tsvector_simple",
			"description": "Additive honesty field for rag-2. Meaning: all query terms must appear as substrings in lowercased chunk search_text (SQL strpos AND). Ranking uses ts_rank on to_tsvector('simple', search_text) only as scaffolding. CJK: Chinese text matches via substring strpos — there is NO Chinese tokenizer, segmenter, or zh FTS config. Never label this as vector RAG or as a real CJK search engine.",
		},
		"query":                  text(200),
		"purpose":                domain.Row{"type": "string", "const": "model_input"},
		"hits":                   domain.Row{"type": "array", "items": ref("KnowledgeRetrieveHit"), "maxItems": 20},
		"matchedDocuments":       domain.Row{"type": "integer", "minimum": 0, "description": "Count of corpus docs whose searchable blob contains all query terms (before permission/index gates)."},
		"deniedOrUnknownMatched": domain.Row{"type": "integer", "minimum": 0, "description": "Subset of matchedDocuments lacking current model_input (knowledge_permission_unavailable). Bodies never included."},
		"indexFailedMatched": domain.Row{
			"type": "integer", "minimum": 0,
			"description": "Additive honesty field for rag-2. Count of lexical matches that currently have model_input but failed chunk/index build (typical code knowledge_unavailable, e.g. empty searchable body). When hits are empty and this is >0 with deniedOrUnknownMatched=0, API returns knowledge_unavailable (HTTP 400) — never fake no_hit or invent hits.",
		},
	}, "status", "engine", "matchStrategy", "query", "purpose", "hits", "matchedDocuments", "deniedOrUnknownMatched", "indexFailedMatched")
	schemas["KnowledgeRetrieveResponse"].(domain.Row)["description"] = "Successful keyword retrieve. no_hit returns empty hits (HTTP 200) including empty corpus. knowledge_permission_unavailable is HTTP 403 when matches exist but none have current model_input; knowledge_unavailable (HTTP 400) when allowed matches failed chunk/index build. Hits never invented; body never fake-sent."
	responses := domain.Row{
		"200":     domain.Row{"description": "Retrieve result; Cache-Control: private, no-store.", "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeRetrieveResponse")}}},
		"400":     domain.Row{"description": "Error.code invalid_argument (HTTP 400) or knowledge_unavailable (HTTP 400). See x-orafo-knowledge-error-codes.", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"401":     domain.Row{"description": "Unauthenticated", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"403":     domain.Row{"description": "Error.code forbidden (HTTP 403) or knowledge_permission_unavailable (HTTP 403). See x-orafo-knowledge-error-codes.", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"503":     domain.Row{"description": "Store/dependency unavailable (including index sync failure — never fake hits)", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		"default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
	}
	op := domain.Row{
		"summary":                             "Permission-filtered knowledge retrieve (durable PG keyword/tsvector stand-in)",
		"description":                         "Query curated verified corpus via durable knowledge_retrieve_chunks. engine=local_keyword_standin — never claim vector RAG. matchStrategy=strpos_and_tsvector_simple: CJK uses strpos substring match; tsvector('simple') is ranking scaffolding only (not a Chinese tokenizer/segmenter). Only chunks with current explicit model_input are indexed. Empty corpus/query-no-match/archived-or-expired-only -> 200 status=no_hit (archived never live-indexed). Lexical hits without permission -> 403 knowledge_permission_unavailable. Allowed-but-unindexable -> 400 knowledge_unavailable. Empty query -> 400 invalid_argument.",
		"requestBody":                         domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeRetrieveRequest")}}},
		"responses":                           responses,
		"security":                            []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"x-orafo-request-body-max-bytes":      64 << 10,
		"x-orafo-knowledge-error-codes":       knowledgeTrackAErrorCodeTable(),
		"x-orafo-knowledge-retrieve-outcomes": knowledgeTrackARetrieveOutcomesTable(),
	}
	paths["/knowledge/retrieve"] = domain.Row{"post": op}
}
