package domain

import "strings"

const ReferenceVideoAlgorithmV1 = "rgb-grid-mad-ppm-v1"
const ReferenceVideoMaxInputBytes int64 = 100 << 20

type ReferenceVideoSourceV1 struct {
	ActorID        string `json:"actorId"`
	WorkspaceID    string `json:"workspaceId"`
	ProjectID      string `json:"projectId"`
	BranchID       string `json:"branchId"`
	EntityID       string `json:"entityId"`
	EntityRevision int64  `json:"entityRevision"`
	TakeID         string `json:"takeId"`
	TakeRevision   int64  `json:"takeRevision"`
	AssetID        string `json:"assetId"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	MIMEType       string `json:"mimeType"`
}

func (v ReferenceVideoSourceV1) Validate() error {
	for _, id := range []string{v.ActorID, v.WorkspaceID, v.ProjectID, v.BranchID, v.EntityID, v.TakeID, v.AssetID} {
		if !ValidProjectRecipeID(id) {
			return referenceInvalid("固定来源身份不完整")
		}
	}
	if v.EntityRevision < 1 || v.TakeRevision < 1 || v.EntityRevision > 9007199254740991 || v.TakeRevision > 9007199254740991 || !referenceHash(v.SHA256) || v.Size < 1 || v.Size > ReferenceVideoMaxInputBytes {
		return referenceInvalid("固定来源版本、字节数或SHA无效")
	}
	if v.MIMEType != "video/mp4" && v.MIMEType != "video/webm" && v.MIMEType != "video/quicktime" {
		return referenceInvalid("只支持固定MP4、WebM或QuickTime视频原件")
	}
	return nil
}
func (v *ReferenceVideoSourceV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoSourceV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"actorId", "workspaceId", "projectId", "branchId", "entityId", "entityRevision", "takeId", "takeRevision", "assetId", "sha256", "size", "mimeType"}); e != nil {
		return e
	}
	*v = ReferenceVideoSourceV1(p)
	return v.Validate()
}

type ReferenceVideoRangeV1 struct {
	TimeBase RenderRational `json:"timeBase"`
	StartPTS int64          `json:"startPTS"`
	EndPTS   int64          `json:"endPTS"`
}

func (v ReferenceVideoRangeV1) Validate() error {
	if v.TimeBase.Numerator < 1 || v.TimeBase.Numerator > 1000000000 || v.TimeBase.Denominator < 1 || v.TimeBase.Denominator > 1000000000 || v.StartPTS < -9007199254740991 || v.EndPTS > 9007199254740991 || v.EndPTS <= v.StartPTS {
		return referenceInvalid("范围必须使用真实视频时间基准和递增PTS")
	}
	return nil
}
func (v *ReferenceVideoRangeV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoRangeV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"timeBase", "startPTS", "endPTS"}); e != nil {
		return e
	}
	*v = ReferenceVideoRangeV1(p)
	return v.Validate()
}

type ReferenceVideoBudgetV1 struct {
	MaxInputBytes    int64 `json:"maxInputBytes"`
	MaxFrames        int   `json:"maxFrames"`
	MaxDecodedPixels int64 `json:"maxDecodedPixels"`
	MaxOutputBytes   int64 `json:"maxOutputBytes"`
	MaxSegments      int   `json:"maxSegments"`
	CPUSeconds       int   `json:"cpuSeconds"`
	WallSeconds      int   `json:"wallSeconds"`
}

func (v ReferenceVideoBudgetV1) Validate() error {
	if v.MaxInputBytes < 1 || v.MaxInputBytes > ReferenceVideoMaxInputBytes || v.MaxFrames < 1 || v.MaxFrames > 7200 || v.MaxDecodedPixels < 1 || v.MaxDecodedPixels > 30000000000 || v.MaxOutputBytes < 1 || v.MaxOutputBytes > 64<<20 || v.MaxSegments < 1 || v.MaxSegments > 32 || v.CPUSeconds < 1 || v.CPUSeconds > 120 || v.WallSeconds < 1 || v.WallSeconds > 180 {
		return referenceInvalid("本地分析预算超出受支持上限")
	}
	return nil
}
func (v *ReferenceVideoBudgetV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoBudgetV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"maxInputBytes", "maxFrames", "maxDecodedPixels", "maxOutputBytes", "maxSegments", "cpuSeconds", "wallSeconds"}); e != nil {
		return e
	}
	*v = ReferenceVideoBudgetV1(p)
	return v.Validate()
}

type ReferenceVideoAnalysisRequestV1 struct {
	SchemaVersion       int                    `json:"schemaVersion"`
	Source              ReferenceVideoSourceV1 `json:"source"`
	Range               ReferenceVideoRangeV1  `json:"range"`
	Budget              ReferenceVideoBudgetV1 `json:"budget"`
	CutThresholdPPM     int                    `json:"cutThresholdPPM"`
	MinimumSegmentTicks int64                  `json:"minimumSegmentTicks"`
}

func (v ReferenceVideoAnalysisRequestV1) Validate() error {
	if v.SchemaVersion != 1 || v.CutThresholdPPM < 1 || v.CutThresholdPPM > 1000000 || v.MinimumSegmentTicks < 1 || v.MinimumSegmentTicks > 9007199254740991 {
		return referenceInvalid("算法阈值与最小段长无效")
	}
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if e := v.Range.Validate(); e != nil {
		return e
	}
	return v.Budget.Validate()
}
func (v *ReferenceVideoAnalysisRequestV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoAnalysisRequestV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "source", "range", "budget", "cutThresholdPPM", "minimumSegmentTicks"}); e != nil {
		return e
	}
	*v = ReferenceVideoAnalysisRequestV1(p)
	return v.Validate()
}

type ReferenceVideoBoundariesV1 struct {
	SchemaVersion  int     `json:"schemaVersion"`
	AnalysisDigest string  `json:"analysisDigest"`
	Boundaries     []int64 `json:"boundaries"`
	Confirmed      bool    `json:"confirmed"`
	Reason         string  `json:"reason"`
}

func (v ReferenceVideoBoundariesV1) Validate() error {
	if v.SchemaVersion != 1 || !referenceHash(v.AnalysisDigest) || !v.Confirmed || len(v.Boundaries) < 2 || len(v.Boundaries) > 33 || strings.TrimSpace(v.Reason) == "" || len([]rune(v.Reason)) > 1000 {
		return referenceInvalid("重新取帧需固定原分析、明确人工边界与理由")
	}
	for i, x := range v.Boundaries {
		if x < -9007199254740991 || x > 9007199254740991 || (i > 0 && x <= v.Boundaries[i-1]) {
			return referenceInvalid("人工边界必须严格递增")
		}
	}
	return nil
}
func (v *ReferenceVideoBoundariesV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoBoundariesV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "analysisDigest", "boundaries", "confirmed", "reason"}); e != nil {
		return e
	}
	*v = ReferenceVideoBoundariesV1(p)
	return v.Validate()
}

func referenceInvalid(s string) error { return E("reference_video_invalid", s) }
func referenceHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
