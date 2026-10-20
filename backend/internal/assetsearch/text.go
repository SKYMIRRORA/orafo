package assetsearch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"orafo/internal/domain"
	"strings"
	"unicode"
	"unicode/utf8"
)

func digestText(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}
func NormalizeQuery(in domain.AssetSearchQuery) (domain.AssetSearchQuery, error) {
	if !utf8.ValidString(in.Q) {
		return in, domain.E("invalid_argument", "关键词必须是有效UTF-8文字")
	}
	in.Q = strings.TrimSpace(in.Q)
	if in.Media == "" {
		in.Media = "all"
	}
	if in.Source == "" {
		in.Source = "all"
	}
	if n := utf8.RuneCountInString(in.Q); n < 1 || n > domain.CurrentAssetSearchLimits().QueryCp {
		return in, domain.E("invalid_argument", "请输入1至120个字符的关键词")
	}
	if !oneOf(in.Media, "all", "image", "video", "audio", "text", "other") || !oneOf(in.Source, "all", "metadata", "text", "transcript") {
		return in, domain.E("invalid_argument", "素材类别或依据来源无效")
	}
	return in, nil
}
func oneOf(value string, values ...string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

type literalMatcher struct {
	query  []rune
	prefix []int
}

func newMatcher(query string) literalMatcher {
	q := []rune(query)
	for i := range q {
		q[i] = unicode.ToLower(q[i])
	}
	p := make([]int, len(q))
	for i, j := 1, 0; i < len(q); i++ {
		for j > 0 && q[i] != q[j] {
			j = p[j-1]
		}
		if q[i] == q[j] {
			j++
		}
		p[i] = j
	}
	return literalMatcher{q, p}
}

type matchedWindow struct {
	excerpt domain.AssetSearchExcerpt
	matches []domain.AssetSearchRange
	omitted int
	total   int
}

// Linear-time matching; retain at most20 ranges in one bounded window. The total
// is published only after the entire source container has been examined.
func (m literalMatcher) scan(ctx context.Context, text []rune, offset, windowSize int, anchor *int) (matchedWindow, error) {
	out := matchedWindow{matches: []domain.AssetSearchRange{}}
	start, end := -1, -1
	setWindow := func(at int) {
		start = max(0, at-120)
		end = min(len(text), start+windowSize)
		start = max(0, min(start, end-windowSize))
	}
	if anchor != nil {
		setWindow(*anchor - offset)
	}
	for i, j := 0, 0; i < len(text); i++ {
		if i%1024 == 0 {
			if e := ctx.Err(); e != nil {
				return matchedWindow{}, e
			}
		}
		r := unicode.ToLower(text[i])
		for j > 0 && r != m.query[j] {
			j = m.prefix[j-1]
		}
		if r == m.query[j] {
			j++
		}
		if j == len(m.query) {
			at := i - j + 1
			out.total++
			if start < 0 {
				setWindow(at)
			}
			if at >= start && i+1 <= end && len(out.matches) < domain.CurrentAssetSearchLimits().MatchesPerSource {
				out.matches = append(out.matches, domain.AssetSearchRange{StartCp: offset + at, EndCp: offset + i + 1})
			}
			j = m.prefix[j-1]
		}
	}
	if e := ctx.Err(); e != nil {
		return matchedWindow{}, e
	}
	if start < 0 {
		return out, nil
	}
	out.omitted = out.total - len(out.matches)
	out.excerpt = domain.AssetSearchExcerpt{Text: string(text[start:end]), StartCp: offset + start, EndCp: offset + end, ClippedBefore: start > 0, ClippedAfter: end < len(text)}
	return out, nil
}

func decodeOriginal(bytes []byte) ([]rune, error) {
	if !utf8.Valid(bytes) {
		return nil, domain.E("invalid_encoding", "文字原件不是有效UTF-8，未使用替代字符建立依据")
	}
	text := strings.TrimPrefix(string(bytes), "\ufeff")
	return []rune(text), nil
}

// Paragraph numbers start at1. Absolute scalar positions refer to the original
// decoded text after only the leading BOM has been removed. Internal CRLF stays.
func eachParagraph(ctx context.Context, text []rune, visit func(number, start, end int) bool) error {
	start, lastEnd, number := -1, 0, 0
	flush := func() bool {
		if start < 0 {
			return true
		}
		number++
		ok := visit(number, start, lastEnd)
		start = -1
		return ok
	}
	for line := 0; line < len(text); {
		if e := ctx.Err(); e != nil {
			return e
		}
		end := line
		for end < len(text) && text[end] != '\n' {
			if end%1024 == 0 {
				if e := ctx.Err(); e != nil {
					return e
				}
			}
			end++
		}
		bodyEnd := end
		if bodyEnd > line && text[bodyEnd-1] == '\r' {
			bodyEnd--
		}
		blank := true
		for i, r := range text[line:bodyEnd] {
			if i%1024 == 0 {
				if e := ctx.Err(); e != nil {
					return e
				}
			}
			if !unicode.IsSpace(r) {
				blank = false
				break
			}
		}
		if blank {
			if !flush() {
				return nil
			}
		} else {
			if start < 0 {
				start = line
			}
			lastEnd = bodyEnd
		}
		line = end + 1
	}
	flush()
	return ctx.Err()
}
