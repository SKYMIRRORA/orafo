package data

import (
	"strings"
	"testing"
)

func TestInterviewMethodCoverLayoutPreservesFullCopyAndRejectsUnreadableOverflow(t *testing.T) {
	copy := strings.Repeat("合成封面原话", 24)
	fitted, size, e := interviewCoverLayout(copy, 920, 440, 74, 24, 1.25)
	if e != nil || size < 24 || strings.ReplaceAll(fitted, "\n", "") != copy {
		t.Fatal("cover lost full reviewed copy or shrank below readable minimum", e, size)
	}
	if _, _, e = interviewCoverLayout("原话"+strings.Repeat("\n", 118), 920, 440, 74, 24, 1.25); e == nil {
		t.Fatal("unreadable multiline overflow silently adopted")
	}
}
