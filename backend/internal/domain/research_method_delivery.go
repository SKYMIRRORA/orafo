package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

type ResearchMethodDeliveryFileV1 struct {
	Name     string `json:"name"`
	MIMEType string `json:"mimeType"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}
type ResearchMethodDeliveryDraftV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	DraftDigest   string                         `json:"draftDigest"`
	ClaimsCheck   ResearchMethodClaimsCheckV1    `json:"claimsCheck"`
	Files         []ResearchMethodDeliveryFileV1 `json:"files"`
	Digest        string                         `json:"digest"`
}
type ResearchMethodEvidenceManifestV1 struct {
	SchemaVersion      int                                 `json:"schemaVersion"`
	VerificationScope  string                              `json:"verificationScope"`
	Input              ResearchMethodInputV1               `json:"input"`
	Sources            []ResearchMethodSourceSnapshotV1    `json:"sources"`
	Claims             []ResearchMethodClaimV1             `json:"claims"`
	Reviews            []ResearchMethodClaimReviewV1       `json:"reviews"`
	Outline            ResearchMethodOutlineV1             `json:"outline"`
	OutlineReview      ResearchMethodOutlineReviewV1       `json:"outlineReview"`
	Draft              ResearchMethodDraftV1               `json:"draft"`
	DraftReview        ResearchMethodDraftReviewV1         `json:"draftReview"`
	Translations       []ResearchMethodTranslationV1       `json:"translations"`
	TranslationReviews []ResearchMethodTranslationReviewV1 `json:"translationReviews"`
}

// Public evidence contains the explicitly selected excerpt, not the complete
// author-provided source hidden behind a range selection in the input DTO.
type ResearchMethodExportSourceV1 struct {
	SourceID       string                        `json:"sourceId"`
	Label          string                        `json:"label"`
	Kind           string                        `json:"kind"`
	SnapshotDigest string                        `json:"snapshotDigest"`
	OriginalSHA256 string                        `json:"originalSha256"`
	OriginalBytes  int                           `json:"originalBytes"`
	TextSHA256     string                        `json:"textSha256"`
	Start          int                           `json:"start"`
	End            int                           `json:"end"`
	OffsetUnit     string                        `json:"offsetUnit"`
	SelectedText   string                        `json:"selectedText"`
	SelectedSHA256 string                        `json:"selectedSha256"`
	Locator        string                        `json:"locator"`
	Script         *ResearchMethodScriptSourceV1 `json:"script,omitempty"`
	Asset          *ResearchMethodAssetSourceV1  `json:"asset,omitempty"`
}

func researchEvidenceExport(m ResearchMethodEvidenceManifestV1) any {
	sources := []ResearchMethodExportSourceV1{}
	for _, s := range m.Sources {
		v := ResearchMethodExportSourceV1{SourceID: s.Source.SourceID, Label: s.Source.Label, Kind: s.Source.Kind, SnapshotDigest: s.Digest, OriginalSHA256: s.OriginalSHA256, OriginalBytes: s.OriginalBytes, TextSHA256: s.TextSHA256, Start: s.Start, End: s.End, OffsetUnit: s.OffsetUnit, SelectedText: s.Text, SelectedSHA256: s.SHA256, Script: s.Source.Script, Asset: s.Source.Asset}
		if s.Source.Provided != nil {
			v.Locator = s.Source.Provided.Locator
		}
		sources = append(sources, v)
	}
	return struct {
		SchemaVersion      int                                 `json:"schemaVersion"`
		VerificationScope  string                              `json:"verificationScope"`
		Topic              string                              `json:"topic"`
		Audience           string                              `json:"audience"`
		Goal               string                              `json:"goal"`
		Language           string                              `json:"language"`
		Constraints        string                              `json:"constraints"`
		ProtectedText      string                              `json:"protectedText"`
		NoSources          bool                                `json:"noSources"`
		Sources            []ResearchMethodExportSourceV1      `json:"sources"`
		Claims             []ResearchMethodClaimV1             `json:"claims"`
		Reviews            []ResearchMethodClaimReviewV1       `json:"reviews"`
		Outline            ResearchMethodOutlineV1             `json:"outline"`
		OutlineReview      ResearchMethodOutlineReviewV1       `json:"outlineReview"`
		Draft              ResearchMethodDraftV1               `json:"draft"`
		DraftReview        ResearchMethodDraftReviewV1         `json:"draftReview"`
		Translations       []ResearchMethodTranslationV1       `json:"translations"`
		TranslationReviews []ResearchMethodTranslationReviewV1 `json:"translationReviews"`
	}{1, m.VerificationScope, m.Input.Topic, m.Input.Audience, m.Input.Goal, m.Input.Language, m.Input.Constraints, m.Input.ProtectedText, m.Input.NoSources, sources, m.Claims, m.Reviews, m.Outline, m.OutlineReview, m.Draft, m.DraftReview, m.Translations, m.TranslationReviews}
}
func researchReadingText(d ResearchMethodDraftV1, claims []ResearchMethodClaimV1, reviews []ResearchMethodClaimReviewV1) string {
	status := map[string]string{}
	for _, r := range reviews {
		status[r.ClaimID] = r.Verdict
	}
	labels := map[string]string{"source-supported": "资料支持（作者已核对）", "conflicted": "资料冲突", "contradicted": "资料反对", "unverified": "事实待核验", "inference-reviewed": "推断（作者已核对边界）", "opinion-reviewed": "观点（作者已核对）"}
	indices := map[string]int{}
	for i, c := range claims {
		indices[c.ID] = i + 1
	}
	var out strings.Builder
	out.WriteString("资料型写作稿\n基于明确选择的资料和作者核对。系统未独立核真外部事实。\n\n")
	for _, b := range d.Text.Document.Blocks {
		out.WriteString(b.Text)
		out.WriteString("\n")
		seen := map[string]bool{}
		for _, p := range d.Claims {
			if p.Anchor.BlockID == b.ID && !seen[p.ClaimID] {
				seen[p.ClaimID] = true
				fmt.Fprintf(&out, "〔论断 %d：%s〕\n", indices[p.ClaimID], labels[status[p.ClaimID]])
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}

// This builds deterministic bytes only. A published package additionally needs
// live scope/source revalidation, actual Asset publication and an immutable
// database receipt. This return value is not a publication claim.
func CompileResearchMethodDeliveryV1(m ResearchMethodEvidenceManifestV1) (ResearchMethodDeliveryDraftV1, map[string][]byte, error) {
	out := ResearchMethodDeliveryDraftV1{SchemaVersion: 1, Kind: "research-delivery-byte-plan", Files: []ResearchMethodDeliveryFileV1{}}
	files := map[string][]byte{}
	if m.SchemaVersion != 1 || m.VerificationScope != "author-reviewed-source-support-not-independent-truth" {
		return out, nil, E("research_delivery_invalid", "交付必须明确资料支持与独立核真之间的边界")
	}
	if e := ValidateResearchMethodDraftV1(m.Draft, m.Outline, m.Claims, m.Reviews, m.Sources, m.Input); e != nil {
		return out, nil, e
	}
	if e := m.OutlineReview.Validate(m.Outline); e != nil {
		return out, nil, e
	}
	check, e := CheckResearchMethodClaimsV1(m.Claims, m.Reviews, m.Sources, m.Input.NoSources)
	if e != nil {
		return out, nil, e
	}
	out.ClaimsCheck = check
	if e = m.DraftReview.Validate(m.Draft, check); e != nil {
		return out, nil, e
	}
	expected := map[string]bool{}
	if m.Input.Deliverables.SpokenScript {
		expected["spoken-script"] = true
	}
	if m.Input.Deliverables.ShotScript {
		expected["shot-script"] = true
	}
	if m.Translations == nil || m.TranslationReviews == nil || len(m.Translations) != len(expected) || len(m.TranslationReviews) != len(expected) {
		return out, nil, E("research_delivery_incomplete", "原计划选择的脚本转译及人工核对尚未全部完成")
	}
	reviewByDigest := map[string]ResearchMethodTranslationReviewV1{}
	for _, r := range m.TranslationReviews {
		if _, ok := reviewByDigest[r.TranslationDigest]; ok {
			return out, nil, E("research_delivery_invalid", "转译核对重复")
		}
		reviewByDigest[r.TranslationDigest] = r
	}
	add := func(name, mime string, body []byte) {
		files[name] = body
		out.Files = append(out.Files, ResearchMethodDeliveryFileV1{Name: name, MIMEType: mime, Size: int64(len(body)), SHA256: ScriptHash(string(body))})
	}
	add("article-original.txt", "text/plain; charset=utf-8", []byte(ScriptText(m.Draft.Text.Document)))
	add("article-reading.txt", "text/plain; charset=utf-8", []byte(researchReadingText(m.Draft, m.Claims, m.Reviews)))
	add("article-reading.md", "text/markdown; charset=utf-8", []byte(researchReadingText(m.Draft, m.Claims, m.Reviews)))
	for _, tr := range m.Translations {
		if !expected[tr.Kind] {
			return out, nil, E("research_delivery_invalid", "转译种类重复或超出原计划")
		}
		delete(expected, tr.Kind)
		if e = tr.Validate(m.Draft, m.Input); e != nil {
			return out, nil, e
		}
		rev, ok := reviewByDigest[ResearchMethodTranslationDigestV1(tr)]
		if !ok {
			return out, nil, E("research_delivery_incomplete", "当前转译没有对应的人工核对")
		}
		if e = rev.Validate(tr); e != nil {
			return out, nil, e
		}
		delete(reviewByDigest, rev.TranslationDigest)
		add(tr.Kind+"-original.txt", "text/plain; charset=utf-8", []byte(ScriptText(tr.Text.Document)))
		// The review retains uncertainty in actual translated language; the
		// separately annotated reading copy also carries the original claim states.
		reading := ResearchMethodDraftV1{Text: tr.Text, Claims: []ResearchMethodClaimPlacementV1{}}
		for _, mapping := range tr.Mappings {
			for _, placement := range m.Draft.Claims {
				if placement.Anchor.BlockID == mapping.SourceBlockID {
					for _, target := range mapping.TargetBlockIDs {
						reading.Claims = append(reading.Claims, ResearchMethodClaimPlacementV1{ClaimID: placement.ClaimID, Anchor: ScriptAnchor{BlockID: target}})
					}
				}
			}
		}
		add(tr.Kind+"-reading.txt", "text/plain; charset=utf-8", []byte(researchReadingText(reading, m.Claims, m.Reviews)))
		raw, _ := json.MarshalIndent(tr, "", "  ")
		add(tr.Kind+".json", "application/json", append(raw, '\n'))
	}
	// Editable originals are explicitly distinct from the annotated reading copy.
	raw, _ := json.MarshalIndent(m.Draft, "", "  ")
	add("article.json", "application/json", append(raw, '\n'))
	raw, _ = json.MarshalIndent(researchEvidenceExport(m), "", "  ")
	add("evidence-manifest.json", "application/json", append(raw, '\n'))
	add("README.txt", "text/plain; charset=utf-8", []byte("article-reading 含逐段论断状态标记。article-original 与各脚本 original 保留作者保存稿原文，不含自动插入标记；阅读与复用时须同时核对 evidence-manifest。资料支持不代表外部事实已被系统核真。原资料只固定本次选区，完整原件与使用条件另受原项目权限约束。\n"))
	out.DraftDigest = ResearchMethodDraftDigestV1(m.Draft)
	raw, _ = json.Marshal(out)
	out.Digest = ScriptHash(string(raw))
	return out, files, nil
}
