package httpapi

import (
	"reflect"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func creativeToolRequestSchema() domain.Row {
	s := briefTypeSchema(reflect.TypeOf(domain.CreativeToolRequest{}))
	p := s["properties"].(domain.Row)
	p["operationId"] = UUIDSchema()
	p["profile"] = domain.Row{"type": "string", "enum": []string{"ai-animation", "script-to-animation", "image-to-anime", "chibi-maker", "ugc-video", "ai-ads", "ai-film-maker", "ai-influencer"}}
	for key, max := range map[string]int{"title": 100, "prompt": 2000, "script": 20000, "subject": 2000, "product": 2000, "audience": 1000, "sellingPoints": 2000, "callToAction": 1000, "style": 200} {
		p[key] = domain.Row{"type": "string", "maxLength": max}
	}
	for _, key := range []string{"referenceAssetId", "sourceProjectId", "sourceBranchId", "sourceEntityId"} {
		p[key] = UUIDSchema()
	}
	p["ratio"] = domain.Row{"type": "string", "enum": []string{"16:9", "9:16", "1:1", "4:3", "3:4"}}
	p["durationSeconds"] = domain.Row{"type": "integer", "enum": []int{0, 30, 60, 90}}
	s["additionalProperties"] = false
	s["description"] = "Fixed eight creation profiles. Required nonblank fields: animation/film prompt; script-to-animation script; chibi subject; UGC product; ads product+sellingPoints; influencer prompt+subject; image-to-anime four source identities. Image profiles require durationSeconds omitted/0; other profiles accept 30/60/90 (default30). Source identities are accepted only for image-to-anime, in its original authorized project and branch. Script bytes including CRLF remain unchanged. No provider dispatch or automatic adoption."
	return s
}

func registerCreativeToolsPayloadSchema(m map[string]domain.Row) {
	m[domain.CreativeToolPrepare] = creativeToolRequestSchema()
	m[domain.CreativeToolPrepare]["description"] = "Internal deterministic preparation envelope, same authenticated actor and operation ID; original project.create and exact full request digest required. Creates only source documents, draft entities and placeholders; original timeline lease required. Prefer POST /creative-tools/projects; generic callers cannot borrow another project or operation."
}

func registerCreativeToolsOpenAPI(paths, schemas domain.Row) {
	operation := func(summary string, request, response domain.Row) domain.Row {
		op := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Authenticated original operation receipt", "content": domain.Row{"application/json": domain.Row{"schema": response}}}, "401": domain.Row{"description": "Authentication required"}}}
		if request != nil {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": request}}}
		}
		return op
	}
	id := UUIDSchema()
	schemas["CreativeToolRequest"] = creativeToolRequestSchema()
	schemas["CreativeToolStep"] = briefTypeSchema(reflect.TypeOf(domain.CreativeToolStep{}))
	schemas["CreativeToolReceipt"] = briefTypeSchema(reflect.TypeOf(data.CreativeToolReceipt{}))
	receiptProps := schemas["CreativeToolReceipt"].(domain.Row)["properties"].(domain.Row)
	receiptProps["request"] = ref("CreativeToolRequest")
	receiptProps["steps"] = arr(ref("CreativeToolStep"))
	receiptProps["state"] = domain.Row{"type": "string", "enum": []string{"prepared", "requires_input"}}
	post := operation("Prepare an authenticated original creative project or source-image output; no model call", ref("CreativeToolRequest"), ref("CreativeToolReceipt"))
	post["description"] = "Cookie writes require valid X-CSRF-Token. Current editor/owner required. Uses original project.create and command receipts; eight fixed profiles create real Brief/ScriptDocument/character/location/shot drafts and timeline placeholders. Image-to-anime stays in original source project. Complete recovery intent commits with new project; requires_input is an incomplete preparation, never success. Explicit same operation resume only after reading the original requires_input receipt. Unknown outcome: GET the same operation, do not allocate a new ID. Generation/quote/first-frame/adoption/delivery continue through existing original controls."
	post["responses"].(domain.Row)["403"] = domain.Row{"description": "Current editor/source scope/CSRF denied"}
	post["responses"].(domain.Row)["409"] = domain.Row{"description": "Operation reused with different input, revision changed or editing lease unavailable"}
	paths["/creative-tools/projects"] = domain.Row{"post": post}
	get := operation("Read exact actor-owned creative tool receipt, including incomplete recovery intent; read only", nil, ref("CreativeToolReceipt"))
	get["parameters"] = []domain.Row{{"name": "operationID", "in": "path", "required": true, "schema": id}}
	get["responses"].(domain.Row)["404"] = domain.Row{"description": "No visible original receipt; outcome remains unknown and GET does not resume writes"}
	paths["/creative-tools/projects/{operationID}"] = domain.Row{"get": get}
	// Both local video operations are purpose-specific media receipts, never a paid model Run.
	schemas["CreativeVideoEnhancementPrepare"] = briefTypeSchema(reflect.TypeOf(media.VideoEnhancementPrepare{}))
	vp := schemas["CreativeVideoEnhancementPrepare"].(domain.Row)["properties"].(domain.Row)
	vp["kind"] = domain.Row{"type": "string", "enum": []string{media.VideoSmoothing, media.VideoUpscaler}}
	vp["targetFps"] = domain.Row{"type": "integer", "enum": []int{30, 60}}
	vp["scale"] = domain.Row{"type": "integer", "enum": []int{2, 4}}
	schemas["CreativeVideoEnhancementPrepare"].(domain.Row)["description"] = "video-smoothing requires targetFps30/60 and no scale; video-upscaler requires scale2/4 and no targetFps. Source must be a real authorized MP4. Operator-pinned RIFE/Real-ESRGAN required, no FFmpeg scale/interpolation fallback."
	schemas["CreativeVideoEnhancementOperation"] = briefTypeSchema(reflect.TypeOf(media.VideoEnhancementOperation{}))
	schemas["CreativeVideoEnhancementCapability"] = briefTypeSchema(reflect.TypeOf(media.VideoEnhancementCapability{}))
	paths["/creative-video/capabilities"] = domain.Row{"get": operation("Read authenticated local AI interpolation and super-resolution engine availability; missing engine is unavailable", nil, obj(domain.Row{"items": arr(ref("CreativeVideoEnhancementCapability")), "limits": domain.Row{"type": "object"}, "execution": domain.Row{"type": "string", "const": "local-media-operation"}}, "items", "limits", "execution"))}
	base := "/projects/{projectID}/video-enhancements"
	prepare := operation("Prepare bounded local video processing against exact authorized source; does not execute", ref("CreativeVideoEnhancementPrepare"), ref("CreativeVideoEnhancementOperation"))
	prepare["parameters"] = []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": id}}
	prepare["description"] = "Current owner/editor, project/branch/source authorization and cookie CSRF required. Limits: 100MiB source/output,30s source,1080p input,4K output,1800 output frames,2 billion processed pixels,600s wall limit. Missing pinned executable/model/limiter fails closed."
	paths[base+"/prepare"] = domain.Row{"post": prepare}
	path := base + "/{operationID}"
	params := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": id}, {"name": "operationID", "in": "path", "required": true, "schema": id}}
	read := operation("Read original actor-owned local video operation, without re-execution", nil, ref("CreativeVideoEnhancementOperation"))
	read["parameters"] = append(append([]domain.Row{}, params...), domain.Row{"name": "branchId", "in": "query", "required": true, "schema": id})
	paths[path] = domain.Row{"get": read}
	for _, action := range []string{"execute", "cancel"} {
		body := obj(domain.Row{"branchId": id}, "branchId")
		if action == "execute" {
			body = obj(domain.Row{"branchId": id, "expectedDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}}, "branchId", "expectedDigest")
		}
		op := operation("Explicitly "+action+" exact prepared local video operation; preserve original identity", body, ref("CreativeVideoEnhancementOperation"))
		op["parameters"] = params
		op["description"] = "Current editor/source authorization and cookie CSRF rechecked. Execute requires exact frozen digest. Retry GET original operation after lost response; never start another operation automatically. Result is a real unadopted asset/Take candidate; original source, timeline and adoption are unchanged. No arbitrary executable, URL or file path accepted."
		paths[path+"/"+action] = domain.Row{"post": op}
	}
}
