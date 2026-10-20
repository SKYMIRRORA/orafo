package domain

import "sort"

func (v *SeriesFontProofV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesFontProofV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"fontId", "sha256"}, nil); e != nil {
		return e
	}
	*v = SeriesFontProofV1(p)
	if !seriesText(v.FontID, 1, 128) || !ValidSHA256(v.SHA256) {
		return seriesInvalid("字体的固定身份与文件摘要不完整")
	}
	return nil
}

// A chosen output font is part of the admitted input, not a declaration that
// the original video contains editable text or this font. Admission verifies
// these hashes against the actual local renderer; rendering verifies again.
func ValidateSeriesOutputFontsV1(v []SeriesFontProofV1) error {
	if len(v) > 16 {
		return seriesInvalid("本次输出字体过多，请明确所需字体")
	}
	last := ""
	for _, f := range v {
		if f.FontID <= last || !seriesText(f.FontID, 1, 128) || !ValidSHA256(f.SHA256) {
			return seriesInvalid("输出字体须唯一，并绑定已读取的实际字体版本")
		}
		last = f.FontID
	}
	return nil
}

func SeriesPlanFontsV1(plan SeriesAdaptationInitialPlanV1) ([]SeriesFontProofV1, error) {
	if e := ValidateSeriesOutputFontsV1(plan.Input.OutputFonts); e != nil {
		return nil, e
	}
	byID := map[string]string{}
	for _, list := range [][]SeriesFontProofV1{plan.Master.Fonts, plan.Input.OutputFonts} {
		for _, f := range list {
			if old := byID[f.FontID]; old != "" && old != f.SHA256 {
				return nil, seriesInvalid("同一字体的原件与输出版本不同，请核对实际文件")
			}
			byID[f.FontID] = f.SHA256
		}
	}
	out := make([]SeriesFontProofV1, 0, len(byID))
	for id, hash := range byID {
		out = append(out, SeriesFontProofV1{FontID: id, SHA256: hash})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FontID < out[j].FontID })
	return out, nil
}
