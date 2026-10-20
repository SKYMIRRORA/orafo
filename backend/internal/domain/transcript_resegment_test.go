package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTranscriptResegmentStrictWire(t *testing.T) {
	valid := `{"transcriptId":"t","reason":"回听","resegment":{"sourceSegmentIds":["old"],"confirmTiming":true,"segments":[{"id":"new","sourceSegmentIds":["old"],"startTick":0,"endTick":1000,"text":"句子","speakerId":"s1"}]}}`
	var v FilmTranscriptCorrectInputV1
	if e := json.Unmarshal([]byte(valid), &v); e != nil || v.Resegment == nil {
		t.Fatal(e)
	}
	cases := map[string]string{
		"missing start":       strings.Replace(valid, `"startTick":0,`, "", 1),
		"null start":          strings.Replace(valid, `"startTick":0`, `"startTick":null`, 1),
		"fractional time":     strings.Replace(valid, `"startTick":0`, `"startTick":0.5`, 1),
		"provider confidence": strings.Replace(valid, `"speakerId":"s1"`, `"speakerId":"s1","confidence":0.99`, 1),
		"alignment spoof":     strings.Replace(valid, `"speakerId":"s1"`, `"speakerId":"s1","alignment":"provider"`, 1),
		"duplicate time":      strings.Replace(valid, `"endTick":1000`, `"endTick":1000,"endTick":2000`, 1),
		"missing origins":     strings.Replace(valid, `"sourceSegmentIds":["old"],"startTick"`, `"startTick"`, 1),
		"null origins":        strings.Replace(valid, `"sourceSegmentIds":["old"]`, `"sourceSegmentIds":null`, 1),
		"missing confirm":     strings.Replace(valid, `"confirmTiming":true,`, "", 1),
		"ambiguous":           strings.Replace(valid, `"reason":"回听"`, `"reason":"回听","patches":[]`, 1),
		"no mode":             `{"transcriptId":"t","reason":"回听"}`,
		"null mode":           `{"transcriptId":"t","reason":"回听","resegment":null}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			var out FilmTranscriptCorrectInputV1
			if json.Unmarshal([]byte(raw), &out) == nil {
				t.Fatal("invalid wire accepted", raw)
			}
		})
	}
	// Unconfirmed is a typed input; the transaction rejects it explicitly, rather
	// than silently converting the author's missing confirmation into true.
	if e := json.Unmarshal([]byte(strings.Replace(valid, `"confirmTiming":true`, `"confirmTiming":false`, 1)), &v); e != nil || v.Resegment.ConfirmTiming {
		t.Fatal(e)
	}
	var old FilmTranscriptCorrectInputV1
	if e := json.Unmarshal([]byte(`{"transcriptId":"t","reason":"旧校正","patches":[{"id":"s","text":"保留"}]}`), &old); e != nil || len(old.Patches) != 1 {
		t.Fatal("legacy correction", e)
	}
}
