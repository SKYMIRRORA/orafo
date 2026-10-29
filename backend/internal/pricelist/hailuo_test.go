package pricelist

import "testing"

func TestHailuoPerVideoQuotes(t *testing.T) {
	for _, tc := range []struct {
		model, res      string
		seconds, images int
		credits         int64
	}{
		{"MiniMax-Hailuo-2.3", "768P", 6, 0, 2000}, {"MiniMax-Hailuo-02", "768P", 10, 1, 4000}, {"MiniMax-Hailuo-2.3", "1080P", 6, 0, 3500},
		{"MiniMax-Hailuo-2.3-Fast", "768P", 6, 1, 1350}, {"MiniMax-Hailuo-2.3-Fast", "768P", 10, 1, 2250}, {"MiniMax-Hailuo-2.3-Fast", "1080P", 6, 1, 2310},
	} {
		q, err := QuoteCall(Call{Modality: "video", Model: tc.model, Resolution: tc.res, DurationSeconds: tc.seconds, InputImages: tc.images})
		if err != nil || q.Credits != tc.credits || q.Version != "hailuo-video-list-2026-10-29" {
			t.Fatalf("%+v %+v %v", tc, q, err)
		}
	}
	for _, c := range []Call{{Modality: "video", Model: "MiniMax-Hailuo-2.3", Resolution: "1080P", DurationSeconds: 10}, {Modality: "video", Model: "MiniMax-Hailuo-2.3-Fast", Resolution: "768P", DurationSeconds: 6}, {Modality: "video", Model: "MiniMax-Hailuo-unknown", Resolution: "768P", DurationSeconds: 6}} {
		if _, err := QuoteCall(c); err == nil {
			t.Fatal("unpriced call", c)
		}
	}
}
