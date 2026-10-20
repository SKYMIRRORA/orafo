package gateway

import (
	"encoding/json"
	"strings"
)

// A rejected draft can still have a confirmed provider receipt and billable
// usage. Capture those facts before validating the output, without resending.
func decodeTextResponse(raw []byte, result Result, model string) (Result, error) {
	result.Outcome = "confirmed_failed"
	result.UsageCertainty = "unreported"
	var response struct {
		ID      json.RawMessage `json:"id"`
		Choices json.RawMessage `json:"choices"`
		Usage   json.RawMessage `json:"usage"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return result, &Error{"OUTPUT_INVALID", "Provider returned no complete message.", "confirmed_failed", false}
	}
	if result.ProviderRequestID == "" {
		_ = json.Unmarshal(response.ID, &result.ProviderRequestID)
	}
	var usage struct {
		Prompt     *int `json:"prompt_tokens"`
		Completion *int `json:"completion_tokens"`
	}
	if len(response.Usage) > 0 && string(response.Usage) != "null" {
		if json.Unmarshal(response.Usage, &usage) != nil || (usage.Prompt != nil && *usage.Prompt < 0) || (usage.Completion != nil && *usage.Completion < 0) {
			result.UsageCertainty = "invalid"
		} else {
			if usage.Prompt != nil {
				result.InputTokens = *usage.Prompt
			}
			if usage.Completion != nil {
				result.OutputTokens = *usage.Completion
			}
			if usage.Prompt != nil && usage.Completion != nil {
				result.UsageCertainty = "reported"
			} else if usage.Prompt != nil || usage.Completion != nil {
				result.UsageCertainty = "partially_reported"
			}
		}
	}
	var choices []struct {
		Message      json.RawMessage `json:"message"`
		FinishReason json.RawMessage `json:"finish_reason"`
	}
	if json.Unmarshal(response.Choices, &choices) != nil || len(choices) == 0 {
		return result, &Error{"OUTPUT_INVALID", "Provider returned no complete message.", "confirmed_failed", false}
	}
	choice := choices[0]
	_ = json.Unmarshal(choice.FinishReason, &result.FinishReason)
	var message Message
	messageError := json.Unmarshal(choice.Message, &message)
	if messageError == nil {
		result.Text, result.ToolCalls = message.Content, message.ToolCalls
	}
	var contentError error
	miniMax := strings.HasPrefix(strings.ToLower(model), "minimax-")
	if miniMax && messageError == nil {
		result.Text, contentError = miniMaxFinalText(message.Content)
	}
	// Even an empty response can have exhausted its output budget. Do not turn
	// that explicit stop reason into a generic empty-response diagnosis.
	if result.FinishReason == "length" || result.FinishReason == "content_filter" {
		result.Outcome = "confirmed_incomplete"
		return result, &Error{"OUTPUT_INCOMPLETE", "Provider stopped before a complete response (" + result.FinishReason + "); no finished candidate was created.", "confirmed_failed", false}
	}
	if messageError != nil {
		return result, &Error{"OUTPUT_INVALID", "Provider returned an unsupported message format; receipt and reported usage are retained.", "confirmed_failed", false}
	}
	if contentError != nil {
		result.Outcome = "confirmed_incomplete"
		return result, contentError
	}
	if strings.TrimSpace(result.Text) == "" && len(result.ToolCalls) == 0 {
		return result, &Error{"OUTPUT_EMPTY", "Provider returned no text or complete tool call.", "confirmed_failed", false}
	}
	if miniMax {
		result.Continuation = &message
	}
	result.Outcome = "confirmed_succeeded"
	return result, nil
}
