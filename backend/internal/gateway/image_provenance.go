package gateway

const imageGenerationsAdapter = "openai-compatible-image-generations-json-v1"
const miniMaxImageGenerationsAdapter = "minimax-image-generation-json-v1"

// withImageExecutionProvenance records only the selected model and implemented
// protocol. It deliberately excludes endpoint URLs, credentials and headers.
// The provider request ID is a receipt, not a substitute for an absent receipt.
func withImageExecutionProvenance(result Result, model, adapter string) Result {
	for i := range result.Artifacts {
		original := result.Artifacts[i].Provenance
		provenance := make(map[string]any, len(original)+3)
		for key, value := range original {
			provenance[key] = value
		}
		provenance["providerModel"] = model
		provenance["providerAdapter"] = adapter
		if result.ProviderRequestID != "" {
			provenance["providerRequestId"] = result.ProviderRequestID
		}
		result.Artifacts[i].Provenance = provenance
	}
	return result
}
