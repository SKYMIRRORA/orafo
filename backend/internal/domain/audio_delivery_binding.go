package domain

// AudioDeliveryTargets are optional acceptance checks, never normalization settings.
type AudioDeliveryTargets struct {
	IntegratedLUFS  *float64 `json:"integratedLufs"`
	ToleranceLU     *float64 `json:"toleranceLu"`
	MaxTruePeakDBTP *float64 `json:"maxTruePeakDbtp"`
}

// A reference denotes the exact saved requirement, not today's mutable Brief.
type AudioDeliveryTargetSource struct {
	Kind          string `json:"kind"`
	BriefID       string `json:"briefId"`
	BriefRevision int64  `json:"briefRevision"`
	RequirementID string `json:"requirementId"`
}

type DeliveryAudioProof struct {
	PlanDigest     string                    `json:"planDigest"`
	SnapshotDigest string                    `json:"snapshotDigest"`
	ProfileDigest  string                    `json:"profileDigest"`
	ReportDigest   string                    `json:"reportDigest"`
	Report         Row                       `json:"report"`
	TargetSource   AudioDeliveryTargetSource `json:"targetSource"`
	Targets        AudioDeliveryTargets      `json:"targets"`
	TargetCheck    Row                       `json:"targetCheck"`
}
