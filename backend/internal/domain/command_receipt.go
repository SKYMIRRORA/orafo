package domain

// CommandReceiptV1 covers take.select and command.undo of that adoption only.
// An absent record is a read-snapshot fact; it never executes or retries a command.
type CommandReceiptV1 struct {
	Kind             string                `json:"kind"`
	SchemaVersion    int                   `json:"schemaVersion"`
	State            string                `json:"state"`
	Identity         FilmCommandIdentityV1 `json:"identity"`
	Request          *Command              `json:"request"`
	CanonicalRequest string                `json:"canonicalRequest"`
	RequestHash      string                `json:"requestHash"`
	Result           *Result               `json:"result"`
	RecordedAt       *string               `json:"recordedAt"`
	UndoneBy         *string               `json:"undoneBy"`
	Code             string                `json:"code"`
	Message          string                `json:"message"`
	Retryable        bool                  `json:"retryable"`
}
