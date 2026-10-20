package domain

import "encoding/json"

type ResearchMethodClaimEvidenceV1 struct {
	Relation string                         `json:"relation"`
	Anchor   ResearchMethodEvidenceAnchorV1 `json:"anchor"`
}
type ResearchMethodClaimV1 struct {
	ID            string                          `json:"id"`
	Kind          string                          `json:"kind"`
	Text          string                          `json:"text"`
	Qualification string                          `json:"qualification"`
	Evidence      []ResearchMethodClaimEvidenceV1 `json:"evidence"`
}

func ResearchMethodClaimDigestV1(c ResearchMethodClaimV1) string {
	b, _ := json.Marshal(c)
	return ScriptHash(string(b))
}
func ResearchMethodSourcesDigestV1(s []ResearchMethodSourceSnapshotV1) string {
	refs := []struct {
		ID     string `json:"id"`
		Digest string `json:"digest"`
	}{}
	for _, v := range s {
		refs = append(refs, struct {
			ID     string `json:"id"`
			Digest string `json:"digest"`
		}{v.Source.SourceID, v.Digest})
	}
	b, _ := json.Marshal(refs)
	return ScriptHash(string(b))
}
func ResearchMethodClaimSourcesDigestV1(c ResearchMethodClaimV1, sources []ResearchMethodSourceSnapshotV1) string {
	used := map[string]bool{}
	for _, e := range c.Evidence {
		used[e.Anchor.SourceID] = true
	}
	selected := []ResearchMethodSourceSnapshotV1{}
	for _, s := range sources {
		if used[s.Source.SourceID] {
			selected = append(selected, s)
		}
	}
	return ResearchMethodSourcesDigestV1(selected)
}
func (v ResearchMethodClaimV1) Validate(sources []ResearchMethodSourceSnapshotV1) error {
	if e := ValidateResearchMethodSourcesV1(sources, len(sources) == 0); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.ID) || !researchText(v.Text, 8000, false) || !researchText(v.Qualification, 4000, true) || v.Evidence == nil || len(v.Evidence) > 16 {
		return E("research_claim_invalid", "论断身份、正文、限定说明或依据集合无效")
	}
	switch v.Kind {
	case "fact", "inference", "opinion":
	default:
		return E("research_claim_invalid", "论断类型需为事实、推断或观点")
	}
	if v.Kind == "inference" && !researchText(v.Qualification, 4000, false) {
		return E("research_claim_invalid", "推断必须明确说明其边界，不能冒充原资料事实")
	}
	lookup := map[string]ResearchMethodSourceSnapshotV1{}
	for _, s := range sources {
		lookup[s.Source.SourceID] = s
	}
	seen := map[string]bool{}
	for _, e := range v.Evidence {
		if e.Relation != "supports" && e.Relation != "contradicts" && e.Relation != "context" {
			return E("research_evidence_invalid", "依据关系无效")
		}
		s, ok := lookup[e.Anchor.SourceID]
		if !ok {
			return E("research_evidence_invalid", "依据不属于本次固定来源")
		}
		if err := e.Anchor.Validate(s); err != nil {
			return err
		}
		raw, _ := json.Marshal(e.Anchor)
		key := ScriptHash(string(raw))
		if seen[key] {
			return E("research_evidence_invalid", "同一引文不可重复充当多份证据或相反关系")
		}
		seen[key] = true
	}
	return nil
}

// Reviews are saved by authenticated server actions, never by the proposal
// model's tool. They attest to a human decision over exact bytes, not truth.
type ResearchMethodClaimReviewV1 struct {
	ClaimID       string `json:"claimId"`
	ClaimDigest   string `json:"claimDigest"`
	SourcesDigest string `json:"sourcesDigest"`
	Verdict       string `json:"verdict"`
	Reason        string `json:"reason"`
	ActorID       string `json:"actorId"`
}

func (v ResearchMethodClaimReviewV1) Validate(c ResearchMethodClaimV1, sources []ResearchMethodSourceSnapshotV1) error {
	if e := c.Validate(sources); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.ActorID) || v.ClaimID != c.ID || v.ClaimDigest != ResearchMethodClaimDigestV1(c) || v.SourcesDigest != ResearchMethodClaimSourcesDigestV1(c, sources) || !researchText(v.Reason, 4000, false) {
		return E("research_review_stale", "论断、资料或人工核对身份已变化；需要核对当前原文")
	}
	support, against, context := 0, 0, 0
	for _, e := range c.Evidence {
		switch e.Relation {
		case "supports":
			support++
		case "contradicts":
			against++
		case "context":
			context++
		}
	}
	switch v.Verdict {
	case "source-supported":
		if c.Kind != "fact" || support < 1 || against != 0 {
			return E("research_review_invalid", "资料支持需要实际支持引文；相反证据不能被忽略")
		}
	case "conflicted":
		if support < 1 || against < 1 {
			return E("research_review_invalid", "冲突需要保留实际支持与相反证据")
		}
	case "contradicted":
		if against < 1 {
			return E("research_review_invalid", "资料反对需要实际相反证据")
		}
	case "inference-reviewed":
		if c.Kind != "inference" || support+context < 1 || against != 0 {
			return E("research_review_invalid", "推断需要实际依据和限定，不能隐藏相反证据")
		}
	case "opinion-reviewed":
		if c.Kind != "opinion" || against != 0 {
			return E("research_review_invalid", "只有明确观点能采用观点核对结果")
		}
	case "unverified":
		if c.Kind == "opinion" {
			return E("research_review_invalid", "观点需按观点核对，事实待核验不能替代类型判断")
		}
	default:
		return E("research_review_invalid", "没有对当前论断作出明确人工核对")
	}
	return nil
}

type ResearchMethodClaimsCheckV1 struct {
	SchemaVersion     int               `json:"schemaVersion"`
	SourcesDigest     string            `json:"sourcesDigest"`
	ClaimDigests      map[string]string `json:"claimDigests"`
	ReviewDigests     map[string]string `json:"reviewDigests"`
	Reviewed          []string          `json:"reviewed"`
	NeedsReview       []string          `json:"needsReview"`
	Unverified        []string          `json:"unverified"`
	Conflicted        []string          `json:"conflicted"`
	ResearchDraftOnly bool              `json:"researchDraftOnly"`
	Digest            string            `json:"digest"`
}

func CheckResearchMethodClaimsV1(claims []ResearchMethodClaimV1, reviews []ResearchMethodClaimReviewV1, sources []ResearchMethodSourceSnapshotV1, noSources bool) (ResearchMethodClaimsCheckV1, error) {
	out := ResearchMethodClaimsCheckV1{SchemaVersion: 1, SourcesDigest: ResearchMethodSourcesDigestV1(sources), ClaimDigests: map[string]string{}, ReviewDigests: map[string]string{}, Reviewed: []string{}, NeedsReview: []string{}, Unverified: []string{}, Conflicted: []string{}}
	if e := ValidateResearchMethodSourcesV1(sources, noSources); e != nil {
		return out, e
	}
	if len(claims) < 1 || len(claims) > 200 {
		return out, E("research_claims_invalid", "请登记1–200项实际论断或观点；空集合不能证明已核对")
	}
	byID := map[string]ResearchMethodClaimReviewV1{}
	for _, v := range reviews {
		if _, ok := byID[v.ClaimID]; ok {
			return out, E("research_review_invalid", "同一论断重复提供核对")
		}
		byID[v.ClaimID] = v
	}
	for _, c := range claims {
		if e := c.Validate(sources); e != nil {
			return out, e
		}
		if _, ok := out.ClaimDigests[c.ID]; ok {
			return out, E("research_claims_invalid", "论断身份重复")
		}
		out.ClaimDigests[c.ID] = ResearchMethodClaimDigestV1(c)
		v, ok := byID[c.ID]
		if !ok {
			out.NeedsReview = append(out.NeedsReview, c.ID)
			continue
		}
		delete(byID, c.ID)
		if e := v.Validate(c, sources); e != nil {
			return out, e
		}
		rawReview, _ := json.Marshal(v)
		out.ReviewDigests[c.ID] = ScriptHash(string(rawReview))
		out.Reviewed = append(out.Reviewed, c.ID)
		switch v.Verdict {
		case "unverified":
			out.Unverified = append(out.Unverified, c.ID)
		case "conflicted", "contradicted":
			out.Conflicted = append(out.Conflicted, c.ID)
		}
	}
	if len(byID) != 0 {
		return out, E("research_review_invalid", "核对引用了本次不存在的论断")
	}
	out.ResearchDraftOnly = len(out.Unverified) > 0 || len(out.Conflicted) > 0 || len(out.NeedsReview) > 0
	b, _ := json.Marshal(out)
	out.Digest = ScriptHash(string(b))
	return out, nil
}
func (v *ResearchMethodEvidenceAnchorV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodEvidenceAnchorV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"sourceId", "sourceDigest", "start", "end", "offsetUnit", "quote", "sha256"}, nil)
}
func (v *ResearchMethodClaimEvidenceV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimEvidenceV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"relation", "anchor"}, nil)
}
func (v *ResearchMethodClaimV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"id", "kind", "text", "qualification", "evidence"}, nil)
}
