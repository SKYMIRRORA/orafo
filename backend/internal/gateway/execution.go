package gateway

const chatCompletionsAdapter = "openai-compatible-chat-completions-json-v1"

// ExecutionSummary identifies the ordinary text/image request actually built
// for an attempted dispatch. It contains no routing URL, credentials, headers,
// input content or inferred receipt. A missing summary is unknown, not proof
// that no provider call happened (including historical or interrupted work).
type ExecutionSummary struct {
	SchemaVersion   int    `json:"schemaVersion"`
	OperationID     string `json:"operationId"`
	Modality        string `json:"modality"`
	ProviderModel   string `json:"providerModel"`
	ProviderAdapter string `json:"providerAdapter"`
	DispatchState   string `json:"dispatchState"`
}
