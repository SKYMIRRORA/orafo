package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestScriptSetterCandidateStrictCanonicalBoundary(t *testing.T) {
	valid := `{"reply":"候选","document":"林晓开门。","issues":[]}`
	for _, tc := range []struct{ raw, document string }{
		{valid, "林晓开门。"},
		{`{"reply":"候选","document":"\ud83d\ude42","issues":[]}`, "🙂"},
		{`{"reply":"候选","document":"\\ud800","issues":[]}`, `\ud800`},
		{`{"reply":"候选","document":"�","issues":[]}`, "�"},
	} {
		var proposal ScriptSetterCandidate
		if e := json.Unmarshal([]byte(tc.raw), &proposal); e != nil {
			t.Fatal("valid candidate rejected", e)
		}
		if proposal.Document == nil || *proposal.Document != tc.document {
			t.Fatal("valid Unicode was changed during strict decoding")
		}
	}
	for name, raw := range map[string]string{
		"duplicate":       `{"reply":"候选","document":"正文","issues":["冲突"],"issues":[]}`,
		"escaped alias":   `{"reply":"候选","document":"正文","issues":["冲突"],"iss\u0075es":[]}`,
		"case alias":      `{"Reply":"候选","document":"正文","issues":[]}`,
		"unknown":         strings.Replace(valid, `"reply":`, `"unknown":"x","reply":`, 1),
		"missing":         `{"document":"正文","issues":[]}`,
		"null document":   `{"reply":"候选","document":null,"issues":[]}`,
		"null issues":     `{"reply":"候选","document":"正文","issues":null}`,
		"wrong type":      `{"reply":"候选","document":"正文","issues":[1]}`,
		"trailing":        valid + ` {}`,
		"invalid utf8":    strings.Replace(valid, "林晓", "\xff", 1),
		"high surrogate":  strings.Replace(valid, "林晓", `\ud800`, 1),
		"low surrogate":   strings.Replace(valid, "林晓", `\udc00`, 1),
		"surrogate reply": strings.Replace(valid, "候选", `\ud800`, 1),
		"oversized":       strings.Replace(valid, "林晓", strings.Repeat("a", 128001), 1),
	} {
		t.Run(name, func(t *testing.T) {
			var proposal ScriptSetterCandidate
			if e := json.Unmarshal([]byte(raw), &proposal); e == nil {
				t.Fatal("ambiguous candidate crossed strict canonical boundary")
			}
		})
	}
}
