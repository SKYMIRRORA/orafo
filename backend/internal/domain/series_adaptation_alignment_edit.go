package domain

import "strings"

// A speech sentence and its ASR segments have different identity domains. This
// edit names the original job and its current transcript, never a sentence ID
// substituted as an ASR segment. It only edits explicitly enumerated segments.
type SeriesAlignmentEditV1 struct {
	JobID              string                   `json:"jobId"`
	TranscriptRevision int64                    `json:"transcriptRevision"`
	Patches            []TranscriptSegmentPatch `json:"patches"`
	Reason             string                   `json:"reason"`
}

func (v SeriesAlignmentEditV1) Validate() error {
	if !ValidProjectRecipeID(v.JobID) || v.TranscriptRevision < 1 || len(v.Patches) < 1 || len(v.Patches) > 1000 || !seriesText(v.Reason, 1, 2000) {
		return seriesInvalid("请保留原转录版本并明确本次校对内容")
	}
	seen := map[string]bool{}
	for _, p := range v.Patches {
		if !ValidProjectRecipeID(p.ID) || seen[p.ID] || (p.Text == nil && p.SpeakerID == nil && p.StartTick == nil && p.EndTick == nil && !p.ConfirmTiming) || (p.Text != nil && !seriesText(*p.Text, 1, 10000)) || (p.SpeakerID != nil && strings.TrimSpace(*p.SpeakerID) == "") || ((p.StartTick != nil || p.EndTick != nil) && !p.ConfirmTiming) {
			return seriesInvalid("请保留唯一句段身份；修改时间须明确回听确认")
		}
		seen[p.ID] = true
	}
	return nil
}
func (v *SeriesAlignmentEditV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAlignmentEditV1
	var out plain
	if e := seriesJSON(raw, &out, []string{"jobId", "transcriptRevision", "patches", "reason"}, nil); e != nil {
		return e
	}
	*v = SeriesAlignmentEditV1(out)
	return v.Validate()
}
