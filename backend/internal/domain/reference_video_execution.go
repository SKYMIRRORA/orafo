package domain

// This profile names implemented local work and explicit human commands. It
// does not grant a provider call or claim a model inspected the frame images.
type ReferenceVideoExecutionV1 struct {
	SchemaVersion   int    `json:"schemaVersion"`
	Kind            string `json:"kind"`
	Adapter         string `json:"adapter"`
	MaxRangeSeconds int    `json:"maxRangeSeconds"`
	MaxWallSeconds  int    `json:"maxWallSeconds"`
	MaxSegments     int    `json:"maxSegments"`
	SoundMapping    string `json:"soundMapping"`
}

func (v ReferenceVideoExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "reference-video" || v.Adapter != "reference-video-local-v1" || v.MaxRangeSeconds != 120 || v.MaxWallSeconds != 90 || v.MaxSegments != 32 || v.SoundMapping != "single-audio-zero-origin-v1" {
		return E("method_domain_invalid", "参考视频需固定真实本地算法、预算与已支持声音映射")
	}
	return nil
}
func (v *ReferenceVideoExecutionV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoExecutionV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "kind", "adapter", "maxRangeSeconds", "maxWallSeconds", "maxSegments", "soundMapping"}); e != nil {
		return e
	}
	*v = ReferenceVideoExecutionV1(p)
	return v.Validate()
}

type ReferenceVideoMethodPinV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	SkillRef         string `json:"skillRef"`
	InstallID        string `json:"installId"`
	InstallRevision  int64  `json:"installRevision"`
	DependencyLockID string `json:"dependencyLockId"`
	SkillHash        string `json:"skillHash"`
	DependencyDigest string `json:"dependencyDigest"`
}

func (v ReferenceVideoMethodPinV1) Validate() error {
	if v.SchemaVersion != 1 || v.SkillRef == "" || !ValidID(v.InstallID) || v.InstallRevision < 1 || !ValidID(v.DependencyLockID) || !ValidSHA256(v.SkillHash) || !ValidSHA256(v.DependencyDigest) {
		return E("reference_video_method_changed", "原方法固定版本不可核验")
	}
	return nil
}
