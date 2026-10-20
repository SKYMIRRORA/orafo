package assets

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestProbeDurationMillisExactFloor(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int64
	}{
		{"1.001000", 1001}, {"1.003000", 1003}, {"1.009000", 1009},
		{"1.001021", 1001}, // 48,049 samples / 48 kHz as printed by ffprobe.
		{"1.001999", 1001}, {"0.999999", 999}, {"0.000999", 0},
		{"0.001000", 1}, {"0.001999", 1}, {"1.999999", 1999},
		{"33.366667", 33366}, // 1,000 video ticks at 1001/30000.
		{"0", 0}, {"2", 2000}, {"2.1", 2100}, {"2.01", 2010},
		{"0002.0100", 2010}, {"600.000000", 600000},
		{"9223372036854775.807999", math.MaxInt64},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			if got := probeDurationMillis(tc.raw); got != tc.want {
				t.Fatalf("%q: got %d ms, want %d", tc.raw, got, tc.want)
			}
		})
	}
}

func TestProbeDurationMillisUnknownAndInvalid(t *testing.T) {
	for _, raw := range []string{
		"", "N/A", "NaN", "Inf", "+Inf", "-1.001000", "+1.001000",
		"1e3", "0x10", "1/2", "1.2.3", "1.", ".001", " 1.001", "1.001 ",
		"1.001x", "9223372036854775.808", "9223372036854776", "18446744073709551616",
		strings.Repeat("0", 65),
	} {
		t.Run(raw, func(t *testing.T) {
			if got := probeDurationMillis(raw); got != 0 {
				t.Fatalf("%q produced nonzero unknown duration %d", raw, got)
			}
		})
	}
}

func TestProbeDurationMillisRegressionIsBinaryTruncation(t *testing.T) {
	seconds, err := strconv.ParseFloat("1.001000", 64)
	if err != nil {
		t.Fatal(err)
	}
	if old := int64(seconds * 1000); old != 1000 {
		t.Fatalf("expected the existing binary-float regression, got %d", old)
	}
	if got := probeDurationMillis("1.001000"); got != 1001 {
		t.Fatalf("the same probe value must preserve 1001 ms, got %d", got)
	}
}
