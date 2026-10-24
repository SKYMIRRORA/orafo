package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/gateway"
)

func TestForgottenProviderMetadataKeepsActualReceiptWithoutBodies(t *testing.T) {
	call := gateway.ToolCall{ID: "call"}
	call.Function.Name, call.Function.Arguments = "tool", "PRIVATE_REPLY"
	result := gateway.Result{
		Text:              "PRIVATE_REPLY",
		Continuation:      &gateway.Message{Role: "assistant", Content: "PRIVATE_REPLY"},
		ToolCalls:         []gateway.ToolCall{call},
		ToolMessages:      []gateway.Message{{Role: "tool", Content: "PRIVATE_REPLY"}},
		ProviderJob:       &gateway.ProviderJob{ID: "original-job", Kind: "video", ConfigurationID: "original-route", DownloadURL: "https://example.invalid/PRIVATE_REPLY", OutputSeconds: 7, Characters: 11},
		Execution:         &gateway.ExecutionSummary{SchemaVersion: 1, OperationID: "original-op", DispatchState: "sent", ProviderAdapter: "original-adapter", ProviderModel: "original-model", Modality: "text"},
		ProviderRequestID: "original-request", FinishReason: "length", InputTokens: 7, OutputTokens: 3, Outcome: "confirmed_incomplete", UsageCertainty: "reported", ArtifactRefs: []string{"take:original"},
	}
	problem := &gateway.Error{Code: "OUTPUT_INCOMPLETE", Message: "PRIVATE_REPLY", Certainty: "confirmed_incomplete", Retryable: false}
	out, failure := forgottenProviderMetadata(result, problem)
	raw, _ := json.Marshal(map[string]any{"result": out, "error": failure})
	if strings.Contains(string(raw), "PRIVATE_REPLY") || out.Text != "" || out.Continuation != nil || len(out.ToolCalls) != 0 || len(out.ToolMessages) != 0 || out.ProviderJob == nil || out.ProviderJob.ID != "original-job" || out.ProviderJob.ConfigurationID != "original-route" || out.ProviderJob.OutputSeconds != 7 || out.ProviderJob.Characters != 11 || out.Execution == nil || out.Execution.OperationID != "original-op" || out.ProviderRequestID != "original-request" || out.InputTokens != 7 || out.OutputTokens != 3 || out.Outcome != "confirmed_incomplete" || out.UsageCertainty != "reported" || failure == nil || failure.Code != "OUTPUT_INCOMPLETE" || failure.Certainty != "confirmed_incomplete" {
		t.Fatal(string(raw))
	}
	if result.ProviderJob.DownloadURL == "" || problem.Message != "PRIVATE_REPLY" {
		t.Fatal("helper mutated original input instead of projecting")
	}
	zero, none := forgottenProviderMetadata(gateway.Result{}, nil)
	if zero.UsageCertainty != "" || zero.Outcome != "" || zero.ProviderJob != nil || none != nil {
		t.Fatal("missing evidence was invented", zero, none)
	}
}
