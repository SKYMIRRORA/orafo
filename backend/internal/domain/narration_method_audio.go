package domain

import "encoding/json"

// Decoded media identity, not a quality score or a claim of human listening.
type NarrationAudioCandidateV1 struct {
	TakeID     string `json:"takeId"`
	AssetID    string `json:"assetId"`
	SHA256     string `json:"sha256"`
	Bytes      int64  `json:"bytes"`
	SampleRate int    `json:"sampleRate"`
	Samples    int64  `json:"samples"`
	PCMSHA256  string `json:"pcmSHA256"`
}

func NarrationAudioCandidateDigestV1(v NarrationAudioCandidateV1) (string, error) {
	if !ValidProjectRecipeID(v.TakeID) || !ValidProjectRecipeID(v.AssetID) || !ValidSHA256(v.SHA256) || !ValidSHA256(v.PCMSHA256) || v.Bytes < 45 || v.SampleRate != 24000 || v.Samples < 1 || v.Samples > 24000*1800 {
		return "", E("narration_audio_invalid", "原声音实际字节与解码信息不完整")
	}
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(b)), nil
}

type NarrationAudioAcceptanceV1 struct {
	OperationID     string `json:"operationId"`
	SegmentID       string `json:"segmentId"`
	TakeID          string `json:"takeId"`
	CandidateDigest string `json:"candidateDigest"`
	Listened        bool   `json:"listened"`
}
type NarrationPauseEditV1 struct {
	SegmentID    string `json:"segmentId"`
	PauseAfterMS int    `json:"pauseAfterMs"`
	Confirmed    bool   `json:"confirmed"`
}
type NarrationAlignmentSelectionV1 struct {
	OperationID     string `json:"operationId"`
	SegmentID       string `json:"segmentId"`
	TakeID          string `json:"takeId"`
	CandidateDigest string `json:"candidateDigest"`
}

func (v *NarrationAlignmentSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationAlignmentSelectionV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"operationId", "segmentId", "takeId", "candidateDigest"}, nil); e != nil {
		return e
	}
	*v = NarrationAlignmentSelectionV1(p)
	return nil
}

func (v *NarrationPauseEditV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationPauseEditV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"segmentId", "pauseAfterMs", "confirmed"}, nil); e != nil {
		return e
	}
	*v = NarrationPauseEditV1(p)
	return nil
}

func (v *NarrationAudioAcceptanceV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationAudioAcceptanceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"operationId", "segmentId", "takeId", "candidateDigest", "listened"}, nil); e != nil {
		return e
	}
	*v = NarrationAudioAcceptanceV1(p)
	return nil
}

// Only a new local derivative is aligned to the millisecond-based mix engine.
// The original PCM and Asset are never rewritten or cropped.
type NarrationMillisecondPaddingV1 struct {
	SchemaVersion     int    `json:"schemaVersion"`
	Policy            string `json:"policy"`
	OriginalSHA256    string `json:"originalSHA256"`
	OriginalPCMSHA256 string `json:"originalPCMSHA256"`
	OriginalSamples   int64  `json:"originalSamples"`
	SampleRate        int    `json:"sampleRate"`
	PaddingSamples    int64  `json:"paddingSamples"`
	OutputSamples     int64  `json:"outputSamples"`
	OutputSHA256      string `json:"outputSHA256"`
	OutputPCMSHA256   string `json:"outputPCMSHA256"`
	DurationMS        int64  `json:"durationMs"`
}
