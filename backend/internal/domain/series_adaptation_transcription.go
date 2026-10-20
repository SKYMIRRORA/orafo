package domain

type SeriesTranscribeSentenceV1 struct {
	OperationID     string `json:"operationId"`
	SegmentID       string `json:"segmentId"`
	TakeID          string `json:"takeId"`
	CandidateDigest string `json:"candidateDigest"`
	Language        string `json:"language"`
	Generation      int    `json:"generation"`
}

func (v SeriesTranscribeSentenceV1) Validate() error {
	if !ValidProjectRecipeID(v.OperationID) || !ValidProjectRecipeID(v.SegmentID) || !ValidProjectRecipeID(v.TakeID) || !ValidSHA256(v.CandidateDigest) || v.Generation < 1 || v.Generation > 5 {
		return seriesInvalid("请固定本版已经采用的原句声音与转录代次")
	}
	for _, s := range []string{"zh", "yue", "en", "ja", "ko", "th", "vi", "id", "ms", "fil", "ar", "tr", "fr", "de", "es", "it", "pt", "pl", "ru", "uk"} {
		if v.Language == s {
			return nil
		}
	}
	return seriesInvalid("请明确选择实际支持的转录语言")
}
func (v *SeriesTranscribeSentenceV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTranscribeSentenceV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"operationId", "segmentId", "takeId", "candidateDigest", "language", "generation"}, nil); e != nil {
		return e
	}
	*v = SeriesTranscribeSentenceV1(p)
	return v.Validate()
}
