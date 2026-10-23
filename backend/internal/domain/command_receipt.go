package domain

// CommandReceiptV1 retains the exact request and result for supported native
// commands, including fixed reference bindings and adoption operations.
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
