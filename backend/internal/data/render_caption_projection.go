package data

import "orafo/internal/domain"

// Stored JSON maps and the typed render plan marshal fields in different
// orders. Decode the complete style before comparing values; never change a
// saved plan's digest or accept malformed/unknown style fields.
func renderCaptionStyleMatches(value any, want *domain.CaptionStyle) bool {
	if want == nil {
		return false
	}
	got, err := domain.CaptionStyleFrom(value)
	if err != nil {
		return false
	}
	if got == nil {
		fallback := domain.DefaultCaptionStyle()
		got = &fallback
	}
	return *got == *want
}
