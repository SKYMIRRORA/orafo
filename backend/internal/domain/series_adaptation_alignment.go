package domain

import (
	"encoding/json"
	"sort"
	"strings"
)

type SeriesTextUnitV1 struct {
	ID         string `json:"id"`
	Revision   int64  `json:"revision"`
	Text       string `json:"text"`
	TextSHA256 string `json:"textSHA256"`
}
type SeriesUnitRefV1 struct {
	ID         string `json:"id"`
	Revision   int64  `json:"revision"`
	TextSHA256 string `json:"textSHA256"`
}
type SeriesAlignmentLinkV1 struct {
	ID     string            `json:"id"`
	Source []SeriesUnitRefV1 `json:"source"`
	Target []SeriesUnitRefV1 `json:"target"`
	// This is an explicit human decision over these exact revisions, never a
	// model's quality score or the result of clicking the audio play button.
	MeaningConfirmed bool `json:"meaningConfirmed"`
}
type SeriesAlignmentCheckV1 struct {
	Ready           bool     `json:"ready"`
	NeedsReview     []string `json:"needsReview"`
	UnmappedTargets []string `json:"unmappedTargets"`
	Digest          string   `json:"digest"`
}

func (v SeriesTextUnitV1) Validate() error {
	if !ValidProjectRecipeID(v.ID) || v.Revision < 1 || !seriesText(v.Text, 1, 8000) || v.TextSHA256 != ScriptHash(v.Text) {
		return seriesInvalid("文字单元的原身份、修订或完整正文不一致")
	}
	return nil
}
func (v SeriesUnitRefV1) matches(u SeriesTextUnitV1) bool {
	return v.ID == u.ID && v.Revision == u.Revision && v.TextSHA256 == u.TextSHA256
}
func seriesUnitMap(v []SeriesTextUnitV1) (map[string]SeriesTextUnitV1, error) {
	if len(v) < 1 || len(v) > 480 {
		return nil, seriesInvalid("请明确1至480个完整文字单元；不会截断")
	}
	out := map[string]SeriesTextUnitV1{}
	for _, u := range v {
		if e := u.Validate(); e != nil {
			return nil, e
		}
		if _, ok := out[u.ID]; ok {
			return nil, seriesInvalid("文字单元身份重复")
		}
		out[u.ID] = u
	}
	return out, nil
}
func CheckSeriesAlignmentV1(source, target []SeriesTextUnitV1, links []SeriesAlignmentLinkV1) (SeriesAlignmentCheckV1, error) {
	out := SeriesAlignmentCheckV1{NeedsReview: []string{}, UnmappedTargets: []string{}}
	s, e := seriesUnitMap(source)
	if e != nil {
		return out, e
	}
	t, e := seriesUnitMap(target)
	if e != nil {
		return out, e
	}
	if len(links) > 480 {
		return out, seriesInvalid("文字对应数量过多")
	}
	seen := map[string]bool{}
	assigned := map[string]bool{}
	for _, l := range links {
		if !ValidProjectRecipeID(l.ID) || seen[l.ID] || len(l.Source) < 1 || len(l.Target) < 1 {
			return out, seriesInvalid("请明确一组完整的源文与译文对应")
		}
		seen[l.ID] = true
		current := l.MeaningConfirmed
		local := map[string]bool{}
		for _, r := range l.Source {
			if !ValidProjectRecipeID(r.ID) || r.Revision < 1 || !ValidSHA256(r.TextSHA256) || local[r.ID] {
				return out, seriesInvalid("源文对应身份重复或无效")
			}
			local[r.ID] = true
			u, ok := s[r.ID]
			if !ok || !r.matches(u) {
				current = false
			}
		}
		local = map[string]bool{}
		for _, r := range l.Target {
			if !ValidProjectRecipeID(r.ID) || r.Revision < 1 || !ValidSHA256(r.TextSHA256) || local[r.ID] || assigned[r.ID] {
				return out, seriesInvalid("译文不能被重复的不同对应组覆盖")
			}
			local[r.ID] = true
			u, ok := t[r.ID]
			if !ok {
				return out, seriesInvalid("对应组引用了不存在的本版文字")
			}
			assigned[r.ID] = true
			if !r.matches(u) {
				current = false
			}
		}
		if !current {
			out.NeedsReview = append(out.NeedsReview, l.ID)
		}
	}
	for _, u := range target {
		if !assigned[u.ID] {
			out.UnmappedTargets = append(out.UnmappedTargets, u.ID)
		}
	}
	sort.Strings(out.NeedsReview)
	sort.Strings(out.UnmappedTargets)
	out.Ready = len(out.NeedsReview) == 0 && len(out.UnmappedTargets) == 0
	raw, e := json.Marshal(struct {
		Source, Target []SeriesTextUnitV1
		Links          []SeriesAlignmentLinkV1
		Check          SeriesAlignmentCheckV1
	}{source, target, links, out})
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	return out, nil
}

// A literal term is not proof of semantic faithfulness. This check only proves
// that an explicitly immutable brand token is preserved in each mapped group;
// meaning, names, facts and cultural choices still require the human receipt.
type SeriesLiteralProtectionV1 struct {
	ID           string `json:"id"`
	SourceUnitID string `json:"sourceUnitId"`
	Literal      string `json:"literal"`
}

// Check each actual mapped group. A protected token in an unrelated sentence
// cannot compensate for deleting it from the translated source group.
func CheckSeriesLiteralProtectionsV1(source, target []SeriesTextUnitV1, links []SeriesAlignmentLinkV1, rules []SeriesLiteralProtectionV1) error {
	src, e := seriesUnitMap(source)
	if e != nil {
		return e
	}
	dst, e := seriesUnitMap(target)
	if e != nil {
		return e
	}
	if len(rules) > 480 {
		return seriesInvalid("本次保护项过多")
	}
	seen := map[string]bool{}
	for _, rule := range rules {
		u, ok := src[rule.SourceUnitID]
		if !ValidProjectRecipeID(rule.ID) || seen[rule.ID] || !ok || !seriesText(rule.Literal, 1, 2000) || !strings.Contains(u.Text, rule.Literal) {
			return seriesInvalid("保护字串必须来自明确固定的原文单元")
		}
		seen[rule.ID] = true
		mapped := false
		for _, link := range links {
			uses := false
			for _, r := range link.Source {
				if r.ID == rule.SourceUnitID {
					if !r.matches(u) {
						return E("series_protection_conflict", "原文版本已变化，请重新核对保护项")
					}
					uses = true
				}
			}
			if !uses {
				continue
			}
			mapped = true
			var text strings.Builder
			for _, ref := range link.Target {
				v, ok := dst[ref.ID]
				if !ok || !ref.matches(v) {
					return E("series_protection_conflict", "本版文字已变化，请重新核对保护项")
				}
				text.WriteString(v.Text)
				text.WriteByte('\n')
			}
			if !strings.Contains(text.String(), rule.Literal) {
				return E("series_protection_conflict", "此源译文组删除或改写了必须保留的原字串")
			}
		}
		if !mapped {
			return E("series_protection_conflict", "本版省略了必须保留的原文字单元")
		}
	}
	return nil
}

func (v *SeriesTextUnitV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTextUnitV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "revision", "text", "textSHA256"}, nil); e != nil {
		return e
	}
	*v = SeriesTextUnitV1(p)
	return v.Validate()
}
func (v *SeriesUnitRefV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesUnitRefV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "revision", "textSHA256"}, nil); e != nil {
		return e
	}
	*v = SeriesUnitRefV1(p)
	return nil
}
func (v *SeriesAlignmentLinkV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAlignmentLinkV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "source", "target", "meaningConfirmed"}, nil); e != nil {
		return e
	}
	*v = SeriesAlignmentLinkV1(p)
	return nil
}
