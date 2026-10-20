package domain

import "testing"

func TestShotDialogueSpeakerProperty(t *testing.T) {
	for _, value := range []any{ID(), nil} {
		if e := ValidateEntityProperties("shot", Row{"notes": "跟着我。", "dialogueSpeakerId": value}); e != nil {
			t.Fatalf("valid speaker %v rejected: %v", value, e)
		}
	}
	for _, value := range []any{"", "女孩", "not-a-uuid", 12, true, []any{ID()}, Row{"id": ID()}} {
		if e := ValidateEntityProperties("shot", Row{"dialogueSpeakerId": value}); e == nil {
			t.Fatalf("invalid speaker %v accepted", value)
		}
	}
	for _, kind := range []string{"character", "location", "text", "note", "design", "audio", "video", "panel"} {
		for _, value := range []any{ID(), nil} {
			if e := ValidateEntityProperties(kind, Row{"dialogueSpeakerId": value}); e == nil {
				t.Fatalf("%s accepted shot-only speaker %v", kind, value)
			}
		}
	}
}
