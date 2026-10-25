package httpapi

import "orafo/internal/domain"

func registerNovelSourcePreviewOpenAPI(paths, schemas domain.Row) {
	integer := func(max int) domain.Row { return domain.Row{"type": "integer", "minimum": 0, "maximum": max} }
	hash := domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$", "minLength": 64, "maxLength": 64}
	schemas["NovelDocxParagraphOriginV1"] = obj(domain.Row{"ordinal": domain.Row{"type": "integer", "minimum": 1, "maximum": 100000}, "start": integer(1000000), "end": integer(1000000)}, "ordinal", "start", "end")
	schemas["NovelDocxImportOriginV1"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1}, "format": domain.Row{"type": "string", "const": "docx_main_text"},
		"originalName": domain.Row{"type": "string", "minLength": 1, "maxLength": 200, "description": "Leaf DOCX filename; no paths or control characters"}, "originalByteLength": domain.Row{"type": "integer", "minimum": 1, "maximum": 8388608},
		"binarySHA256": hash, "textSHA256": hash, "extractorVersion": domain.Row{"type": "string", "const": "docx-main-text-v1"}, "part": domain.Row{"type": "string", "const": "word/document.xml"},
		"paragraphs": domain.Row{"type": "array", "minItems": 1, "maxItems": 100000, "items": ref("NovelDocxParagraphOriginV1"), "description": "Zero-based Unicode scalar ranges in extracted raw text. Main-story paragraphs joined by exactly two LF characters; includes empty paragraphs."}, "originalStored": domain.Row{"type": "boolean", "const": false},
	}, "schemaVersion", "format", "originalName", "originalByteLength", "binarySHA256", "textSHA256", "extractorVersion", "part", "paragraphs", "originalStored")
	schemas["NovelSourcePreviewScopeV1"] = obj(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema(), "scriptId": UUIDSchema()}, "projectId", "branchId", "scriptId")
	schemas["NovelSourcePreviewV1"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "scope": ref("NovelSourcePreviewScopeV1"), "text": domain.Row{"type": "string", "minLength": 1, "maxLength": 1000000}, "origin": ref("NovelDocxImportOriginV1")}, "schemaVersion", "scope", "text", "origin")
	content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
	paths["/projects/{projectID}/novel-source-preview"] = domain.Row{
		"parameters": []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "scriptId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "X-CSRF-Token", "in": "header", "required": true, "schema": domain.Row{"type": "string"}}},
		"post": domain.Row{"summary": "Preview deterministic DOCX main-story paragraphs without persistence or model calls", "description": "Cookie/CSRF only. Current writable project, branch and script/text entity are checked before and after parsing and the original session is rechecked. One multipart file up to 8 MiB plus 64 KiB framing; 3 second cancellation budget, two concurrent parses per process, one per actor/workspace per 2 seconds. ZIP expanded total 32 MiB, member 16 MiB, 256 entries. Reject tables, revisions, text boxes, notes, fields and unsupported visible structures; no silent text loss. Only extracted text plus binary/text SHA256 and scalar provenance may later be explicitly saved in the original NovelSource manifest. Original Word bytes are not stored. No Asset, command, Run, charge, automatic save or analysis; normal authentication session renewal remains possible.", "security": []domain.Row{{"sessionCookie": []string{}}},
			"requestBody": domain.Row{"required": true, "content": domain.Row{"multipart/form-data": domain.Row{"schema": obj(domain.Row{"file": domain.Row{"type": "string", "format": "binary", "maxLength": 8388608}}, "file")}}},
			"responses":   domain.Row{"200": domain.Row{"description": "Stateless extracted text and origin, private no-store", "content": content("NovelSourcePreviewV1")}, "400": domain.Row{"description": "Unsupported or malformed DOCX/ZIP/XML/scope/multipart or structural limit", "content": content("Error")}, "401": domain.Row{"description": "Current cookie required", "content": content("Error")}, "403": domain.Row{"description": "CSRF, bearer or current edit permission denied", "content": content("Error")}, "404": domain.Row{"description": "Current project/branch/script unavailable", "content": content("Error")}, "413": domain.Row{"description": "Input byte limit", "content": content("Error")}, "429": domain.Row{"description": "Bounded per-process parse throttle", "content": content("Error")}, "503": domain.Row{"description": "Cancelled or timed out; original draft unchanged", "content": content("Error")}, "default": domain.Row{"description": "Structured failure; no partial preview", "content": content("Error")}},
		},
	}
}
