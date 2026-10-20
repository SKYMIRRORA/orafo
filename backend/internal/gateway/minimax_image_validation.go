package gateway

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This is the exact string sent to image providers, including message separators.
func imagePrompt(r Request) string {
	parts := make([]string, 0, len(r.Messages))
	for _, message := range r.Messages {
		parts = append(parts, message.Content)
	}
	return strings.Join(parts, "\n\n")
}

func (g *Gateway) validateMiniMaxImagePrompt(r Request) error {
	if r.Modality != "image" || r.ImageEdit != nil {
		return nil
	}
	if r.ImageProvider != "" {
		route, ok := g.lookupImageProvider(r.ImageProvider)
		if !ok || route.Protocol != "minimax" {
			return nil
		}
	} else if g.ImageProtocol != "minimax" {
		return nil
	}
	characters := utf8.RuneCountInString(imagePrompt(r))
	if characters > 1500 {
		return &Error{"IMAGE_PROMPT_TOO_LONG", fmt.Sprintf("图像提示词共 %d 个 Unicode 字符，MiniMax 上限为 1500。请缩短制作说明或明确准备更短的已确认设定后重新核对；未发送图像请求，原内容保持完整。", characters), "not_dispatched", false}
	}
	return nil
}

var providerCredentialPattern = regexp.MustCompile(`(?i)(authorization|api[_ -]?key|access[_ -]?token|token|password|secret)\s*[:=]\s*(?:bearer\s+)?[^\s,;]+|bearer\s+[^\s,;]+`)
var providerURLPattern = regexp.MustCompile(`(?i)https?://[^\s]+`)
var providerOpaquePattern = regexp.MustCompile(`[A-Za-z0-9_+/=-]{40,}`)

// Provider messages may echo credentials or URLs. Redact before truncating so
// even a partially displayed diagnostic cannot reveal a configured API key.
func safeMiniMaxStatusMessage(message string, secrets ...string) string {
	for _, secret := range secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[已隐藏凭据]")
		}
	}
	message = providerCredentialPattern.ReplaceAllString(message, "[已隐藏凭据]")
	message = providerURLPattern.ReplaceAllString(message, "[已隐藏链接]")
	message = providerOpaquePattern.ReplaceAllString(message, "[已隐藏标识]")
	message = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, message)
	message = strings.Join(strings.Fields(message), " ")
	runes := []rune(message)
	if len(runes) > 240 {
		message = string(runes[:240]) + "…"
	}
	return message
}
