package domain

import (
	"encoding/json"
	"strconv"
	"unicode/utf8"
)

// The provider proposes only text. It cannot assert human review, choose new
// sources, change the variant specification, or assign production identities.
type SeriesTranslationSegmentV1 struct {
	SourceIDs []string `json:"sourceIds"`
	Texts     []string `json:"texts"`
}
type SeriesTranslationOutputV1 struct {
	SchemaVersion int                          `json:"schemaVersion"`
	Segments      []SeriesTranslationSegmentV1 `json:"segments"`
}
type SeriesTranslationProposalV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	OperationID   string                  `json:"operationId"`
	VariantKey    string                  `json:"variantKey"`
	MasterDigest  string                  `json:"masterDigest"`
	OutputSHA256  string                  `json:"outputSHA256"`
	TargetText    []SeriesTextUnitV1      `json:"targetText"`
	Alignment     []SeriesAlignmentLinkV1 `json:"alignment"`
	Digest        string                  `json:"digest"`
}

func (v *SeriesTranslationSegmentV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTranslationSegmentV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"sourceIds", "texts"}, nil); e != nil {
		return e
	}
	*v = SeriesTranslationSegmentV1(p)
	return nil
}
func (v *SeriesTranslationOutputV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTranslationOutputV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"schemaVersion", "segments"}, nil); e != nil {
		return e
	}
	*v = SeriesTranslationOutputV1(p)
	return nil
}

// Compile from complete actual provider bytes, never a repaired JSON fragment.
// Every source unit appears exactly once, in source order; a multi-source group
// may merge adjacent paragraphs, but silent omission/reordering is not allowed.
// The author can later make explicit tradeoffs in the existing variant editor.
func CompileSeriesTranslationProposalV1(operationID, variantKey, masterDigest string, source []SeriesTextUnitV1, protections []SeriesLiteralProtectionV1, raw []byte) (SeriesTranslationProposalV1, error) {
	var out SeriesTranslationProposalV1
	if !ValidProjectRecipeID(operationID) || !ValidProjectRecipeID(variantKey) || !ValidSHA256(masterDigest) || len(raw) == 0 || len(raw) > 512000 || !utf8.Valid(raw) {
		return out, seriesInvalid("原翻译输出或固定身份不完整")
	}
	if _, e := seriesUnitMap(source); e != nil {
		return out, e
	}
	var response SeriesTranslationOutputV1
	if e := json.Unmarshal(raw, &response); e != nil {
		return out, seriesInvalid("原输出未形成完整可核对译稿，原结果保留")
	}
	if response.SchemaVersion != 1 || len(response.Segments) < 1 || len(response.Segments) > 480 {
		return out, seriesInvalid("原译稿的完整段落数量无效，不会截断")
	}
	out = SeriesTranslationProposalV1{SchemaVersion: 1, OperationID: operationID, VariantKey: variantKey, MasterDigest: masterDigest, OutputSHA256: ScriptHash(string(raw)), TargetText: []SeriesTextUnitV1{}, Alignment: []SeriesAlignmentLinkV1{}}
	index := 0
	for n, segment := range response.Segments {
		if len(segment.SourceIDs) < 1 || len(segment.SourceIDs) > 480 || len(segment.Texts) < 1 || len(out.TargetText)+len(segment.Texts) > 480 {
			return SeriesTranslationProposalV1{}, seriesInvalid("每段译稿都须明确完整原文与非空文字")
		}
		refs := []SeriesUnitRefV1{}
		for _, id := range segment.SourceIDs {
			if index >= len(source) || source[index].ID != id {
				return SeriesTranslationProposalV1{}, seriesInvalid("译稿遗漏、重复、重排或引用了本次以外的原文")
			}
			u := source[index]
			refs = append(refs, SeriesUnitRefV1{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256})
			index++
		}
		targets := []SeriesUnitRefV1{}
		for k, text := range segment.Texts {
			if !seriesText(text, 1, 8000) {
				return SeriesTranslationProposalV1{}, seriesInvalid("译文每段须保留完整非空内容")
			}
			id := SeriesAdaptationDerivedIDV1(operationID, "translation-unit", strconv.Itoa(n)+":"+strconv.Itoa(k))
			u := SeriesTextUnitV1{ID: id, Revision: 1, Text: text, TextSHA256: ScriptHash(text)}
			out.TargetText = append(out.TargetText, u)
			targets = append(targets, SeriesUnitRefV1{ID: id, Revision: 1, TextSHA256: u.TextSHA256})
		}
		out.Alignment = append(out.Alignment, SeriesAlignmentLinkV1{ID: SeriesAdaptationDerivedIDV1(operationID, "translation-map", strconv.Itoa(n)), Source: refs, Target: targets, MeaningConfirmed: false})
	}
	if index != len(source) {
		return SeriesTranslationProposalV1{}, seriesInvalid("原译稿缺少后续内容，不能作为完整候选")
	}
	if e := CheckSeriesLiteralProtectionsV1(source, out.TargetText, out.Alignment, protections); e != nil {
		return SeriesTranslationProposalV1{}, e
	}
	b, e := json.Marshal(out)
	if e != nil {
		return SeriesTranslationProposalV1{}, e
	}
	out.Digest = ScriptHash(string(b))
	return out, nil
}
