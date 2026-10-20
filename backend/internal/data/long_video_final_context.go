package data

import (
	"math/big"
	"sort"

	"orafo/internal/domain"
)

type longVideoFinalSpan struct {
	sourceStart, sourceEnd, timelineStart, timelineEnd *big.Rat
	audible                                            bool
}

// ValidateLongVideoFinalContexts checks the actual current media cuts, after
// independent timeline edits. A sentence copied into captions is never media
// coverage. Every output ratio must retain each mandatory original context in
// at least one short, in order and without deleting a pause between its parts.
func ValidateLongVideoFinalContexts(input domain.LongVideoMethodInputV1, variants []LongVideoVariantMaterialV1) error {
	if input.Validate() != nil || len(variants) != input.Count*len(input.Formats) {
		return domain.E("long_video_final_incomplete", "需要全部实际独立短片版本")
	}
	seen := map[string]bool{}
	covered := map[string]map[string]bool{}
	for _, format := range input.Formats {
		covered[format] = map[string]bool{}
	}
	for _, v := range variants {
		key := v.Output.ShortKey + ":" + v.Output.Format
		if seen[key] || covered[v.Output.Format] == nil {
			return domain.E("long_video_final_incomplete", "短片版本身份重复或比例不同")
		}
		seen[key] = true
		original := false
		for _, take := range v.Snapshot.Takes {
			if domain.String(take, "id") == v.Output.TakeID && domain.String(take, "assetId") == v.Source.Media.AssetID {
				original = true
			}
		}
		if !original {
			return domain.E("long_video_source_changed", "当前短片原素材引用不同")
		}
		spans := []longVideoFinalSpan{}
		tracks := map[string]domain.Row{}
		for _, r := range v.Snapshot.Tracks {
			tracks[domain.String(r, "id")] = r
		}
		for _, row := range v.Snapshot.Clips {
			if domain.String(row, "kind") != "media" || domain.String(row, "takeId") != v.Output.TakeID || domain.String(row, "entityId") != v.Output.EntityID {
				continue
			}
			from, to, e := storyClipSourceMS(fromAPI(row))
			if e != nil {
				return e
			}
			start := int64(domain.Number(row, "startTick"))
			duration := int64(domain.Number(row, "durationTick"))
			tb := int64(domain.Number(row, "timebase"))
			if start < 0 || duration <= 0 || tb <= 0 {
				return domain.E("long_video_final_invalid", "实际时间线切口无效")
			}
			track, ok := tracks[domain.String(row, "trackId")]
			if !ok {
				return domain.E("long_video_final_invalid", "实际片段所属轨道缺失")
			}
			audible := domain.Number(row, "volume") > 0 && track["muted"] != true && track["enabled"] != false
			timelineStart := new(big.Int).Mul(big.NewInt(start), big.NewInt(1000))
			timelineEnd := new(big.Int).Add(big.NewInt(start), big.NewInt(duration))
			timelineEnd.Mul(timelineEnd, big.NewInt(1000))
			spans = append(spans, longVideoFinalSpan{from, to, new(big.Rat).SetFrac(timelineStart, big.NewInt(tb)), new(big.Rat).SetFrac(timelineEnd, big.NewInt(tb)), audible})
		}
		sort.Slice(spans, func(i, j int) bool { return spans[i].timelineStart.Cmp(spans[j].timelineStart) < 0 })
		for _, p := range input.ProtectedRanges {
			left, right := new(big.Rat).SetInt64(p.StartTick), new(big.Rat).SetInt64(p.EndTick)
			pieces := []longVideoFinalSpan{}
			for _, s := range spans {
				if s.sourceStart.Cmp(right) < 0 && s.sourceEnd.Cmp(left) > 0 {
					pieces = append(pieces, s)
				}
			}
			if len(pieces) == 0 {
				continue
			}
			cursor := new(big.Rat).Set(left)
			var prior *longVideoFinalSpan
			for i := range pieces {
				s := &pieces[i]
				if !s.audible || s.sourceStart.Cmp(cursor) > 0 || s.sourceEnd.Cmp(cursor) <= 0 {
					return domain.E("long_video_protection_violation", "实际短片截断、重复或静音了禁删上下文")
				}
				if prior != nil && (s.sourceStart.Cmp(prior.sourceEnd) != 0 || s.timelineStart.Cmp(prior.timelineEnd) != 0) {
					return domain.E("long_video_protection_violation", "禁删上下文必须保持原顺序和连续切口")
				}
				cursor.Set(s.sourceEnd)
				prior = s
			}
			if cursor.Cmp(right) < 0 {
				return domain.E("long_video_protection_violation", "实际短片未完整保留禁删上下文")
			}
			covered[v.Output.Format][p.ID] = true
		}
	}
	for _, format := range input.Formats {
		for i := 1; i <= input.Count; i++ {
			key := "s" + big.NewInt(int64(i)).String() + ":" + format
			if !seen[key] {
				return domain.E("long_video_final_incomplete", "原短片或比例缺失")
			}
		}
		for _, p := range input.ProtectedRanges {
			if !covered[format][p.ID] {
				return domain.E("long_video_protection_violation", "每种比例至少一条实际短片必须完整保留全部禁删范围")
			}
		}
	}
	return nil
}

// Only original editable/rendered resources participate. Review history and
// generated delivery auxiliary assets must not make a rendered graph appear
// changed, while gain, captions, crop, native cover layers and source references
// do. Sorting does not erase identity, revision or content changes.
func LongVideoFinalGraphDigest(s domain.Snapshot) string {
	rows := func(in []domain.Row) []domain.Row {
		out := append([]domain.Row{}, in...)
		sort.Slice(out, func(i, j int) bool { return domain.String(out[i], "id") < domain.String(out[j], "id") })
		return out
	}
	return domain.LongVideoMethodHash(domain.Row{"branchId": s.Project.BranchID, "timelineId": s.Project.TimelineID, "timeline": s.Timeline, "entities": rows(s.Entities), "takes": rows(s.Takes), "tracks": rows(s.Tracks), "clips": rows(s.Clips), "captions": rows(s.Captions), "paperEdits": rows(s.PaperEdits), "transcripts": rows(s.Transcripts), "scripts": rows(s.Scripts), "relations": rows(s.Relations), "referenceBindings": rows(s.ReferenceBindings), "speechDocuments": rows(s.SpeechDocuments), "pronunciationDictionaries": rows(s.PronunciationDictionaries)})
}
