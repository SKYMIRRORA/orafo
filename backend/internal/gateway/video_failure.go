package gateway

import (
	"encoding/json"
	"regexp"
	"strings"
)

var videoFailureCodePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
var videoFailureQuotedCredentialPattern = regexp.MustCompile(`(?i)["'](authorization|api[_ -]?key|access[_ -]?token|token|password|secret)["']\s*[:=]\s*(?:"(?:\\.|[^"\\])*(?:"|$)|'(?:\\.|[^'\\])*(?:'|$))`)

// Only the explicit terminal error's code/message are eligible for display.
// Preserve the generic failed outcome if a provider sends an unknown shape.
// Redact before bounding with the same policy as existing MiniMax diagnostics;
// never retain the raw response, URL, headers or credential in the result.
func safeVideoFailureDetail(raw json.RawMessage, secrets ...string) string {
	var failure struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &failure) != nil {
		return ""
	}
	var code string
	if json.Unmarshal(failure.Code, &code) != nil {
		var numeric json.Number
		if json.Unmarshal(failure.Code, &numeric) == nil {
			code = numeric.String()
		}
	}
	parts := []string{}
	if videoFailureCodePattern.MatchString(code) {
		parts = append(parts, code)
	}
	if failure.Message != "" {
		parts = append(parts, failure.Message)
	}
	// The explicit message field can itself contain JSON-like diagnostics.
	// Cover quoted credential keys as well as the existing plain-text policy.
	detail := strings.Join(parts, ": ")
	for _, secret := range secrets {
		if secret != "" {
			detail = strings.ReplaceAll(detail, secret, "[已隐藏凭据]")
		}
	}
	detail = videoFailureQuotedCredentialPattern.ReplaceAllString(detail, "[已隐藏凭据]")
	return safeMiniMaxStatusMessage(detail, secrets...)
}
