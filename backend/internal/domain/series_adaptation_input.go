package domain

type SeriesAdaptationBudgetV1 struct {
	MaxTextRequests       int   `json:"maxTextRequests"`
	MaxOutputTokens       int   `json:"maxOutputTokens"`
	MaxSpeechRequests     int   `json:"maxSpeechRequests"`
	MaxASRRequests        int   `json:"maxASRRequests"`
	MaxSpeechMilliseconds int64 `json:"maxSpeechMilliseconds"`
	MaxASRMilliseconds    int64 `json:"maxASRMilliseconds"`
	MaxBoardRenders       int   `json:"maxBoardRenders"`
	MaxVideoMilliseconds  int64 `json:"maxVideoMilliseconds"`
	MaxCommands           int   `json:"maxCommands"`
	MaxRedosPerVariant    int   `json:"maxRedosPerVariant"`
	WallTimeSeconds       int   `json:"wallTimeSeconds"`
}
type SeriesAdaptationInputV1 struct {
	// Output fonts are chosen from a real renderer profile. They are separate
	// from fonts used by the original, so a flat movie never gains fake layers.
	OutputFonts    []SeriesFontProofV1      `json:"outputFonts,omitempty"`
	SchemaVersion  int                      `json:"schemaVersion"`
	Goal           string                   `json:"goal"`
	SourceLanguage string                   `json:"sourceLanguage"`
	Source         SeriesMasterSelectionV1  `json:"source"`
	Variants       []SeriesVariantSpecV1    `json:"variants"`
	Budget         SeriesAdaptationBudgetV1 `json:"budget"`
}

func (v SeriesAdaptationBudgetV1) Validate() error {
	if v.MaxTextRequests < 0 || v.MaxTextRequests > 96 || v.MaxOutputTokens < 0 || v.MaxOutputTokens > 393216 || v.MaxSpeechRequests < 0 || v.MaxSpeechRequests > 2880 || v.MaxASRRequests < 0 || v.MaxASRRequests > 2880 || v.MaxSpeechMilliseconds < 0 || v.MaxSpeechMilliseconds > 24000000 || v.MaxASRMilliseconds < 0 || v.MaxASRMilliseconds > 24000000 || v.MaxBoardRenders < 0 || v.MaxBoardRenders > 192 || v.MaxVideoMilliseconds < 0 || v.MaxVideoMilliseconds > 24000000 || v.MaxCommands < 1 || v.MaxCommands > 10000 || v.MaxRedosPerVariant < 0 || v.MaxRedosPerVariant > 4 || v.WallTimeSeconds < 60 || v.WallTimeSeconds > 604800 {
		return seriesInvalid("请逐类明确实际请求、时长、渲染和返工额度")
	}
	if (v.MaxTextRequests == 0) != (v.MaxOutputTokens == 0) || (v.MaxSpeechRequests == 0) != (v.MaxSpeechMilliseconds == 0) || (v.MaxASRRequests == 0) != (v.MaxASRMilliseconds == 0) {
		return seriesInvalid("请求次数与对应内容额度需同时明确；不同单位不会相加")
	}
	return nil
}
func (v SeriesAdaptationInputV1) Validate() error {
	if e := ValidateSeriesOutputFontsV1(v.OutputFonts); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || !seriesText(v.Goal, 1, 4000) || !seriesText(v.SourceLanguage, 1, 32) {
		return seriesInvalid("请明确本次适配目标和原件语言")
	}
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if e := ValidateSeriesMatrixV1(v.Variants); e != nil {
		return e
	}
	if e := v.Budget.Validate(); e != nil {
		return e
	}
	var milliseconds int64
	boards := 0
	for _, s := range v.Variants {
		if s.Kind == "video" {
			milliseconds += s.DurationMS
			if s.AudioPolicy == "dub" && (v.Budget.MaxSpeechRequests == 0 || v.Budget.MaxASRRequests == 0) {
				return seriesInvalid("配音版需明确实际配音与对齐额度")
			}
		} else {
			boards++
		}
	}
	if v.Budget.MaxVideoMilliseconds < milliseconds || v.Budget.MaxBoardRenders < boards {
		return seriesInvalid("实际渲染额度未覆盖本次明确纳入的版本")
	}
	return nil
}
func (v *SeriesAdaptationBudgetV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAdaptationBudgetV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"maxTextRequests", "maxOutputTokens", "maxSpeechRequests", "maxASRRequests", "maxSpeechMilliseconds", "maxASRMilliseconds", "maxBoardRenders", "maxVideoMilliseconds", "maxCommands", "maxRedosPerVariant", "wallTimeSeconds"}, nil); e != nil {
		return e
	}
	*v = SeriesAdaptationBudgetV1(p)
	return v.Validate()
}
func (v *SeriesAdaptationInputV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAdaptationInputV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"schemaVersion", "goal", "sourceLanguage", "source", "variants", "budget"}, []string{"outputFonts"}); e != nil {
		return e
	}
	*v = SeriesAdaptationInputV1(p)
	return v.Validate()
}
