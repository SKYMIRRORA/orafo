package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
)

const researchMethodCompilerV201 = "orafo-research-material-v2.0.1"

// Selection comes only from the immutable admitted method dependency lock.
// Empty is the historical wire value, including pre-2.0.1 saved Runs.
func researchMethodCompilerForPackage(sha string) string {
	if sha == domain.ScriptHash(string(researchMethodPackageV201)) {
		return researchMethodCompilerV201
	}
	return ""
}
func validResearchMethodCompiler(v string) bool { return v == "" || v == researchMethodCompilerV201 }

func compileResearchMethodSelectionPrompt(s ResearchMethodModelSelectionV1) (PromptRender, error) {
	if !validResearchMethodCompiler(s.Compiler) {
		return PromptRender{}, invocationError("RESEARCH_MATERIAL_UNVERIFIABLE", "原编译器版本无法核对")
	}
	out, e := compileResearchMethodPrompt(s.Material)
	if e != nil || s.Compiler == "" {
		return out, e
	}
	m := s.Material
	out.Compiler = researchMethodCompilerV201
	out.Sources[0].Source = "research.compiler.v2.0.1"
	// Replace only the new version's ambiguous universal coordinate sentence.
	out.Messages[0].Content = strings.Replace(out.Messages[0].Content,
		"Quote anchors use Unicode scalar offsets in the explicitly supplied original interval, not UTF-16 or UTF-8 byte offsets.",
		"All offsets are zero-based Unicode scalar [start,end), never UTF-16 units or UTF-8 bytes. In the claims stage, evidence offsets refer to the supplied original source interval. In the section stage, placement offsets refer ONLY to the matching paragraph text in this response. Translation mappings use block identities, not numeric offsets.", 1)
	appendData := func(content, source string) {
		out.Sources = append(out.Sources, SourceMap{MessageIndex: len(out.Messages), Source: source, Revision: m.Request.Action.ExpectedRevision})
		out.Messages = append(out.Messages, gateway.Message{Role: "user", Content: content})
	}
	switch m.Request.Stage {
	case "section":
		if m.Outline == nil {
			return PromptRender{}, invocationError("RESEARCH_MATERIAL_UNVERIFIABLE", "本节缺少原大纲")
		}
		var selected *domain.ResearchMethodOutlineSectionV1
		for i := range m.Outline.Sections {
			if m.Outline.Sections[i].ID == m.Request.SectionID {
				selected = &m.Outline.Sections[i]
				break
			}
		}
		if selected == nil {
			return PromptRender{}, invocationError("RESEARCH_MATERIAL_UNVERIFIABLE", "原大纲没有本节")
		}
		out.Messages[0].Content += researchSectionRulesV201
		appendData(string(marshal(domain.Row{"selectedSection": selected, "selectedSectionClaimIds": selected.ClaimIDs})), "research.selected-section-claim-scope")
	case "spoken-script", "shot-script":
		if m.Draft == nil {
			return PromptRender{}, invocationError("RESEARCH_MATERIAL_UNVERIFIABLE", "转译缺少实际原稿")
		}
		ids := make([]string, 0, len(m.Draft.Text.Document.Blocks))
		for _, b := range m.Draft.Text.Document.Blocks {
			ids = append(ids, b.ID)
		}
		out.Messages[0].Content += researchTranslationRulesV201
		appendData(string(marshal(domain.Row{"originalArticleBlockIds": ids})), "research.original-article-block-scope")
	}
	out.EstimatedTokens = (len([]rune(string(marshal(out.Messages)))) + 2) / 3
	if out.EstimatedTokens > 96000 {
		return out, invocationError("RESEARCH_CONTEXT_TOO_LARGE", "完整模型材料超过本方法单次预估输入上限，请明确缩小资料或手工完成；未截断任何内容")
	}
	RefreshRenderHash(&out)
	return out, nil
}

const researchSectionRulesV201 = ` SECTION COORDINATE CONTRACT: section.paragraphs is the proposed text of THIS section only. Each paragraph has its own canonical UUID id. Every section.claims[].blockId MUST equal one of these response paragraph IDs, never sectionId, a sourceId, or a source excerpt block ID. start/end count scalars from position 0 in that response paragraph's text; quote MUST equal that exact substring. These are candidate-text anchors, not evidence-source anchors. Copy each claimId from selectedSectionClaimIds. The set of used claimIds and omittedClaims[].claimId must be disjoint and their union must equal selectedSectionClaimIds: account for every selected claim, omit no selected claim without a reason, and mention no other section's claim in either list. Multiple distinct placements for one used claim are allowed. A used claim must never also appear in omittedClaims. Do not strengthen a claim's causality, certainty, numbers or scope beyond the supplied claim and human decision; write a concrete omission or unresolved note when unsupported. Quotes that structurally match candidate text are NOT independent fact verification.
ILLUSTRATIVE SHAPE ONLY (fictional IDs/text; never copy them into the actual response): if selectedSectionClaimIds=["11111111-1111-4111-8111-111111111111"], a complete valid structure is {"schemaVersion":1,"stage":"section","section":{"paragraphs":[{"id":"22222222-2222-4222-8222-222222222222","text":"雨😀停。"}],"claims":[{"claimId":"11111111-1111-4111-8111-111111111111","blockId":"22222222-2222-4222-8222-222222222222","start":0,"end":3,"quote":"雨😀停","offsetUnit":"unicode_scalar"}],"omittedClaims":[],"notes":[]}}. Invalid counterexamples: blockId=sectionId; start/end copied from source evidence; end=4 for quote="雨😀停"; a third unselected claim in omittedClaims; the same claim in claims and omittedClaims. Do not output these examples, a surrounding markdown fence, or JSON in assistant content instead of the required tool call.`

const researchTranslationRulesV201 = ` TRANSLATION ID CONTRACT: the original article is the supplied saved Draft.Text.Document (JSON text.document.blocks). originalArticleBlockIds lists its exact original block identities. translation.paragraphs is the NEW proposed spoken/shot text. In each mapping, sourceBlockId is one original article block ID, while every targetBlockIds entry is a paragraph ID declared in THIS response's translation.paragraphs. Account for each original article block exactly once. Each new target paragraph must be reached by at least one mapping. A source may map to multiple distinct target IDs; multiple sources may map to the same target. Explicitly omitted sources use targetBlockIds=[] and a concrete reason. Reason is required for every mapping. Do not use source-excerpt coordinates, section IDs, or fabricate numeric offsets in this block-level mapping. Preserve the original meaning, qualifications, uncertainty and human boundaries, without claiming new verification.
ILLUSTRATIVE SHAPE ONLY (fictional IDs/text): given an original saved article block {"id":"11111111-1111-4111-8111-111111111111","text":"雨停了。"}, a complete spoken structure is {"schemaVersion":1,"stage":"spoken-script","translation":{"paragraphs":[{"id":"22222222-2222-4222-8222-222222222222","text":"雨已经停了。"}],"mappings":[{"sourceBlockId":"11111111-1111-4111-8111-111111111111","targetBlockIds":["22222222-2222-4222-8222-222222222222"],"reason":"同义口播改写，未增加事实。"}],"notes":[]}}. shot-script uses the exact requested stage instead. Invalid counterexamples: sourceBlockId copied from the new target paragraph; targetBlockIds containing an original ID absent from response paragraphs; missing a source block; an unmapped target; adding start/end fields or human approval. Never copy illustrative IDs/text or return JSON only in assistant content; use the one requested tool call.`

func researchMethodSelectionTools(s ResearchMethodModelSelectionV1) ([]any, error) {
	if !validResearchMethodCompiler(s.Compiler) {
		return nil, invocationError("RESEARCH_MATERIAL_UNVERIFIABLE", "原编译器版本无法核对")
	}
	tools, e := researchMethodToolSchemas(s.Material.Request.Stage)
	if e != nil || s.Compiler == "" {
		return tools, e
	}
	fn := tools[0].(domain.Row)["function"].(domain.Row)
	schema := fn["parameters"].(domain.Row)
	props := schema["properties"].(domain.Row)
	// Descriptions only: closed fields, required keys and constraints stay exact.
	describe := func(p domain.Row, k, description string) { p[k].(domain.Row)["description"] = description }
	switch s.Material.Request.Stage {
	case "section":
		p := props["section"].(domain.Row)["properties"].(domain.Row)
		c := p["claims"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
		describe(c, "claimId", "One of selectedSectionClaimIds; never a claim selected only by another section.")
		describe(c, "blockId", "ID of a paragraph in THIS response section.paragraphs. NOT sectionId and NOT a source excerpt block ID.")
		describe(c, "start", "Zero-based inclusive Unicode scalar position within the response paragraph selected by blockId; not a source evidence offset.")
		describe(c, "end", "Exclusive Unicode scalar position in that same response paragraph; end > start.")
		describe(c, "quote", "Exact substring of THIS response paragraph's text at [start,end). Not the original source quotation unless it is also present at these candidate coordinates.")
		describe(p, "omittedClaims", "Only selectedSectionClaimIds unused by claims; one explicit reason per omission. Used and omitted sets are disjoint and together cover exactly the selected set.")
	case "spoken-script", "shot-script":
		p := props["translation"].(domain.Row)["properties"].(domain.Row)
		c := p["mappings"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)
		describe(c, "sourceBlockId", "Exact originalArticleBlockIds member from the saved article text.document.blocks; each original block occurs once.")
		describe(c, "targetBlockIds", "IDs declared in THIS response translation.paragraphs. Empty means explicitly omitted with reason. Every proposed target must be mapped; no duplicate target inside one mapping.")
		c["targetBlockIds"].(domain.Row)["items"].(domain.Row)["description"] = "A paragraph ID from THIS response translation.paragraphs, not a source block or section ID."
		describe(c, "reason", "Concrete mapping or omission explanation; does not grant human approval or factual verification.")
	}
	return tools, nil
}
