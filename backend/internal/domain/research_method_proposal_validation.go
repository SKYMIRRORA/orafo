package domain

import "strings"

func researchProposalNotes(notes []string) error {
	if notes == nil || len(notes) > 100 {
		return E("research_proposal_invalid", "提案必须明确列出待核对说明")
	}
	for _, note := range notes {
		if !researchText(note, 8000, false) {
			return E("research_proposal_invalid", "提案说明不能为空或超过上限")
		}
	}
	return nil
}
func researchProposalParagraphs(paragraphs []ResearchMethodParagraphV1) (map[string]string, error) {
	out := map[string]string{}
	size := 0
	if len(paragraphs) < 1 || len(paragraphs) > 100 {
		return nil, E("research_proposal_invalid", "提案需完整的1–100个段落")
	}
	for _, p := range paragraphs {
		if !ValidProjectRecipeID(p.ID) || out[p.ID] != "" || !researchText(p.Text, ScriptFileMaxBytes, false) {
			return nil, E("research_proposal_invalid", "提案段落身份重复或原文无效")
		}
		out[p.ID] = p.Text
		size += len(p.Text)
	}
	if size > ScriptFileMaxBytes {
		return nil, E("research_proposal_invalid", "候选超过完整文本上限，原响应保留，未截断")
	}
	return out, nil
}
func (v ResearchMethodProposalV1) Validate(plan ResearchMethodInitialPlanV1, w ResearchMethodWorkingStateV1, request ResearchMethodModelRequestV1) error {
	if _, e := CompileResearchMethodModelMaterialV1(plan, w, request); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || v.Stage != request.Stage {
		return E("research_proposal_invalid", "候选类型不属于原请求")
	}
	switch v.Stage {
	case "claims":
		if v.Claims == nil || v.Outline != nil || v.Section != nil || v.Translation != nil || len(v.Claims.Claims) < 1 || len(v.Claims.Claims) > 200 {
			return E("research_proposal_invalid", "论断提案内容不完整")
		}
		if e := researchProposalNotes(v.Claims.Notes); e != nil {
			return e
		}
		seen := map[string]bool{}
		for _, claim := range v.Claims.Claims {
			if seen[claim.ID] {
				return E("research_proposal_invalid", "论断提案身份重复")
			}
			seen[claim.ID] = true
			if _, e := claim.Resolve(plan.Sources); e != nil {
				return e
			}
		}
	case "outline":
		if v.Outline == nil || v.Claims != nil || v.Section != nil || v.Translation != nil {
			return E("research_proposal_invalid", "大纲提案内容不完整")
		}
		if e := researchProposalNotes(v.Outline.Notes); e != nil {
			return e
		}
		check, e := CheckResearchMethodClaimsV1(w.Claims, w.ClaimReviews, plan.Sources, plan.Input.NoSources)
		if e != nil {
			return e
		}
		// The server binds actual fixed input. This validates a proposal's shape;
		// it does not produce an OutlineReview or set a human confirmation.
		outline := ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: v.Outline.Title, Sections: v.Outline.Sections, OmittedClaims: v.Outline.OmittedClaims}
		return ValidateResearchMethodOutlineV1(outline, w.Claims, w.ClaimReviews, plan.Sources, plan.Input)
	case "section":
		if v.Section == nil || v.Claims != nil || v.Outline != nil || v.Translation != nil || v.Section.Claims == nil || v.Section.OmittedClaims == nil {
			return E("research_proposal_invalid", "正文提案内容不完整")
		}
		if e := researchProposalNotes(v.Section.Notes); e != nil {
			return e
		}
		blocks, e := researchProposalParagraphs(v.Section.Paragraphs)
		if e != nil {
			return e
		}
		if w.Draft != nil {
			for _, section := range w.Draft.Sections {
				if section.SectionID != request.SectionID {
					for _, id := range section.BlockIDs {
						if blocks[id] != "" {
							return E("research_proposal_invalid", "正文候选借用了其他章节段落身份")
						}
					}
				}
			}
			for _, id := range w.Draft.Text.Document.RetiredBlockIDs {
				if blocks[id] != "" {
					return E("research_proposal_invalid", "正文候选借用了已删除段落身份")
				}
			}
			if plan.Input.ProtectedText != "" {
				prior, next := "", ""
				for _, section := range w.Draft.Sections {
					if section.SectionID == request.SectionID {
						for _, id := range section.BlockIDs {
							for _, b := range w.Draft.Text.Document.Blocks {
								if b.ID == id {
									prior += b.Text + "\n"
								}
							}
						}
					}
				}
				for _, b := range v.Section.Paragraphs {
					next += b.Text + "\n"
				}
				if strings.Contains(prior, plan.Input.ProtectedText) && !strings.Contains(next, plan.Input.ProtectedText) {
					return E("research_protected_text_changed", "候选删改原章节的明确保护文本，未应用")
				}
			}
		}
		allowed := map[string]bool{}
		for _, s := range w.Outline.Sections {
			if s.ID == request.SectionID {
				for _, id := range s.ClaimIDs {
					allowed[id] = false
				}
			}
		}
		seen := map[string]bool{}
		for _, p := range v.Section.Claims {
			text, ok := blocks[p.BlockID]
			if !ok {
				return E("research_proposal_invalid", "提案引注引用了不存在的候选段落")
			}
			if _, ok = allowed[p.ClaimID]; !ok {
				return E("research_proposal_invalid", "提案引注不属于当前章节已登记论断")
			}
			runes := []rune(text)
			if p.OffsetUnit != "unicode_scalar" || p.Start < 0 || p.End <= p.Start || p.End > len(runes) || string(runes[p.Start:p.End]) != p.Quote {
				return E("research_proposal_invalid", "候选引注必须匹配完整 Unicode 原文范围")
			}
			key := ScriptHash(string(researchModelJSON(p)))
			if seen[key] {
				return E("research_proposal_invalid", "候选引注重复")
			}
			seen[key] = true
			allowed[p.ClaimID] = true
		}
		for _, o := range v.Section.OmittedClaims {
			used, ok := allowed[o.ClaimID]
			if !ok || used || !researchText(o.Reason, 4000, false) {
				return E("research_proposal_invalid", "候选未采用说明与当前章节论断不符")
			}
			allowed[o.ClaimID] = true
		}
		for _, covered := range allowed {
			if !covered {
				return E("research_proposal_invalid", "候选没有说明当前章节论断的使用或未采用")
			}
		}
	case "spoken-script", "shot-script":
		if v.Translation == nil || v.Claims != nil || v.Outline != nil || v.Section != nil {
			return E("research_proposal_invalid", "转译提案内容不完整")
		}
		if e := researchProposalNotes(v.Translation.Notes); e != nil {
			return e
		}
		targets, e := researchProposalParagraphs(v.Translation.Paragraphs)
		if e != nil {
			return e
		}
		if len(v.Translation.Mappings) != len(w.Draft.Text.Document.Blocks) {
			return E("research_proposal_invalid", "转译提案必须说明全部原段落")
		}
		original := map[string]ScriptBlock{}
		for _, b := range w.Draft.Text.Document.Blocks {
			original[b.ID] = b
		}
		used := map[string]bool{}
		for _, m := range v.Translation.Mappings {
			_, ok := original[m.SourceBlockID]
			if !ok || m.TargetBlockIDs == nil || !researchText(m.Reason, 4000, false) {
				return E("research_proposal_invalid", "候选转译来源与原保存稿不一致")
			}
			delete(original, m.SourceBlockID)
			local := map[string]bool{}
			for _, id := range m.TargetBlockIDs {
				if targets[id] == "" || local[id] {
					return E("research_proposal_invalid", "候选转译目标不存在或重复")
				}
				local[id] = true
				used[id] = true
			}
		}
		if len(used) != len(targets) {
			return E("research_proposal_invalid", "转译候选存在未说明来源的段落")
		}
	default:
		return E("research_proposal_invalid", "未支持的提案阶段")
	}
	return nil
}
