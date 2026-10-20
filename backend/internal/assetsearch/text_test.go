package assetsearch

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestLiteralEvidenceKeepsUnicodeSourcePositions(t *testing.T) {
	original := []byte("\xef\xbb\xbf\r\n  😀A红色e\u0301\r\n第二行红色\r\n \t\r\n最后红色\r\n")
	text, e := decodeOriginal(original)
	if e != nil {
		t.Fatal(e)
	}
	type part struct {
		number, start, end int
		text               string
	}
	var parts []part
	eachParagraph(context.Background(), text, func(number, start, end int) bool {
		parts = append(parts, part{number, start, end, string(text[start:end])})
		return true
	})
	if len(parts) != 2 || parts[0].text != "  😀A红色e\u0301\r\n第二行红色" || parts[1].text != "最后红色" || parts[0].start != 2 {
		t.Fatal(parts)
	}
	for _, p := range parts {
		w, e := newMatcher("红色").scan(context.Background(), text[p.start:p.end], p.start, 600, nil)
		if e != nil || w.total == 0 {
			t.Fatal(w, e)
		}
		for _, m := range w.matches {
			if string(text[m.StartCp:m.EndCp]) != "红色" || string([]rune(w.excerpt.Text)[m.StartCp-w.excerpt.StartCp:m.EndCp-w.excerpt.StartCp]) != "红色" {
				t.Fatal(m, w)
			}
		}
	}
	lower, e := newMatcher("a红").scan(context.Background(), text, 0, 600, nil)
	if e != nil || lower.total != 1 {
		t.Fatal(lower, e)
	}
}
func TestLiteralEvidenceBoundsRangesWithoutLosingCounts(t *testing.T) {
	source := []rune(strings.Repeat("a", 100000))
	w, e := newMatcher("aa").scan(context.Background(), source, 500, 600, nil)
	if e != nil || w.total != 99999 || len(w.matches) != 20 || w.omitted != 99979 || len([]rune(w.excerpt.Text)) != 600 || !w.excerpt.ClippedAfter {
		t.Fatal(w.total, len(w.matches), w.omitted, e)
	}
	at := 50300
	window, e := newMatcher("aa").scan(context.Background(), source, 500, 2000, &at)
	if e != nil || window.excerpt.StartCp <= 500 || window.matches[0].StartCp < window.excerpt.StartCp {
		t.Fatal(window, e)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = newMatcher("z").scan(cancelled, source, 0, 600, nil); e == nil {
		t.Fatal("cancelled scan published a precise count")
	}
}
func TestLiteralEvidenceRejectsInvalidUnicodeAndUnsupportedQueries(t *testing.T) {
	if _, e := decodeOriginal([]byte{0xff}); e == nil {
		t.Fatal("invalid UTF8 accepted")
	}
	for _, q := range []domain.AssetSearchQuery{{Q: string([]byte{0xff})}, {Q: " "}, {Q: strings.Repeat("字", 121)}, {Q: "字", Media: "any"}, {Q: "字", Source: "ocr"}} {
		if _, e := NormalizeQuery(q); e == nil {
			t.Fatal(q)
		}
	}
	q, e := NormalizeQuery(domain.AssetSearchQuery{Q: "  红色 ", Media: "text"})
	if e != nil || q.Q != "红色" || q.Source != "all" {
		t.Fatal(q, e)
	}
}
