package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func longVideoFinalFixture() (domain.LongVideoMethodInputV1, []LongVideoVariantMaterialV1) {
	in := domain.LongVideoMethodInputV1{Source: domain.LongVideoMethodSourceSelectionV1{Transcripts: []domain.LongVideoMethodTranscriptRefV1{{TranscriptID: domain.ID(), Revision: 1, ContentSHA256: strings.Repeat("a", 64)}}}, Goal: "保留完整上下文", TargetAudience: "第一次观看的观众", Count: 1, MinDurationTick: 5000, MaxDurationTick: 6000, Formats: []string{"vertical", "horizontal"}, ProtectedRanges: []domain.LongVideoMethodProtectedRangeV1{{ID: domain.ID(), StartTick: 4000, EndTick: 8000, Reason: "条件与结论需要连续保留"}}, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}
	out := []LongVideoVariantMaterialV1{}
	for _, format := range in.Formats {
		entity, take, asset, track := domain.ID(), domain.ID(), domain.ID(), domain.ID()
		v := LongVideoVariantMaterialV1{Output: domain.LongVideoOutputV1{ShortKey: "s1", Format: format, EntityID: entity, TakeID: take}, Source: domain.LongVideoMethodSourceV1{Media: domain.TranscriptSource{AssetID: asset}}, Snapshot: domain.Snapshot{Takes: []domain.Row{{"id": take, "assetId": asset}}, Tracks: []domain.Row{{"id": track, "muted": false}}}}
		for i, start := range []int{0, 4000, 6000} {
			v.Snapshot.Clips = append(v.Snapshot.Clips, domain.Row{"id": domain.ID(), "kind": "media", "entityId": entity, "takeId": take, "trackId": track, "sourceInTick": start, "sourceTimebase": 1000, "startTick": i * 2000, "timebase": 1000, "durationTick": 2000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1})
		}
		out = append(out, v)
	}
	return in, out
}
func TestLongVideoFinalCurrentMediaProtectsEveryRatioOrderAndPauses(t *testing.T) {
	in, original := longVideoFinalFixture()
	if e := ValidateLongVideoFinalContexts(in, original); e != nil {
		t.Fatal(e)
	}
	cases := map[string]func([]LongVideoVariantMaterialV1){
		"missing-horizontal-context": func(v []LongVideoVariantMaterialV1) { v[1].Snapshot.Clips = v[1].Snapshot.Clips[:1] },
		"caption-is-not-media": func(v []LongVideoVariantMaterialV1) {
			v[0].Snapshot.Clips = v[0].Snapshot.Clips[:1]
			v[0].Snapshot.Captions = []domain.Row{{"text": "禁删上下文仍在字幕里"}}
		},
		"remove-one-ms-pause": func(v []LongVideoVariantMaterialV1) {
			v[0].Snapshot.Clips[2]["sourceInTick"] = 6001
			v[0].Snapshot.Clips[2]["durationTick"] = 1999
		},
		"reverse-condition-and-conclusion": func(v []LongVideoVariantMaterialV1) {
			v[0].Snapshot.Clips[1]["startTick"] = 4000
			v[0].Snapshot.Clips[2]["startTick"] = 2000
		},
		"insert-unrelated-gap":     func(v []LongVideoVariantMaterialV1) { v[0].Snapshot.Clips[2]["startTick"] = 4001 },
		"mute-protected-clip":      func(v []LongVideoVariantMaterialV1) { v[0].Snapshot.Clips[1]["volume"] = 0 },
		"mute-original-track":      func(v []LongVideoVariantMaterialV1) { v[0].Snapshot.Tracks[0]["muted"] = true },
		"different-original-asset": func(v []LongVideoVariantMaterialV1) { v[0].Snapshot.Takes[0]["assetId"] = domain.ID() },
		"duplicate-ratio":          func(v []LongVideoVariantMaterialV1) { v[1].Output.Format = "vertical" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			// Keep typed source identities; Snapshot is server-only and is the
			// graph being mutated. The minimal source fixture is deliberately not
			// a wire DTO (its complete transcript collection is irrelevant here).
			v := append([]LongVideoVariantMaterialV1{}, original...)
			for i := range v {
				b, _ := json.Marshal(original[i].Snapshot)
				if e := json.Unmarshal(b, &v[i].Snapshot); e != nil {
					t.Fatal(e)
				}
			}
			change(v)
			if e := ValidateLongVideoFinalContexts(in, v); e == nil {
				t.Fatal("changed current media falsely retained protected context")
			}
		})
	}
}
func TestLongVideoFinalGraphDoesNotConfuseReviewHistoryWithEditableChanges(t *testing.T) {
	_, v := longVideoFinalFixture()
	s := v[0].Snapshot
	original := LongVideoFinalGraphDigest(s)
	s.Reviews = []domain.Row{{"status": "approved"}}
	s.Assets = []domain.Row{{"id": domain.ID(), "purpose": "delivery-subtitles"}}
	s.Project.Revision++
	s.Clips[0], s.Clips[1] = s.Clips[1], s.Clips[0]
	if LongVideoFinalGraphDigest(s) != original {
		t.Fatal("review/auxiliary order changed actual graph digest")
	}
	s.Clips[0]["volume"] = 0.5
	if LongVideoFinalGraphDigest(s) == original {
		t.Fatal("real gain change not detected")
	}
}
