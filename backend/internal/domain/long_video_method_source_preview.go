package domain

type LongVideoMethodSourcePreviewRequestV1 struct {
	SchemaVersion int      `json:"schemaVersion"`
	BranchID      string   `json:"branchId"`
	TranscriptIDs []string `json:"transcriptIds"`
}

func (v LongVideoMethodSourcePreviewRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidID(v.BranchID) || len(v.TranscriptIDs) < 1 || len(v.TranscriptIDs) > 16 {
		return E("long_video_source_invalid", "请选择本分支同一原片的连续校正转录")
	}
	seen := map[string]bool{}
	for _, id := range v.TranscriptIDs {
		if !ValidID(id) || seen[id] {
			return E("long_video_source_invalid", "转录身份无效或重复")
		}
		seen[id] = true
	}
	return nil
}
func (v *LongVideoMethodSourcePreviewRequestV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodSourcePreviewRequestV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "branchId", "transcriptIds"})
}
