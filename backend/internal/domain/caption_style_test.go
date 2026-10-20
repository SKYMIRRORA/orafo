package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCaptionStyleExplicitRulesAndReading(t *testing.T) {
	s := DefaultCaptionStyle()
	b, _ := json.Marshal(s)
	var row Row
	json.Unmarshal(b, &row)
	if _, e := CaptionStyleFrom(row); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"enforceSafeArea", "xBP", "fontId"} {
		copy := cloneCaptionTestRow(row)
		delete(copy, key)
		if _, e := CaptionStyleFrom(copy); e == nil {
			t.Fatal("missing rule accepted", key)
		}
		copy[key] = nil
		if _, e := CaptionStyleFrom(copy); e == nil {
			t.Fatal("null rule accepted", key)
		}
	}
	for key, value := range (Row{"anchor": 0, "xBP": 10001, "outlineBP": 151, "fontSizeBP": 99, "fontId": "system-font", "fill": "{bad}", "automaticOcclusion": true}) {
		copy := cloneCaptionTestRow(row)
		copy[key] = value
		if _, e := CaptionStyleFrom(copy); e == nil {
			t.Fatal("unsupported style accepted", key)
		}
	}
	if _, e := CaptionStyleFrom(nil); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"", strings.Repeat("中", 2001), "x\x00y"} {
		if ValidateStyledCaption(text, 0, 1000) == nil {
			t.Fatal("invalid text accepted")
		}
	}
	stats := CaptionReadingStats("中文，\r\n第二行。", 0, 500)
	if stats.Characters != 7 || stats.Lines != 2 || !stats.Short || stats.CharactersPerSecond != 14 {
		t.Fatal(stats)
	}
}

func cloneCaptionTestRow(r Row) Row {
	v := Row{}
	for k, b := range r {
		v[k] = b
	}
	return v
}
