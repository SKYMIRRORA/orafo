package domain

// BriefDocument is the project-owned source of requirements. It is not model memory.
type BriefDocument struct {
	SchemaVersion     int                      `json:"schemaVersion"`
	OriginalStatement string                   `json:"originalStatement"`
	Goal              string                   `json:"goal"`
	Audience          string                   `json:"audience"`
	KeyMessage        string                   `json:"keyMessage"`
	Channel           string                   `json:"channel"`
	AspectRatio       string                   `json:"aspectRatio"`
	DurationSeconds   int                      `json:"durationSeconds"`
	Style             string                   `json:"style"`
	Facts             []BriefFact              `json:"facts"`
	Constraints       []GoalConstraint         `json:"constraints"`
	Questions         []OpenQuestion           `json:"questions"`
	Deliverables      []DeliverableRequirement `json:"deliverables"`
}
type BriefSource struct {
	Kind      string `json:"kind"` // user, entity, binding
	Label     string `json:"label"`
	EntityID  string `json:"entityId,omitempty"`
	BindingID string `json:"bindingId,omitempty"`
	Revision  int64  `json:"revision,omitempty"`
	Quote     string `json:"quote,omitempty"`
}
type BriefFact struct {
	ID              string      `json:"id"`
	SubjectEntityID string      `json:"subjectEntityId,omitempty"`
	Field           string      `json:"field"`
	Value           string      `json:"value"`
	Kind            string      `json:"kind"`   // research, setting, interpretation
	Status          string      `json:"status"` // assumed, confirmed, rejected
	Source          BriefSource `json:"source"`
	ConfirmedBy     string      `json:"confirmedBy,omitempty"`
}
type GoalConstraint struct {
	ID        string      `json:"id"`
	Field     string      `json:"field"`
	Value     string      `json:"value"`
	Level     string      `json:"level"` // hard, preference, tradeable
	EntityIDs []string    `json:"entityIds"`
	Reason    string      `json:"reason"`
	Source    BriefSource `json:"source"`
	Status    string      `json:"status"` // active, retired
}
type OpenQuestion struct {
	ID         string   `json:"id"`
	Question   string   `json:"question"`
	Severity   string   `json:"severity"` // blocking, quality, assumable
	Status     string   `json:"status"`   // open, answered, deferred
	Answer     string   `json:"answer"`
	AssigneeID string   `json:"assigneeId,omitempty"`
	EntityIDs  []string `json:"entityIds"`
}
type DeliverableRequirement struct {
	AudioTargets    *AudioDeliveryTargets `json:"audioTargets,omitempty"`
	ID              string                `json:"id"`
	Title           string                `json:"title"`
	Format          string                `json:"format"`
	Role            string                `json:"role,omitempty"`
	Width           int                   `json:"width,omitempty"`
	Height          int                   `json:"height,omitempty"`
	Required        bool                  `json:"required"`
	Quantity        int                   `json:"quantity"`
	Quality         string                `json:"quality"`
	ApproverID      string                `json:"approverId,omitempty"`
	AspectRatio     string                `json:"aspectRatio,omitempty"`
	DurationSeconds int                   `json:"durationSeconds,omitempty"`
	AssetIDs        []string              `json:"assetIds"`
}
type ReferenceRange struct {
	Kind     string  `json:"kind"` // whole, region, time, text
	X        float64 `json:"x,omitempty"`
	Y        float64 `json:"y,omitempty"`
	Width    float64 `json:"width,omitempty"`
	Height   float64 `json:"height,omitempty"`
	Start    int64   `json:"start,omitempty"`
	End      int64   `json:"end,omitempty"`
	Timebase int64   `json:"timebase,omitempty"`
	Quote    string  `json:"quote,omitempty"`
}
type ReferenceSpec struct {
	CharacterPackagePin *CharacterMethodReferencePinV1 `json:"characterPackagePin,omitempty"`
	DetailPin           *DetailPin                     `json:"detailPin,omitempty"`
	SourceEntityID      string                         `json:"sourceEntityId"`
	TargetEntityID      string                         `json:"targetEntityId,omitempty"`
	Name                string                         `json:"name"`
	Role                string                         `json:"role"`
	VersionPolicy       string                         `json:"versionPolicy"`
	TakeID              string                         `json:"takeId,omitempty"`
	SourceRevision      int64                          `json:"sourceRevision"`
	Polarity            string                         `json:"polarity"`
	Origin              string                         `json:"origin"`
	Status              string                         `json:"status"`
	Explanation         string                         `json:"explanation"`
	Priority            int                            `json:"priority"`
	Range               ReferenceRange                 `json:"range"`
}
type BriefDiagnostic struct {
	Code      string   `json:"code"`
	Severity  string   `json:"severity"`
	Message   string   `json:"message"`
	ItemID    string   `json:"itemId,omitempty"`
	EntityIDs []string `json:"entityIds,omitempty"`
	Field     string   `json:"field,omitempty"`
}
type BriefInputSnapshot struct {
	BriefID      string             `json:"briefId"`
	Revision     int64              `json:"revision"`
	BranchID     string             `json:"branchId"`
	Document     BriefDocument      `json:"document"`
	References   []Row              `json:"references"`
	Revisions    map[string]int64   `json:"revisions"`
	Diagnostics  []BriefDiagnostic  `json:"diagnostics"`
	Text         string             `json:"text"`
	TextSections []BriefTextSection `json:"textSections,omitempty"`
	Ready        bool               `json:"ready"`
}

// Derived render segments retain whole source boundaries, including embedded
// newlines. References and revision fences remain authoritative in the snapshot.
type BriefTextSection struct {
	Kind             string `json:"kind"`
	BindingID        string `json:"bindingId,omitempty"`
	Text             string `json:"text"`
	ReferenceSummary string `json:"referenceSummary,omitempty"`
}
