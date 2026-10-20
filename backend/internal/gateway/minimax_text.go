package gateway

import "strings"

// MiniMax's compatible protocol can prefix content with a reasoning block.
// Preserve the complete assistant message for provider continuation, while only
// the final answer becomes a user-facing draft. Literal tags within an answer
// are never removed. A truncated reasoning block cannot become a finished work.
func miniMaxFinalText(content string) (string, error) {
	text := strings.TrimSpace(content)
	for strings.HasPrefix(text, "<think>") {
		end := strings.Index(text, "</think>")
		if end < 0 {
			return "", &Error{"OUTPUT_INCOMPLETE", "Provider returned an unfinished reasoning block and no final answer.", "confirmed_failed", false}
		}
		text = strings.TrimSpace(text[end+len("</think>"):])
	}
	return text, nil
}
