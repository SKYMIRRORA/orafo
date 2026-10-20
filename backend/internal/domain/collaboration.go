package domain

import "time"

type EditLeaseProof struct {
	ResourceKind string `json:"resourceKind"`
	ResourceID   string `json:"resourceId"`
	ClientID     string `json:"clientId"`
	Token        string `json:"token"`
	Generation   int64  `json:"generation"`
}
type LeaseResource struct {
	ResourceKind string `json:"resourceKind"`
	ResourceID   string `json:"resourceId"`
	BranchID     string `json:"branchId"`
	Title        string `json:"title"`
}
type LeaseRequirements struct {
	CommandID string          `json:"commandId"`
	BranchID  string          `json:"branchId"`
	Required  []LeaseResource `json:"required"`
	Replayed  bool            `json:"replayed"`
}
type CollaborationPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type PresencePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type PresenceCamera struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}
type PresenceState struct {
	Surface           string          `json:"surface"`
	Activity          string          `json:"activity"`
	ObjectID          string          `json:"objectId,omitempty"`
	Selection         []string        `json:"selection"`
	Cursor            *PresencePoint  `json:"cursor,omitempty"`
	Camera            *PresenceCamera `json:"camera,omitempty"`
	FollowingClientID string          `json:"followingClientId,omitempty"`
}
type PresenceHeartbeat struct {
	ClientToken string        `json:"clientToken"`
	BranchID    string        `json:"branchId"`
	Sequence    int64         `json:"sequence"`
	State       PresenceState `json:"state"`
}
type Participant struct {
	ClientID  string              `json:"clientId"`
	BranchID  string              `json:"branchId"`
	User      CollaborationPerson `json:"user"`
	Sequence  int64               `json:"sequence"`
	State     PresenceState       `json:"state"`
	UpdatedAt time.Time           `json:"updatedAt"`
	ExpiresAt time.Time           `json:"expiresAt"`
}
type TakeoverRequest struct {
	ID         string              `json:"id"`
	Generation int64               `json:"generation"`
	Requester  CollaborationPerson `json:"requester"`
	ClientID   string              `json:"clientId"`
	Reason     string              `json:"reason"`
	Status     string              `json:"status"`
	CreatedAt  time.Time           `json:"createdAt"`
	ExpiresAt  time.Time           `json:"expiresAt"`
}
type EditLease struct {
	LeaseResource
	Generation       int64                `json:"generation"`
	Status           string               `json:"status"`
	Holder           *CollaborationPerson `json:"holder,omitempty"`
	ClientID         string               `json:"clientId,omitempty"`
	ExpiresAt        *time.Time           `json:"expiresAt,omitempty"`
	ReservedFor      *CollaborationPerson `json:"reservedFor,omitempty"`
	ReservedClientID string               `json:"reservedClientId,omitempty"`
	ReservedUntil    *time.Time           `json:"reservedUntil,omitempty"`
	Requests         []TakeoverRequest    `json:"requests"`
}
type LeaseAction struct {
	OperationID        string `json:"operationId"`
	Action             string `json:"action"`
	ClientID           string `json:"clientId"`
	ClientToken        string `json:"clientToken"`
	Token              string `json:"token,omitempty"`
	ExpectedGeneration int64  `json:"expectedGeneration"`
	RequestID          string `json:"requestId,omitempty"`
	Reason             string `json:"reason,omitempty"`
}
type LeaseReceipt struct {
	OperationID string          `json:"operationId"`
	Action      string          `json:"action"`
	Replayed    bool            `json:"replayed"`
	Lease       EditLease       `json:"lease"`
	Proof       *EditLeaseProof `json:"proof,omitempty"`
	RequestID   string          `json:"requestId,omitempty"`
	ServerTime  time.Time       `json:"serverTime"`
}
type CollaborationSnapshot struct {
	ProjectID             string        `json:"projectId"`
	BranchID              string        `json:"branchId"`
	ServerTime            time.Time     `json:"serverTime"`
	HeartbeatEverySeconds int           `json:"heartbeatEverySeconds"`
	PresenceTTLSeconds    int           `json:"presenceTtlSeconds"`
	LeaseTTLSeconds       int           `json:"leaseTtlSeconds"`
	Participants          []Participant `json:"participants"`
	Leases                []EditLease   `json:"leases"`
}
