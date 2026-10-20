package domain

// DeliveryUseContext is a user declaration, never inferred from Brief prose.
type DeliveryUseContext = AssetUseContext

// DeliveryUseDependency is one frozen path. Asset identities may repeat across
// files and usage locations; callers deduplicate only when locking records.
type DeliveryUseDependency struct {
	Key                    string          `json:"key"`
	RequirementID          string          `json:"requirementId"`
	FileKind               string          `json:"fileKind"`
	Kind                   string          `json:"kind"`
	AssetID                string          `json:"assetId"`
	SHA256                 string          `json:"sha256"`
	Size                   int64           `json:"size"`
	RenderID               string          `json:"renderId,omitempty"`
	AudioRenderID          string          `json:"audioRenderId,omitempty"`
	AudioSourceStart       *RenderRational `json:"audioSourceStart,omitempty"`
	AudioSourceEnd         *RenderRational `json:"audioSourceEnd,omitempty"`
	RenderSnapshotDigest   string          `json:"renderSnapshotDigest,omitempty"`
	SourceProjectionDigest string          `json:"sourceProjectionDigest,omitempty"`
	EntityID               string          `json:"entityId,omitempty"`
	TakeID                 string          `json:"takeId,omitempty"`
	TakeRevision           int64           `json:"takeRevision,omitempty"`
	ResourceID             string          `json:"resourceId,omitempty"`
	ResourceRevision       int64           `json:"resourceRevision,omitempty"`
	TrackID                string          `json:"trackId,omitempty"`
	TimelineID             string          `json:"timelineId,omitempty"`
	StartTick              int64           `json:"startTick,omitempty"`
	DurationTick           int64           `json:"durationTick,omitempty"`
	Timebase               int64           `json:"timebase,omitempty"`
	SourceInTick           int64           `json:"sourceInTick,omitempty"`
	SourceOutTick          int64           `json:"sourceOutTick,omitempty"`
	SourceTimebase         int64           `json:"sourceTimebase,omitempty"`
	RateNumerator          int64           `json:"rateNumerator,omitempty"`
	RateDenominator        int64           `json:"rateDenominator,omitempty"`
	OriginalDistribution   bool            `json:"originalDistribution"`
}

type DeliveryUseCoverage struct {
	Complete        bool                      `json:"complete"`
	DependencyCount int                       `json:"dependencyCount"`
	AssetCount      int                       `json:"assetCount"`
	Limit           int                       `json:"limit"`
	Notes           []DeliveryUseCoverageNote `json:"notes"`
}

type DeliveryUseCoverageNote struct {
	RequirementID string `json:"requirementId,omitempty"`
	Code          string `json:"code"`
	Message       string `json:"message"`
	Blocking      bool   `json:"blocking"`
}

type DeliveryUseFinding struct {
	Layer          string `json:"layer"`
	Key            string `json:"key"`
	DependencyKey  string `json:"dependencyKey"`
	RequirementID  string `json:"requirementId"`
	AssetID        string `json:"assetId"`
	RecordID       string `json:"recordId"`
	RecordRevision int64  `json:"recordRevision"`
	ValuesDigest   string `json:"valuesDigest"`
	Code           string `json:"code"`
	Status         string `json:"status"`
	Field          string `json:"field"`
	Message        string `json:"message"`
	DecisionID     string `json:"decisionId,omitempty"`
}

type DeliveryUseCheck struct {
	AlgorithmVersion     string                `json:"algorithmVersion"`
	CheckedAt            string                `json:"checkedAt"`
	NextChangeAt         string                `json:"nextChangeAt,omitempty"`
	DependencyDigest     string                `json:"dependencyDigest"`
	ContextDigest        string                `json:"contextDigest"`
	PolicyDigest         string                `json:"policyDigest"`
	FileDependencyDigest string                `json:"fileDependencyDigest"`
	FilePolicyDigest     string                `json:"filePolicyDigest"`
	FileDependencyCount  int                   `json:"fileDependencyCount"`
	FileAssetCount       int                   `json:"fileAssetCount"`
	DecisionDigest       string                `json:"decisionDigest"`
	CheckDigest          string                `json:"checkDigest"`
	Context              DeliveryUseContext    `json:"context"`
	Coverage             DeliveryUseCoverage   `json:"coverage"`
	Findings             []DeliveryUseFinding  `json:"findings"`
	Ready                bool                  `json:"ready"`
	Decisions            []DeliveryUseDecision `json:"decisions"`
}

// The request digest excludes clock timestamps and dynamic time states. Every
// admission separately rechecks the database clock and current decision expiry.
type DeliveryUseDecisionInput struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"` // manual_review or exception
	CheckDigest string   `json:"checkDigest"`
	FindingKeys []string `json:"findingKeys"`
	Reason      string   `json:"reason"`
	Basis       string   `json:"basis,omitempty"`
	ExpiresAt   string   `json:"expiresAt,omitempty"`
	Actions     []string `json:"actions"`
}

type DeliveryUseDecision struct {
	ID                      string   `json:"id"`
	Kind                    string   `json:"kind"`
	DeliveryRevisionID      string   `json:"deliveryRevisionId"`
	ActorID                 string   `json:"actorId"`
	ActorMembershipRevision int64    `json:"actorMembershipRevision"`
	CreatedAt               string   `json:"createdAt"`
	CheckDigest             string   `json:"checkDigest"`
	DependencyDigest        string   `json:"dependencyDigest"`
	ContextDigest           string   `json:"contextDigest"`
	PolicyDigest            string   `json:"policyDigest"`
	FileDependencyDigest    string   `json:"fileDependencyDigest,omitempty"`
	FilePolicyDigest        string   `json:"filePolicyDigest,omitempty"`
	CoversPackageFiles      bool     `json:"coversPackageFiles"`
	FindingKeys             []string `json:"findingKeys"`
	Reason                  string   `json:"reason"`
	Basis                   string   `json:"basis,omitempty"`
	ExpiresAt               string   `json:"expiresAt,omitempty"`
	Actions                 []string `json:"actions"`
	Revoked                 bool     `json:"revoked"`
	Active                  bool     `json:"active"`
}
