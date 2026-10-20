package domain

import "encoding/json"

type ResearchMethodClaimOmissionV1 struct {
	ClaimID string `json:"claimId"`
	Reason  string `json:"reason"`
}
type ResearchMethodOutlineSectionV1 struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Purpose  string   `json:"purpose"`
	ClaimIDs []string `json:"claimIds"`
}
type ResearchMethodOutlineV1 struct {
	SchemaVersion     int                              `json:"schemaVersion"`
	SourcesDigest     string                           `json:"sourcesDigest"`
	ClaimsCheckDigest string                           `json:"claimsCheckDigest"`
	Title             string                           `json:"title"`
	Sections          []ResearchMethodOutlineSectionV1 `json:"sections"`
	OmittedClaims     []ResearchMethodClaimOmissionV1  `json:"omittedClaims"`
}

func ResearchMethodOutlineDigestV1(v ResearchMethodOutlineV1) string {
	raw, _ := json.Marshal(v)
	return ScriptHash(string(raw))
}

// Coverage is explicit author mapping, never a claim that the system inferred
// every factual statement or independently verified the source's truth.
func researchClaimCoverage(check ResearchMethodClaimsCheckV1, used map[string]bool, omitted []ResearchMethodClaimOmissionV1) error {
	if omitted == nil {
		return E("research_claim_coverage_invalid", "请明确保留或说明未采用的论断，不能省略覆盖集合")
	}
	for _, o := range omitted {
		if _, ok := check.ClaimDigests[o.ClaimID]; !ok || used[o.ClaimID] || !researchText(o.Reason, 4000, false) {
			return E("research_claim_coverage_invalid", "论断未采用说明重复、指向其他论断或缺少具体原因")
		}
		used[o.ClaimID] = true
	}
	for id := range check.ClaimDigests {
		if !used[id] {
			return E("research_claim_coverage_invalid", "仍有已登记论断既未使用，也未明确说明未采用")
		}
	}
	return nil
}
func ValidateResearchMethodOutlineV1(v ResearchMethodOutlineV1, claims []ResearchMethodClaimV1, reviews []ResearchMethodClaimReviewV1, sources []ResearchMethodSourceSnapshotV1, input ResearchMethodInputV1) error {
	if _, e := CompileResearchMethodInitialPlanV1(input, sources); e != nil {
		return e
	}
	check, e := CheckResearchMethodClaimsV1(claims, reviews, sources, input.NoSources)
	if e != nil {
		return e
	}
	if len(check.NeedsReview) > 0 {
		return E("research_human_review_required", "请先人工核对已登记论断；待核验可以明确保留，不能跳过人工决定")
	}
	if v.SchemaVersion != 1 || v.SourcesDigest != check.SourcesDigest || v.ClaimsCheckDigest != check.Digest || !researchText(v.Title, 1200, false) || len(v.Sections) < 1 || len(v.Sections) > input.MaxSections {
		return E("research_outline_invalid", "大纲需绑定当前资料与核对结果，并在原章节上限内")
	}
	sections, used := map[string]bool{}, map[string]bool{}
	for _, s := range v.Sections {
		if !ValidProjectRecipeID(s.ID) || sections[s.ID] || !researchText(s.Title, 1200, false) || !researchText(s.Purpose, 8000, false) || s.ClaimIDs == nil {
			return E("research_outline_invalid", "章节需稳定身份、标题、目的和明确论断集合")
		}
		sections[s.ID] = true
		local := map[string]bool{}
		for _, id := range s.ClaimIDs {
			if _, ok := check.ClaimDigests[id]; !ok || local[id] {
				return E("research_outline_invalid", "章节引用了不存在或重复的论断")
			}
			local[id] = true
			used[id] = true
		}
	}
	return researchClaimCoverage(check, used, v.OmittedClaims)
}

type ResearchMethodOutlineReviewV1 struct {
	OutlineDigest string `json:"outlineDigest"`
	ActorID       string `json:"actorId"`
	Confirmed     bool   `json:"confirmed"`
	Reason        string `json:"reason"`
}

func (v ResearchMethodOutlineReviewV1) Validate(outline ResearchMethodOutlineV1) error {
	if v.OutlineDigest != ResearchMethodOutlineDigestV1(outline) || !ValidProjectRecipeID(v.ActorID) || !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_human_review_required", "请明确核对当前大纲、论断覆盖与未采用说明")
	}
	return nil
}

type ResearchMethodTextPinV1 struct {
	ScriptID string         `json:"scriptId"`
	BranchID string         `json:"branchId"`
	Revision int64          `json:"revision"`
	Document ScriptDocument `json:"document"`
	SHA256   string         `json:"sha256"`
}

func ResearchMethodDocumentSHA256V1(v ScriptDocument) string {
	return ScriptDocumentSHA256(v)
}
func (v ResearchMethodTextPinV1) Validate() error {
	if !ValidProjectRecipeID(v.ScriptID) || !ValidProjectRecipeID(v.BranchID) || v.Revision < 1 || !ValidSHA256(v.SHA256) || v.SHA256 != ResearchMethodDocumentSHA256V1(v.Document) {
		return E("research_draft_stale", "原保存稿身份、修订或完整正文校验不一致")
	}
	if e := ValidateScript(v.Document); e != nil {
		return e
	}
	if len(v.Document.Blocks) < 1 || len(ScriptText(v.Document)) > ScriptFileMaxBytes {
		return E("research_draft_invalid", "正文不能为空或超出文本原件上限")
	}
	for _, b := range v.Document.Blocks {
		if !researchText(b.Text, ScriptFileMaxBytes, false) || b.ContentRevision < 1 {
			return E("research_draft_invalid", "正文段落需实际已保存的内容与修订")
		}
	}
	return nil
}

type ResearchMethodSectionBlocksV1 struct {
	SectionID string   `json:"sectionId"`
	BlockIDs  []string `json:"blockIds"`
}
type ResearchMethodClaimPlacementV1 struct {
	ClaimID string       `json:"claimId"`
	Anchor  ScriptAnchor `json:"anchor"`
}
type ResearchMethodDraftV1 struct {
	SchemaVersion int                              `json:"schemaVersion"`
	OutlineDigest string                           `json:"outlineDigest"`
	Text          ResearchMethodTextPinV1          `json:"text"`
	Sections      []ResearchMethodSectionBlocksV1  `json:"sections"`
	Claims        []ResearchMethodClaimPlacementV1 `json:"claims"`
	OmittedClaims []ResearchMethodClaimOmissionV1  `json:"omittedClaims"`
}

func ResearchMethodDraftDigestV1(v ResearchMethodDraftV1) string {
	raw, _ := json.Marshal(v)
	return ScriptHash(string(raw))
}
func ValidateResearchMethodDraftV1(v ResearchMethodDraftV1, outline ResearchMethodOutlineV1, claims []ResearchMethodClaimV1, reviews []ResearchMethodClaimReviewV1, sources []ResearchMethodSourceSnapshotV1, input ResearchMethodInputV1) error {
	if e := ValidateResearchMethodOutlineV1(outline, claims, reviews, sources, input); e != nil {
		return e
	}
	if e := v.Text.Validate(); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || v.OutlineDigest != ResearchMethodOutlineDigestV1(outline) || len(v.Sections) != len(outline.Sections) || v.Claims == nil {
		return E("research_draft_invalid", "正文需绑定当前已核对大纲与每个明确章节")
	}
	blocks := map[string]ScriptBlock{}
	for _, b := range v.Text.Document.Blocks {
		blocks[b.ID] = b
	}
	covered := map[string]bool{}
	ordered := []string{}
	for i, section := range v.Sections {
		if section.SectionID != outline.Sections[i].ID || len(section.BlockIDs) == 0 {
			return E("research_draft_invalid", "章节身份、顺序或正文块不完整")
		}
		for _, id := range section.BlockIDs {
			if _, ok := blocks[id]; !ok || covered[id] {
				return E("research_draft_invalid", "正文块缺失或重复归属多个章节")
			}
			covered[id] = true
			ordered = append(ordered, id)
		}
	}
	if len(ordered) != len(v.Text.Document.Blocks) {
		return E("research_draft_invalid", "仍有正文段落没有明确章节归属")
	}
	for i, b := range v.Text.Document.Blocks {
		if ordered[i] != b.ID {
			return E("research_draft_invalid", "章节映射不得重排原保存稿")
		}
	}
	check, e := CheckResearchMethodClaimsV1(claims, reviews, sources, input.NoSources)
	if e != nil {
		return e
	}
	used, anchors := map[string]bool{}, map[string]bool{}
	for _, p := range v.Claims {
		a := p.Anchor
		if _, ok := check.ClaimDigests[p.ClaimID]; !ok {
			return E("research_draft_invalid", "正文引用了不存在的论断")
		}
		if a.SourceScriptID != v.Text.ScriptID || a.SourceBranchID != v.Text.BranchID || a.ScriptRevision != v.Text.Revision || !ValidSHA256(a.BlockSHA256) || !ScriptAnchorCurrent(v.Text.Document, a) {
			return E("research_draft_stale", "论断标注不再匹配原保存稿的精确字句")
		}
		raw, _ := json.Marshal(p)
		key := ScriptHash(string(raw))
		if anchors[key] {
			return E("research_draft_invalid", "同一正文论断标注重复")
		}
		anchors[key] = true
		used[p.ClaimID] = true
	}
	return researchClaimCoverage(check, used, v.OmittedClaims)
}

type ResearchMethodDraftReviewV1 struct {
	DraftDigest       string `json:"draftDigest"`
	ClaimsCheckDigest string `json:"claimsCheckDigest"`
	ActorID           string `json:"actorId"`
	CoverageReviewed  bool   `json:"coverageReviewed"`
	LimitsReviewed    bool   `json:"limitsReviewed"`
	Reason            string `json:"reason"`
}

func (v ResearchMethodDraftReviewV1) Validate(draft ResearchMethodDraftV1, check ResearchMethodClaimsCheckV1) error {
	if v.DraftDigest != ResearchMethodDraftDigestV1(draft) || v.ClaimsCheckDigest != check.Digest || !ValidProjectRecipeID(v.ActorID) || !v.CoverageReviewed || !v.LimitsReviewed || !researchText(v.Reason, 8000, false) || len(check.NeedsReview) != 0 {
		return E("research_human_review_required", "请核对当前全文的数据、引语、名称、结论与全部限制；旧版本勾选不能沿用")
	}
	return nil
}
func (v *ResearchMethodOutlineV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodOutlineV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "sourcesDigest", "claimsCheckDigest", "title", "sections", "omittedClaims"}, nil)
}
func (v *ResearchMethodOutlineSectionV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodOutlineSectionV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"id", "title", "purpose", "claimIds"}, nil)
}
func (v *ResearchMethodClaimOmissionV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimOmissionV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claimId", "reason"}, nil)
}
