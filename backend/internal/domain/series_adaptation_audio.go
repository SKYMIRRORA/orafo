package domain

import "encoding/json"

type SeriesAudioAcceptanceV1 struct {
	OperationID     string `json:"operationId"`
	SegmentID       string `json:"segmentId"`
	TakeID          string `json:"takeId"`
	CandidateDigest string `json:"candidateDigest"`
	Listened        bool   `json:"listened"`
}

func (v SeriesAudioAcceptanceV1) Validate() error {
	if !ValidProjectRecipeID(v.OperationID) || !ValidProjectRecipeID(v.SegmentID) || !ValidProjectRecipeID(v.TakeID) || !ValidSHA256(v.CandidateDigest) || !v.Listened {
		return E("series_audio_invalid", "请亲自试听这个实际候选，再明确采用")
	}
	return nil
}
func (v *SeriesAudioAcceptanceV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAudioAcceptanceV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"operationId", "segmentId", "takeId", "candidateDigest", "listened"}, nil); e != nil {
		return e
	}
	*v = SeriesAudioAcceptanceV1(p)
	return v.Validate()
}

type SeriesAudioCandidateV1 struct {
	TakeID     string `json:"takeId"`
	AssetID    string `json:"assetId"`
	SHA256     string `json:"sha256"`
	Bytes      int64  `json:"bytes"`
	SampleRate int    `json:"sampleRate"`
	Samples    int64  `json:"samples"`
	PCMSHA256  string `json:"pcmSHA256"`
}

func (v SeriesAudioCandidateV1) Validate() error {
	if !ValidProjectRecipeID(v.TakeID) || !ValidProjectRecipeID(v.AssetID) || !ValidSHA256(v.SHA256) || !ValidSHA256(v.PCMSHA256) || v.Bytes < 45 || v.SampleRate != 24000 || v.Samples < 1 || v.Samples > 24000*500 {
		return E("series_audio_invalid", "本版声音的实际字节、解码样本或范围不完整")
	}
	return nil
}
func (v SeriesAudioCandidateV1) Digest() (string, error) {
	if e := v.Validate(); e != nil {
		return "", e
	}
	b, e := json.Marshal(v)
	return ScriptHash(string(b)), e
}
