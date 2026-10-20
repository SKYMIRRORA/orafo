package assets

import (
	"math"
	"strconv"
	"strings"
)

// probeDurationMillis preserves ffprobe format.duration (container seconds),
// flooring its decimal value to whole milliseconds without binary-float loss.
// It does not infer duration from frame rate, stream tails or sample counts.
// ffprobe's default output is an unsigned decimal for a known duration; absent,
// malformed, negative or unrepresentable values use the existing unknown zero.
func probeDurationMillis(raw string) int64 {
	if len(raw) == 0 || len(raw) > 64 {
		return 0
	}
	whole, fraction, decimal := strings.Cut(raw, ".")
	if whole == "" || decimal && fraction == "" {
		return 0
	}
	for _, part := range []string{whole, fraction} {
		for i := range len(part) {
			if part[i] < '0' || part[i] > '9' {
				return 0
			}
		}
	}
	seconds, err := strconv.ParseUint(whole, 10, 64)
	if err != nil || seconds > math.MaxInt64/1000 {
		return 0
	}
	var millis uint64
	for i := range 3 {
		millis *= 10
		if i < len(fraction) {
			millis += uint64(fraction[i] - '0')
		}
	}
	value := seconds*1000 + millis
	if value > math.MaxInt64 {
		return 0
	}
	return int64(value)
}
