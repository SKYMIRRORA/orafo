package httpapi

import "orafo/internal/domain"

func registerNovelEPUBPreviewOpenAPI(schemas domain.Row) {
	scalar := func() domain.Row { return domain.Row{"type": "integer", "minimum": 0, "maximum": 1000000} }
	ordinal := func(max int) domain.Row { return domain.Row{"type": "integer", "minimum": 1, "maximum": max} }
	part := func() domain.Row {
		return domain.Row{"type": "string", "minLength": 1, "maxLength": 512, "description": "Canonical UTF-8 path inside this EPUB; no absolute, dot, escaped, query, fragment or ambiguous case aliases"}
	}
	hash := func() domain.Row {
		return domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$", "minLength": 64, "maxLength": 64}
	}
	schemas["NovelEpubParagraphOriginV1"] = obj(domain.Row{"ordinal": ordinal(100000), "start": scalar(), "end": scalar()}, "ordinal", "start", "end")
	schemas["NovelEpubSpineOriginV1"] = obj(domain.Row{"ordinal": ordinal(128), "idref": domain.Row{"type": "string", "minLength": 1, "maxLength": 200}, "part": part(), "linear": domain.Row{"type": "boolean"}, "start": scalar(), "end": scalar(), "firstParagraph": ordinal(100000), "lastParagraph": ordinal(100000)}, "ordinal", "idref", "part", "linear", "start", "end", "firstParagraph", "lastParagraph")
	schemas["NovelEpubImportOriginV1"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1}, "format": domain.Row{"type": "string", "const": "epub_spine_text"},
		"originalName": domain.Row{"type": "string", "minLength": 1, "maxLength": 200, "description": "Leaf EPUB filename, no paths or controls"}, "originalByteLength": domain.Row{"type": "integer", "minimum": 1, "maximum": 8388608},
		"binarySHA256": hash(), "textSHA256": hash(), "extractorVersion": domain.Row{"type": "string", "const": "epub-spine-text-v1"}, "part": part(),
		"paragraphs":         domain.Row{"type": "array", "minItems": 1, "maxItems": 100000, "items": ref("NovelEpubParagraphOriginV1"), "description": "Complete raw extracted text in Unicode scalar ranges; adjacent paragraphs joined by two LF"},
		"spine":              domain.Row{"type": "array", "minItems": 1, "maxItems": 128, "items": ref("NovelEpubSpineOriginV1"), "description": "Every OPF spine item in its exact declared order, including linear=no; all paragraphs covered exactly once"},
		"excludedNavigation": domain.Row{"type": "array", "minItems": 1, "maxItems": 1, "items": part(), "description": "The non-spine navigation document is explicitly excluded, as are OPF metadata; not a whole-container or visual rendering claim"},
		"originalStored":     domain.Row{"type": "boolean", "const": false},
	}, "schemaVersion", "format", "originalName", "originalByteLength", "binarySHA256", "textSHA256", "extractorVersion", "part", "paragraphs", "spine", "excludedNavigation", "originalStored")
}
