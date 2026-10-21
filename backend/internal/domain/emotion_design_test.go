package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func emotionDomainSave() EmotionDesignSaveInput {
	id := ID()
	quote := "🙂交钥匙"
	return EmotionDesignSaveInput{EntityID: id, RecordID: ID(), Source: &EmotionSource{Kind: "entity", ID: id, Revision: 1, SHA256: ScriptHash("她🙂交钥匙。")}, Intent: EmotionIntent{Medium: "text", Primary: []string{"痛苦"}, Secondary: []string{}, Constraints: []string{}}, Beats: []EmotionBeat{{ID: ID(), Title: "交接", Anchor: EmotionAnchor{SourceKind: "entity", SourceID: id, SourceRevision: 1, Start: 1, End: 5, Quote: quote, SHA256: ScriptHash(quote)}}}, Reveals: []EmotionReveal{}}
}

func TestEmotionDomainStrictUnicodeAndBounds(t *testing.T) {
	in := emotionDomainSave()
	raw, _ := json.Marshal(in)
	if _, err := DecodeEmotionDesignSave(raw); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{
		"duplicate":          []byte(strings.Replace(string(raw), `"entityId":`, `"entityId":"`+ID()+`","entityId":`, 1)),
		"unknown":            []byte(strings.Replace(string(raw), `"intent":{`, `"intent":{"review":"伪造",`, 1)),
		"null":               []byte(strings.Replace(string(raw), `"beats":[`, `"beats":null,"unused":[`, 1)),
		"unpaired surrogate": []byte(strings.Replace(string(raw), `"交接"`, `"\ud800"`, 1)),
		"NUL":                []byte(strings.Replace(string(raw), `"交接"`, `"交\u0000接"`, 1)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeEmotionDesignSave(bad); err == nil {
				t.Fatal("invalid JSON accepted")
			}
		})
	}
	in.Beats[0].Anchor.End++
	raw, _ = json.Marshal(in)
	if _, err := DecodeEmotionDesignSave(raw); err == nil {
		t.Fatal("UTF16-style range accepted as scalar")
	}
	in = emotionDomainSave()
	in.Source = nil
	raw, _ = json.Marshal(in)
	if _, err := DecodeEmotionDesignSave(raw); err == nil {
		t.Fatal("unbound beat accepted")
	}
	in.Beats = []EmotionBeat{}
	raw, _ = json.Marshal(in)
	if _, err := DecodeEmotionDesignSave(raw); err != nil {
		t.Fatal("intent-only null source rejected", err)
	}
	in = emotionDomainSave()
	in.Beats[0].Anchor.SourceKind = "script"
	raw, _ = json.Marshal(in)
	if _, err := DecodeEmotionDesignSave(raw); err == nil {
		t.Fatal("missing canonical block accepted")
	}
	in = emotionDomainSave()
	in.Intent.Primary = []string{"a", "b", "c"}
	raw, _ = json.Marshal(in)
	if _, err := DecodeEmotionDesignSave(raw); err == nil {
		t.Fatal("three main emotions accepted")
	}
}

func TestEmotionEntityTextKeepsOriginalBytes(t *testing.T) {
	for _, raw := range []string{"  她\r\n🙂\r交钥匙。  ", `{"text":"不能猜"}`, `{"format":"other","text":"不能猜"}`, `{"format":"orafo-script-v1","text":12}`} {
		if EmotionEntityText(raw) != raw {
			t.Fatalf("original prose changed %q", raw)
		}
	}
	if got := EmotionEntityText(`{"format":"orafo-script-v1","text":" 她\r\n🙂 "}`); got != " 她\r\n🙂 " {
		t.Fatalf("known script envelope %q", got)
	}
}
