package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerComicPayloads(m map[string]domain.Row) { m[domain.ComicCommand] = ref("ComicPayloadV1") }
func registerComicOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"ComicPropertiesV1": domain.ComicPropertiesV1{}, "ComicDocumentV1": domain.ComicDocumentV1{}, "ComicBookV1": domain.ComicBookV1{}, "ComicPageV1": domain.ComicPageV1{}, "ComicPanelV1": domain.ComicPanelV1{}, "ComicLayerV1": domain.ComicLayerV1{}, "ComicBalloonV1": domain.ComicBalloonV1{}, "ComicTailV1": domain.ComicTailV1{}, "ComicPlacementV1": domain.ComicPlacementV1{}, "ComicAnchorV1": domain.ComicAnchorV1{}, "ComicImagePinV1": domain.ComicImagePinV1{}, "ComicPointV1": domain.ComicPointV1{}, "ComicRectV1": domain.ComicRectV1{}, "ComicCreateV1": domain.ComicCreateV1{}, "ComicEditV1": domain.ComicEditV1{}, "ComicRequestV1": domain.ComicRequestV1{}, "ComicPayloadV1": domain.ComicPayloadV1{}, "ComicDependencyV1": domain.ComicDependencyV1{}, "ComicPlanV1": domain.ComicPlanV1{}, "ComicAnchorStateV1": domain.ComicAnchorStateV1{}, "ComicUseV1": domain.ComicUseV1{}} {
		schemas[name] = comicNonNullSchema(briefTypeSchema(reflect.TypeOf(v)))
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	enum := func(values ...string) domain.Row { return domain.Row{"type": "string", "enum": values} }
	props("ComicBookV1")["format"] = enum("page", "scroll")
	props("ComicBookV1")["readingDirection"] = enum("ltr", "rtl", "vertical")
	props("ComicBalloonV1")["shape"] = enum("ellipse", "rounded-rect", "polygon")
	props("ComicBalloonV1")["tail"] = ref("ComicTailV1")
	props("ComicTailV1")["kind"] = enum("line", "quadratic", "cubic")
	props("ComicPlacementV1")["fit"] = enum("contain", "crop")
	props("ComicAnchorStateV1")["state"] = enum("source_bound", "needs_alignment", "source_changed")
	for _, name := range []string{"ComicDocumentV1", "ComicRequestV1", "ComicPlanV1"} {
		props(name)["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	}
	props("ComicDocumentV1")["partRevisions"] = domain.Row{"type": "object", "additionalProperties": domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}, "maxProperties": 4096}
	docCommon := props("ComicDocumentV1")
	docs := []domain.Row{}
	for _, role := range []string{"book", "page", "panel"} {
		fields := domain.Row{"schemaVersion": docCommon["schemaVersion"], "role": domain.Row{"type": "string", "const": role}, "partRevisions": docCommon["partRevisions"]}
		name := map[string]string{"book": "ComicBookV1", "page": "ComicPageV1", "panel": "ComicPanelV1"}[role]
		fields[role] = ref(name)
		docs = append(docs, obj(fields, "schemaVersion", "role", role, "partRevisions"))
	}
	schemas["ComicDocumentV1"] = domain.Row{"oneOf": docs}
	props("ComicPropertiesV1")["comic"] = ref("ComicDocumentV1")
	props("ComicPropertiesV1")["elements"] = arr(ref("ComicLayerV1"))
	props("ComicPanelV1")["anchors"] = arr(ref("ComicAnchorV1"))
	props("ComicAnchorV1")["source"] = ref("ComicImagePinV1")
	common := props("ComicLayerV1")
	variants := []domain.Row{}
	for _, kind := range []string{"image", "text", "rect", "balloon", "panel"} {
		keys := []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation", "hidden"}
		required := []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation"}
		switch kind {
		case "image":
			keys = append(keys, "assetId", "imageSource")
			required = append(required, "assetId")
		case "text":
			keys = append(keys, "text", "fontFamily", "fontSize", "fontWeight", "letterSpacing", "lineHeight", "color", "comicRole")
			required = append(required, "fontFamily", "fontSize", "fontWeight", "lineHeight", "color", "comicRole")
		case "rect":
			keys = append(keys, "color")
			required = append(required, "color")
		case "balloon":
			keys = append(keys, "balloon")
			required = append(required, "balloon")
		case "panel":
			keys = append(keys, "placement")
			required = append(required, "placement")
		}
		fields := domain.Row{}
		for _, k := range keys {
			fields[k] = common[k]
		}
		fields["type"] = domain.Row{"type": "string", "const": kind}
		switch kind {
		case "image":
			fields["imageSource"] = ref("ComicImagePinV1")
		case "text":
			fields["comicRole"] = enum("dialogue", "narration", "sound-effect")
			fields["fontFamily"] = enum("sans-serif", "serif", "monospace", "Noto Sans CJK SC", "Noto Serif CJK SC")
		case "balloon":
			fields["balloon"] = ref("ComicBalloonV1")
		case "panel":
			fields["placement"] = ref("ComicPlacementV1")
		}
		variants = append(variants, obj(fields, required...))
	}
	schemas["ComicLayerV1"] = domain.Row{"oneOf": variants}
	props("ComicEditV1")["create"] = ref("ComicCreateV1")
	props("ComicEditV1")["properties"] = ref("ComicPropertiesV1")
	schema := domain.Row{"type": "integer", "const": 1}
	reason := domain.Row{"type": "string", "minLength": 1, "maxLength": 400}
	schemas["ComicRequestV1"] = domain.Row{"oneOf": []domain.Row{obj(domain.Row{"schemaVersion": schema, "reason": reason, "edits": domain.Row{"type": "array", "items": ref("ComicEditV1"), "minItems": 1, "maxItems": 80}}, "schemaVersion", "reason", "edits"), obj(domain.Row{"schemaVersion": schema, "reason": reason, "undoOriginalCommandId": UUIDSchema()}, "schemaVersion", "reason", "undoOriginalCommandId")}}
	props("ComicPayloadV1")["request"] = ref("ComicRequestV1")
	props("ComicPlanV1")["kind"] = domain.Row{"type": "string", "const": "comic-document-plan"}
	props("ComicPlanV1")["command"] = ref("Command")
	props("ComicPlanV1")["changes"] = schemas["CommandResult"].(domain.Row)["properties"].(domain.Row)["changes"]
	props("ComicPlanV1")["dependencies"] = arr(ref("ComicDependencyV1"))
	props("ComicPlanV1")["requiredEditLeases"] = arr(ref("LeaseResource"))
	paths["/projects/{projectID}/comic/command-preview"] = domain.Row{"post": domain.Row{"summary": "Authorized rollback-only preview of original Comic document Command; no provider or new head", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("Command")}}}, "responses": domain.Row{"200": domain.Row{"description": "Full exact changes, source dependencies and document lease requirements", "content": domain.Row{"application/json": domain.Row{"schema": ref("ComicPlanV1")}}}, "400": domain.Row{"description": "Invalid strict request"}, "403": domain.Row{"description": "Current authority denied"}, "409": domain.Row{"description": "Original revisions changed; preserve draft"}}}}
	registerComicRenderOpenAPI(paths, schemas)
}

func comicNonNullSchema(v any) any {
	switch x := v.(type) {
	case domain.Row:
		if aa, ok := x["anyOf"].([]domain.Row); ok && len(aa) == 2 && aa[1]["type"] == "null" {
			return comicNonNullSchema(aa[0])
		}
		for k, v := range x {
			x[k] = comicNonNullSchema(v)
		}
	case []domain.Row:
		for i := range x {
			x[i] = comicNonNullSchema(x[i]).(domain.Row)
		}
	case []any:
		for i := range x {
			x[i] = comicNonNullSchema(x[i])
		}
	}
	return v
}
