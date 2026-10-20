package domain

import (
	"encoding/json"
	"reflect"
	"sort"
)

type SeriesOmittedUnitV1 struct {
	Unit      SeriesUnitRefV1 `json:"unit"`
	Reason    string          `json:"reason"`
	Confirmed bool            `json:"confirmed"`
}
type SeriesPieceVisualV1 struct {
	PieceID string     `json:"pieceId"`
	Visual  ClipVisual `json:"visual"`
}
type SeriesCaptionPlacementV1 struct {
	UnitID string            `json:"unitId"`
	Range  SeriesTimeRangeV1 `json:"range"`
}
type SeriesVariantDraftV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	VariantKey    string                     `json:"variantKey"`
	MasterDigest  string                     `json:"masterDigest"`
	TargetText    []SeriesTextUnitV1         `json:"targetText"`
	Alignment     []SeriesAlignmentLinkV1    `json:"alignment"`
	Omitted       []SeriesOmittedUnitV1      `json:"omitted"`
	Pieces        []SeriesTimePieceV1        `json:"pieces"`
	Visuals       []SeriesPieceVisualV1      `json:"visuals"`
	Board         *SeriesDesignDocumentV1    `json:"board,omitempty"`
	FrameTick     *int64                     `json:"frameTick,omitempty"`
	FrameVisual   *ClipVisual                `json:"frameVisual,omitempty"`
	Captions      []SeriesCaptionPlacementV1 `json:"captions"`
	CaptionStyle  *CaptionStyle              `json:"captionStyle,omitempty"`
	// Human observation is a decision, not an automatic OCR/localization claim.
	EmbeddedText           string `json:"embeddedText"`
	EmbeddedTextConfirmed  bool   `json:"embeddedTextConfirmed"`
	AudioTradeoffConfirmed bool   `json:"audioTradeoffConfirmed"`
	// This acknowledges retained source-language pixels, never their translation.
	BilingualTradeoffConfirmed bool `json:"bilingualTradeoffConfirmed,omitempty"`
	// Optional author choice when the frozen specification did not require captions.
	AdditionalCaptions bool `json:"additionalCaptions,omitempty"`
}
type SeriesVariantPlanCheckV1 struct {
	SchemaVersion           int      `json:"schemaVersion"`
	VariantKey              string   `json:"variantKey"`
	PlanDigest              string   `json:"planDigest"`
	ProtectionDigest        string   `json:"protectionDigest"`
	GeometryChecked         bool     `json:"geometryChecked"`
	TextMeasurementRequired bool     `json:"textMeasurementRequired"`
	HumanReviewRequired     []string `json:"humanReviewRequired"`
	ReadyForSample          bool     `json:"readyForSample"`
}

// The frame is a future local-render output, not an arbitrary asset supplied by
// the client. Its complete source selection determines a different immutable
// identity whenever the timestamp, crop or output geometry changes.
func SeriesFrameAssetIdentityV1(plan SeriesAdaptationInitialPlanV1, draft SeriesVariantDraftV1, spec SeriesVariantSpecV1) (string, error) {
	if draft.FrameTick == nil || draft.FrameVisual == nil || spec.Kind == "video" || draft.VariantKey != spec.Key || draft.MasterDigest != plan.MasterDigest {
		return "", seriesInvalid("取帧计划尚未完整固定")
	}
	raw, e := json.Marshal(struct {
		Master        string
		Tick          int64
		Visual        ClipVisual
		Width, Height int
	}{plan.MasterDigest, *draft.FrameTick, *draft.FrameVisual, spec.Width, spec.Height})
	if e != nil {
		return "", e
	}
	return SeriesAdaptationDerivedIDV1(plan.InvocationID, "frame-asset", spec.Key+":"+ScriptHash(string(raw))), nil
}

func (v *SeriesOmittedUnitV1) UnmarshalJSON(b []byte) error {
	type plain SeriesOmittedUnitV1
	var p plain
	if e := seriesJSON(b, &p, []string{"unit", "reason", "confirmed"}, nil); e != nil {
		return e
	}
	*v = SeriesOmittedUnitV1(p)
	return nil
}
func (v *SeriesPieceVisualV1) UnmarshalJSON(b []byte) error {
	type plain SeriesPieceVisualV1
	var p plain
	if e := seriesJSON(b, &p, []string{"pieceId", "visual"}, nil); e != nil {
		return e
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	var raw any
	if e := json.Unmarshal(m["visual"], &raw); e != nil {
		return e
	}
	if _, e := ClipVisualFrom(raw); e != nil {
		return e
	}
	*v = SeriesPieceVisualV1(p)
	return nil
}
func (v *SeriesCaptionPlacementV1) UnmarshalJSON(b []byte) error {
	type plain SeriesCaptionPlacementV1
	var p plain
	if e := seriesJSON(b, &p, []string{"unitId", "range"}, nil); e != nil {
		return e
	}
	*v = SeriesCaptionPlacementV1(p)
	return nil
}
func (v *SeriesVariantDraftV1) UnmarshalJSON(b []byte) error {
	type plain SeriesVariantDraftV1
	var p plain
	if e := seriesJSON(b, &p, []string{"schemaVersion", "variantKey", "masterDigest", "targetText", "alignment", "omitted", "pieces", "visuals", "captions", "embeddedText", "embeddedTextConfirmed", "audioTradeoffConfirmed"}, []string{"board", "frameTick", "frameVisual", "captionStyle", "bilingualTradeoffConfirmed", "additionalCaptions"}); e != nil {
		return e
	}
	var m map[string]json.RawMessage
	if e := json.Unmarshal(b, &m); e != nil {
		return e
	}
	if p.FrameVisual != nil {
		var x any
		if e := json.Unmarshal(m["frameVisual"], &x); e != nil {
			return e
		}
		if _, e := ClipVisualFrom(x); e != nil {
			return e
		}
	}
	if p.CaptionStyle != nil {
		var x any
		if e := json.Unmarshal(m["captionStyle"], &x); e != nil {
			return e
		}
		if _, e := CaptionStyleFrom(x); e != nil {
			return e
		}
	}
	*v = SeriesVariantDraftV1(p)
	return nil
}

func CheckSeriesVariantPlanV1(plan SeriesAdaptationInitialPlanV1, rules []SeriesProtectionV1, draft SeriesVariantDraftV1) (SeriesVariantPlanCheckV1, error) {
	out := SeriesVariantPlanCheckV1{SchemaVersion: 1, VariantKey: draft.VariantKey, HumanReviewRequired: []string{}}
	exactPlan, e := CompileSeriesAdaptationInitialPlanV1(plan.InvocationID, plan.Input, plan.Master, plan.MaxConcurrent)
	if e != nil || !reflect.DeepEqual(plan, exactPlan) {
		return out, seriesInvalid("原适配计划已无法完整核验")
	}
	if e := ValidateSeriesProtectionsV1(plan, rules); e != nil {
		return out, e
	}
	masterDigest, e := SeriesMasterDigestV1(plan.Master)
	if e != nil {
		return out, e
	}
	if draft.SchemaVersion != 1 || draft.MasterDigest != masterDigest || draft.MasterDigest != plan.MasterDigest {
		return out, seriesInvalid("本版没有绑定完整固定主作品")
	}
	var spec *SeriesVariantSpecV1
	for i := range plan.Input.Variants {
		if plan.Input.Variants[i].Key == draft.VariantKey {
			spec = &plan.Input.Variants[i]
			break
		}
	}
	if spec == nil {
		return out, seriesInvalid("该版本没有纳入本次制作")
	}
	if draft.TargetText == nil || draft.Alignment == nil || draft.Omitted == nil || draft.Pieces == nil || draft.Visuals == nil || draft.Captions == nil {
		return out, seriesInvalid("请明确空集合，不能遗漏适配内容")
	}
	if len(draft.TargetText) > 480 || len(draft.Alignment) > 480 || len(draft.Omitted) > 480 || len(draft.Captions) > 480 {
		return out, seriesInvalid("实际适配内容超过上限，不会截断")
	}
	source := []SeriesTextUnitV1{}
	sourceByID := map[string]SeriesTextUnitV1{}
	for _, s := range plan.TextUnits {
		source = append(source, s.Unit)
		sourceByID[s.Unit.ID] = s.Unit
	}
	targets := map[string]SeriesTextUnitV1{}
	for _, t := range draft.TargetText {
		if e = t.Validate(); e != nil {
			return out, e
		}
		if _, ok := targets[t.ID]; ok {
			return out, seriesInvalid("本版文字身份重复")
		}
		targets[t.ID] = t
	}
	usedSource := map[string]bool{}
	if len(source) > 0 && len(draft.TargetText) > 0 {
		a, e := CheckSeriesAlignmentV1(source, draft.TargetText, draft.Alignment)
		if e != nil {
			return out, e
		}
		out.HumanReviewRequired = append(out.HumanReviewRequired, a.NeedsReview...)
		out.HumanReviewRequired = append(out.HumanReviewRequired, a.UnmappedTargets...)
		for _, link := range draft.Alignment {
			for _, ref := range link.Source {
				u, ok := sourceByID[ref.ID]
				if !ok || !ref.matches(u) {
					return out, seriesInvalid("源文对应引用了旧修订或其他来源")
				}
				usedSource[ref.ID] = true
			}
		}
	} else if len(draft.TargetText) > 0 || len(draft.Alignment) > 0 {
		return out, seriesInvalid("扁平原片缺少可核对原文，请先补齐实际文稿来源")
	}
	omitted := map[string]bool{}
	for _, o := range draft.Omitted {
		u, ok := sourceByID[o.Unit.ID]
		if !ok || !o.Unit.matches(u) || omitted[u.ID] || usedSource[u.ID] || !seriesText(o.Reason, 1, 1000) {
			return out, seriesInvalid("删除内容必须逐项绑定原文并给出明确理由")
		}
		omitted[u.ID] = true
		if !o.Confirmed {
			out.HumanReviewRequired = append(out.HumanReviewRequired, o.Unit.ID)
		}
	}
	for id := range sourceByID {
		if !usedSource[id] && !omitted[id] {
			out.HumanReviewRequired = append(out.HumanReviewRequired, id)
		}
	}
	width, height, masterRange, e := SeriesMasterVisualV1(plan.Master)
	if e != nil {
		return out, e
	}
	if draft.AdditionalCaptions && (spec.Kind != "video" || spec.CaptionLanguage != "") {
		return out, seriesInvalid("补充字幕仅适用于原规格未要求字幕的视频版")
	}
	captionLanguage := SeriesVariantCaptionLanguageV1(*spec, draft)
	switch draft.EmbeddedText {
	case "editable-only":
		if plan.Master.Design == nil {
			return out, seriesInvalid("仅可编辑文字的声明需要真实分层原设计")
		}
	case "none-observed":
		if plan.Master.Design != nil {
			return out, seriesInvalid("分层原设计应逐层核对文字")
		}
	case "preserve-original":
		if spec.TextLanguage != plan.Input.SourceLanguage {
			return out, seriesInvalid("保留画内原文字时不能宣称已更换全部画内语言")
		}
	case "preserve-bilingual":
		if plan.Master.Design != nil || spec.TextLanguage == plan.Input.SourceLanguage || len(draft.TargetText) == 0 || (spec.Kind == "video" && spec.AudioPolicy != "dub" && captionLanguage != spec.TextLanguage) {
			return out, seriesInvalid("双语保留需要固定原画面与明确的本版新增语言内容")
		}
		if !draft.BilingualTradeoffConfirmed {
			out.HumanReviewRequired = append(out.HumanReviewRequired, "bilingual-tradeoff")
		}
	default:
		return out, seriesInvalid("请明确画内原文字保留或实际核对结果")
	}
	if !draft.EmbeddedTextConfirmed {
		out.HumanReviewRequired = append(out.HumanReviewRequired, "embedded-text")
	}
	if spec.Kind == "video" {
		if plan.Master.Design != nil || draft.Board != nil || draft.FrameTick != nil || draft.FrameVisual != nil {
			return out, seriesInvalid("视频版需要明确固定原片段，不能把画板伪作已成片")
		}
		if e = ValidateSeriesTimeMapV1(masterRange, spec.DurationMS, draft.Pieces); e != nil {
			return out, e
		}
		if len(draft.Visuals) != len(draft.Pieces) {
			return out, seriesInvalid("每个实际片段都需要自己的构图")
		}
		seen := map[string]bool{}
		for _, v := range draft.Visuals {
			found := false
			for _, p := range draft.Pieces {
				found = found || p.ID == v.PieceID
			}
			if !found || seen[v.PieceID] {
				return out, seriesInvalid("构图片段重复或不属于本版")
			}
			seen[v.PieceID] = true
			if _, e = ResolveClipVisualGeometry(v.Visual, width, height, spec.Width, spec.Height); e != nil {
				return out, e
			}
		}
		placed := map[string]bool{}
		for _, c := range draft.Captions {
			if _, ok := targets[c.UnitID]; !ok || placed[c.UnitID] || seriesSourceRange(c.Range) != nil || c.Range.EndTick > spec.DurationMS {
				return out, seriesInvalid("本版字幕时点没有唯一覆盖明确译文")
			}
			placed[c.UnitID] = true
		}
		if captionLanguage != "" {
			if len(targets) == 0 {
				out.HumanReviewRequired = append(out.HumanReviewRequired, "caption-text")
			}
			for _, unit := range draft.TargetText {
				if !placed[unit.ID] {
					out.HumanReviewRequired = append(out.HumanReviewRequired, "caption-time:"+unit.ID)
				}
			}
		}
		if len(draft.Captions) > 0 {
			if captionLanguage == "" || draft.CaptionStyle == nil || draft.CaptionStyle.Validate() != nil {
				return out, seriesInvalid("字幕需明确语言、完整样式与时间")
			}
			out.TextMeasurementRequired = true
		} else if draft.CaptionStyle != nil {
			return out, seriesInvalid("没有实际字幕的版本不应携带虚假样式")
		}
		if spec.AudioPolicy != "preserve" && !draft.AudioTradeoffConfirmed {
			out.HumanReviewRequired = append(out.HumanReviewRequired, "audio-tradeoff")
		}
	} else {
		if len(draft.Pieces) > 0 || len(draft.Visuals) > 0 || len(draft.Captions) > 0 || draft.CaptionStyle != nil || draft.AudioTradeoffConfirmed {
			return out, seriesInvalid("静态版不能携带视频或声音时间线")
		}
		if draft.Board == nil || draft.Board.Validate() != nil || draft.Board.Width != spec.Width || draft.Board.Height != spec.Height {
			return out, seriesInvalid("本版需要完整可编辑画板")
		}
		frameAsset := ""
		if plan.Master.Design != nil {
			if draft.FrameTick != nil || draft.FrameVisual != nil {
				return out, seriesInvalid("已有画板不使用虚构视频取帧")
			}
		} else {
			if draft.FrameTick == nil || draft.FrameVisual == nil || *draft.FrameTick < masterRange.StartTick || *draft.FrameTick >= masterRange.EndTick {
				return out, seriesInvalid("封面需要明确实际取帧位置")
			}
			if _, e = ResolveClipVisualGeometry(*draft.FrameVisual, width, height, spec.Width, spec.Height); e != nil {
				return out, e
			}
			frameAsset, e = SeriesFrameAssetIdentityV1(plan, draft, *spec)
			if e != nil {
				return out, e
			}
		}
		if e = CheckSeriesBoardSafeAreaV1(*draft.Board, *spec); e != nil {
			return out, e
		}
		{
			actualText := map[string]bool{}
			assets := map[string]bool{}
			fonts := map[string]bool{}
			for _, a := range plan.Master.Assets {
				if a.Proof.Image != nil {
					assets[a.Pin.AssetID] = true
				}
			}
			availableFonts, e := SeriesPlanFontsV1(plan)
			if e != nil {
				return out, e
			}
			for _, f := range availableFonts {
				fonts[f.FontID] = true
			}
			if frameAsset != "" {
				assets[frameAsset] = true
			}
			frameFound := frameAsset == ""
			for _, l := range draft.Board.Elements {
				if l.Type == "image" && l.AssetID == frameAsset {
					if frameFound || l.ID != SeriesAdaptationDerivedIDV1(plan.InvocationID, "frame-layer", spec.Key) || l.X != 0 || l.Y != 0 || l.Width != float64(spec.Width) || l.Height != float64(spec.Height) || l.Opacity != 1 || l.Hidden {
						return out, seriesInvalid("本版取帧背景须完整保存，不可绕过已核对构图")
					}
					frameFound = true
				}
				if l.Type == "text" {
					t, ok := targets[l.ID]
					if !ok || t.Text != l.Text || l.Hidden || !fonts[l.FontFamily] || l.FontSize < float64(spec.SafeArea.MinFontPixels) {
						return out, seriesInvalid("可编辑文字、固定字体或最小字号不一致")
					}
					actualText[l.ID] = true
					out.TextMeasurementRequired = true
				} else if l.Type == "image" && !assets[l.AssetID] {
					return out, seriesInvalid("本版图片不属于本次固定原件")
				}
			}
			if len(actualText) != len(targets) {
				return out, seriesInvalid("本版存在未进入画板的文字")
			}
			if !frameFound {
				return out, seriesInvalid("本版缺少实际原片取帧图层")
			}
		}
	}
	for _, rule := range rules {
		applies := false
		for _, k := range rule.VariantKeys {
			applies = applies || k == spec.Key
		}
		if !applies {
			continue
		}
		switch rule.Kind {
		case "literal-text":
			if e = CheckSeriesLiteralProtectionsV1(source, draft.TargetText, draft.Alignment, []SeriesLiteralProtectionV1{*rule.Literal}); e != nil {
				return out, e
			}
		case "source-interval":
			if e = CheckSeriesProtectedIntervalsV1(masterRange, spec.DurationMS, draft.Pieces, []SeriesTimeRangeV1{*rule.Interval}); e != nil {
				return out, e
			}
		case "source-region":
			if spec.Kind == "video" {
				if e = CheckSeriesProtectedIntervalsV1(masterRange, spec.DurationMS, draft.Pieces, []SeriesTimeRangeV1{rule.Region.Range}); e != nil {
					return out, e
				}
				for _, p := range draft.Pieces {
					if p.Source.EndTick <= rule.Region.Range.StartTick || p.Source.StartTick >= rule.Region.Range.EndTick {
						continue
					}
					for _, v := range draft.Visuals {
						if v.PieceID == p.ID {
							if e = CheckSeriesRegionGeometryV1(rule.Region.Rect, v.Visual, width, height, spec.Width, spec.Height); e != nil {
								return out, e
							}
						}
					}
				}
			} else {
				if draft.FrameTick == nil || *draft.FrameTick < rule.Region.Range.StartTick || *draft.FrameTick >= rule.Region.Range.EndTick {
					return out, seriesInvalid("封面取帧不包含本版要求的原画面")
				}
				if e = CheckSeriesRegionGeometryV1(rule.Region.Rect, *draft.FrameVisual, width, height, spec.Width, spec.Height); e != nil {
					return out, e
				}
			}
		case "editable-layer":
			var original, actual *SeriesDesignLayerV1
			for i := range plan.Master.Design.Properties.Elements {
				l := &plan.Master.Design.Properties.Elements[i]
				if l.ID == rule.Layer.LayerID {
					original = l
				}
			}
			for i := range draft.Board.Elements {
				l := &draft.Board.Elements[i]
				if l.ID == rule.Layer.LayerID {
					actual = l
				}
			}
			if original == nil || actual == nil {
				return out, seriesInvalid("受保护原图层被移除")
			}
			if e = CheckSeriesProtectedLayerV1(*original, *actual, rule.Layer.Bounds); e != nil {
				return out, e
			}
			if e = CheckSeriesProtectedLayerVisibilityV1(*draft.Board, actual.ID); e != nil {
				return out, e
			}
		}
	}
	// Round-trip through the strict DTO before hashing prevents hidden fields or
	// null collection shortcuts from producing an apparently confirmed plan.
	raw, e := json.Marshal(draft)
	var exact SeriesVariantDraftV1
	if e != nil || json.Unmarshal(raw, &exact) != nil || !reflect.DeepEqual(draft, exact) {
		return out, seriesInvalid("本版完整计划无法稳定往返")
	}
	protections, _ := json.Marshal(rules)
	out.ProtectionDigest = ScriptHash(string(protections))
	out.PlanDigest = ScriptHash(string(raw))
	sort.Strings(out.HumanReviewRequired)
	out.GeometryChecked = true
	out.ReadyForSample = len(out.HumanReviewRequired) == 0
	return out, nil
}

// A fixed requirement always wins. Optional additions follow the already fixed
// target-text language; they never mutate the original matrix or source pixels.
func SeriesVariantCaptionLanguageV1(spec SeriesVariantSpecV1, draft SeriesVariantDraftV1) string {
	if spec.Kind != "video" {
		return ""
	}
	if spec.CaptionLanguage != "" {
		return spec.CaptionLanguage
	}
	if draft.AdditionalCaptions {
		return spec.TextLanguage
	}
	return ""
}
