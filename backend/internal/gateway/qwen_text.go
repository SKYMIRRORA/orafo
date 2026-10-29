package gateway

import "strings"

func isQwenText(model string) bool {
	return strings.HasPrefix(strings.ToLower(model), "qwen")
}

// DashScope's non-streaming OpenAI-compatible chat uses max_tokens and
// enable_thinking. Do not send the MiniMax-specific thinking object to it.
// Non-thinking keeps this synchronous adapter within its supported protocol.
func (g *Gateway) configureTextBody(body map[string]any, r Request) {
	if g.TextTokenParameter == "max_tokens" || (g.TextTokenParameter == "" && isQwenText(g.Text.Model)) {
		delete(body, "max_completion_tokens")
		body["max_tokens"] = r.MaxOutputTokens
	}
	if r.Modality != "text" {
		return
	}
	if isQwenText(g.Text.Model) {
		body["enable_thinking"] = false
		return
	}
	thinking := g.TextThinking
	if r.Text != nil {
		thinking = r.Text.Thinking
	}
	if thinking != "" {
		body["thinking"] = map[string]string{"type": thinking}
	}
}
