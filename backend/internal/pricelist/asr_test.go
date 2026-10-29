package pricelist

import "testing"

func TestASRPublishedPriceRequiresVerifiedBoundedDuration(t *testing.T) {
	for _, tc := range []struct {
		seconds int
		credits int64
	}{{1, 1}, {4, 3}, {60, 42}, {500, 348}} {
		q, err := QuoteCall(Call{Modality: "asr", Model: "asr-1.0", DurationSeconds: tc.seconds})
		if err != nil || q.Credits != tc.credits || q.Version != "minimax-asr-list-2026-10-29" {
			t.Fatalf("%+v %v", q, err)
		}
	}
	for _, seconds := range []int{-1, 0, 501} {
		if _, err := QuoteCall(Call{Modality: "asr", Model: "asr-1.0", DurationSeconds: seconds}); err == nil {
			t.Fatal("unverified duration priced", seconds)
		}
	}
}
