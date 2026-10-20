package domain

// Public selection names an existing complete local candidate; all sound
// bytes and actual alignment are resolved from the original Series ledger.
type SeriesDubbingSelectionV1 struct {
	OperationID     string `json:"operationId"`
	CandidateDigest string `json:"candidateDigest"`
	Listened        bool   `json:"listened"`
}

func (v SeriesDubbingSelectionV1) Validate() error {
	if !ValidProjectRecipeID(v.OperationID) || !ValidSHA256(v.CandidateDigest) || !v.Listened {
		return E("series_dubbing_invalid", "请完整试听已保存的本版拼接候选，再明确用于本版视频")
	}
	return nil
}
func (v *SeriesDubbingSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesDubbingSelectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"operationId", "candidateDigest", "listened"}, nil); e != nil {
		return e
	}
	*v = SeriesDubbingSelectionV1(p)
	return v.Validate()
}

type SeriesDubbingSourceV1 struct {
	Candidate SeriesAudioCandidateV1 `json:"candidate"`
	Plan      SeriesAssemblyPlanV1   `json:"plan"`
}

func (v SeriesDubbingSourceV1) Validate() error {
	p := v.Plan
	digest := p.Digest
	p.Digest = ""
	if v.Candidate.Validate() != nil || p.Source.Validate() != nil || p.SourceDigest != RenderDigest(p.Source) || digest != RenderDigest(p) || p.OutputSamples != p.DurationMS*24 || p.DurationMS != p.Source.VariantDurationMS || p.Bytes != 44+p.OutputSamples*2 || v.Candidate.SHA256 != p.SHA256 || v.Candidate.PCMSHA256 != p.PCMSHA256 || v.Candidate.Bytes != p.Bytes || v.Candidate.Samples != p.OutputSamples {
		return E("series_dubbing_invalid", "原拼接候选与完整来源不一致")
	}
	return nil
}
