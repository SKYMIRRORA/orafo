package domain

import (
	"encoding/json"
	"math"
	"testing"
)

func TestClipAudioFadesStrictAndZero(t *testing.T) {
	base := ClipAudioFades{1, "linear-amplitude", 4000, 0, 1000, 1000}
	b, _ := json.Marshal(base)
	var m map[string]any
	json.Unmarshal(b, &m)
	for _, name := range []string{"schemaVersion", "curve", "basisDurationTick", "offsetTick", "fadeInTick", "fadeOutTick"} {
		t.Run("missing-"+name, func(t *testing.T) {
			x := DecodeRow(m)
			delete(x, name)
			if _, e := ClipAudioFadesFrom(x); e == nil {
				t.Fatal("missing accepted")
			}
		})
	}
	for name, v := range map[string]any{"array": []any{}, "scalar": 2, "string": "x", "fraction": Row{"schemaVersion": 1, "curve": "linear-amplitude", "basisDurationTick": 4000, "offsetTick": 0, "fadeInTick": 0.5, "fadeOutTick": 0}, "unknown": Row{"schemaVersion": 1, "curve": "linear-amplitude", "basisDurationTick": 4000, "offsetTick": 0, "fadeInTick": 0, "fadeOutTick": 1, "basisTimebase": 1000}, "oversum": ClipAudioFades{1, "linear-amplitude", 4, 0, 3, 2}, "negative": ClipAudioFades{1, "linear-amplitude", 4, -1, 1, 2}, "endoffset": ClipAudioFades{1, "linear-amplitude", 4, 4, 1, 2}, "limit": ClipAudioFades{1, "linear-amplitude", 3600001, 0, 1, 2}} {
		t.Run(name, func(t *testing.T) {
			if _, e := ClipAudioFadesFrom(v); e == nil {
				t.Fatal("invalid accepted")
			}
		})
	}
	if v, e := NewClipAudioFades(Row{"fadeInTick": 0, "fadeOutTick": 0}, 3600001); e != nil || v != nil {
		t.Fatal(v, e)
	}
	if _, e := NewClipAudioFades(base, 4000); e == nil {
		t.Fatal("authored command accepted client window")
	}
	if v, e := ClipAudioFadesFrom(ClipAudioFades{1, "linear-amplitude", 4, 0, 0, 0}); e != nil || v != nil {
		t.Fatal(v, e)
	}
	if e := ValidateClipAudioFadesUse(&base, "media", "video", 4000, 1000, 1000); e == nil {
		t.Fatal("video usage accepted")
	}
	if e := ValidateClipAudioFadesUse(&base, "media", "audio", 4000, 1000, 1000); e != nil {
		t.Fatal(e)
	}
	if e := ValidateClipAudioFadesUse(&base, "media", "audio", 4000, 25, 1000); e == nil {
		t.Fatal("clock accepted")
	}
}
func fadeGain(s *ClipAudioFadesSamples, n int64) float64 {
	clamp := func(v float64) float64 { return math.Max(0, math.Min(1, v)) }
	a, b := 1.0, 1.0
	if s.FadeInSamples > 0 {
		a = clamp(float64(s.OffsetSamples+n) / float64(s.FadeInSamples-1))
	}
	if s.FadeOutSamples > 0 {
		b = clamp(float64(s.BasisSamples-1-s.OffsetSamples-n) / float64(s.FadeOutSamples-1))
	}
	return a * b
}
func TestClipAudioFadesWindowEndpointsAndRepeatedCrop(t *testing.T) {
	for _, v := range []ClipAudioFades{{1, "linear-amplitude", 4000, 0, 1000, 1000}, {1, "linear-amplitude", 4, 0, 1, 3}, {1, "linear-amplitude", 4, 0, 0, 4}, {1, "linear-amplitude", 4, 0, 4, 0}} {
		full, e := ResolveClipAudioFadesSamples(&v, v.BasisDurationTick)
		if e != nil {
			t.Fatal(e)
		}
		if v.FadeInTick > 0 && (fadeGain(full, 0) != 0 || fadeGain(full, full.FadeInSamples-1) != 1) {
			t.Fatal("in endpoint")
		}
		if v.FadeOutTick > 0 && (fadeGain(full, full.BasisSamples-1) != 0 || fadeGain(full, full.BasisSamples-full.FadeOutSamples) != 1) {
			t.Fatal("out endpoint")
		}
		for split := int64(1); split < v.BasisDurationTick; split += 137 {
			left, e := CropClipAudioFades(&v, v.BasisDurationTick, 0, split)
			if e != nil {
				t.Fatal(e)
			}
			right, e := CropClipAudioFades(&v, v.BasisDurationTick, split, v.BasisDurationTick-split)
			if e != nil {
				t.Fatal(e)
			}
			a, _ := ResolveClipAudioFadesSamples(left, split)
			b, _ := ResolveClipAudioFadesSamples(right, v.BasisDurationTick-split)
			for _, n := range []int64{0, a.DurationSamples - 1} {
				if fadeGain(a, n) != fadeGain(full, n) {
					t.Fatal("left restarted")
				}
			}
			for _, n := range []int64{0, b.DurationSamples / 2, b.DurationSamples - 1} {
				if fadeGain(b, n) != fadeGain(full, n+split*48) {
					t.Fatal("right restarted")
				}
			}
		}
	}
	v := ClipAudioFades{1, "linear-amplitude", 4000, 0, 1000, 1000}
	a, _ := CropClipAudioFades(&v, 4000, 500, 3000)
	b, e := CropClipAudioFades(a, 3000, 250, 2000)
	if e != nil || b.OffsetTick != 750 || b.BasisDurationTick != 4000 {
		t.Fatal(b, e)
	}
	for _, args := range [][3]int64{{3000, -1, 2000}, {3000, 0, 3001}, {3000, 1000, 2001}} {
		if _, e = CropClipAudioFades(a, args[0], args[1], args[2]); e == nil {
			t.Fatal("extension accepted")
		}
	}
}
