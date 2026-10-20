package data

import (
	"math/big"
	"orafo/internal/domain"
	"strings"
)

func newRatInt(v int64) *big.Rat { return new(big.Rat).SetInt64(v) }
func storyClipSourceMS(clip domain.Row) (*big.Rat, *big.Rat, error) {
	rate, e := rateRat(asRow(clip["playback_rate"]))
	if e != nil {
		return nil, nil, e
	}
	tb, stb := int64(domain.Number(clip, "timebase")), int64(domain.Number(clip, "source_timebase"))
	if tb <= 0 || stb <= 0 || domain.Number(clip, "duration_tick") <= 0 {
		return nil, nil, storyActionConflict("原使用的时间基准或时长无效")
	}
	start := new(big.Rat).Mul(newRatInt(int64(domain.Number(clip, "source_in_tick"))), new(big.Rat).SetFrac64(1000, stb))
	duration := new(big.Rat).Mul(newRatInt(int64(domain.Number(clip, "duration_tick"))), new(big.Rat).SetFrac64(1000, tb))
	duration.Mul(duration, rate)
	return start, new(big.Rat).Add(start, duration), nil
}

// Enumerate every nonempty segment which maps into the actual source interval.
// Existing captions alone cannot prove completeness, and speech segment IDs
// are never used as ASR segment IDs. The author selects the transcript by
// applying its captions; ambiguous mixed transcripts remain blocked.
func storyCheckEditCaptions(x *commandTx, clip domain.Row, block func(string)) error {
	var pending bool
	if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM transcription_jobs WHERE project_id=$1 AND branch_id=$2 AND source->>'entityId'=$3 AND state IN('queued','preparing','dispatching','unknown_outcome','receipt_saved'))`, x.c.ProjectID, x.c.BranchID, domain.String(clip, "entity_id")).Scan(&pending); e != nil {
		return e
	}
	if pending {
		block("原转录仍待完成或核对，不能确认完整字幕")
	}
	captions, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3 ORDER BY start_tick,id`, x.c.ProjectID, x.c.BranchID, domain.String(clip, "timeline_id"))
	if e != nil {
		return e
	}
	ids := map[string]bool{}
	for _, c := range captions {
		a := asRow(c["source_anchor"])
		if domain.String(a, "usageId") != domain.String(clip, "id") || domain.String(a, "takeId") != domain.String(clip, "take_id") {
			block("存在未对应本片当前声音使用的字幕")
			continue
		}
		id := domain.String(a, "transcriptId")
		if domain.ValidProjectRecipeID(id) {
			ids[id] = true
		}
		x.film.read("caption", c)
	}
	if len(ids) != 1 {
		block("请将一份覆盖完整声音范围的已核对转录应用为字幕")
		return nil
	}
	var id string
	for id = range ids {
	}
	row, e := x.load("transcript", id, false)
	if e != nil {
		return e
	}
	doc, source, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	take, e := x.load("take", domain.String(clip, "take_id"), false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	start, end, e := storyClipSourceMS(clip)
	if e != nil {
		return e
	}
	if source.EntityID != domain.String(clip, "entity_id") || source.TakeID != domain.String(clip, "take_id") || source.AssetID != domain.String(asset, "id") || source.SHA256 != domain.String(asset, "sha256") || source.Timebase != 1000 || newRatInt(source.StartTick).Cmp(start) > 0 || newRatInt(source.EndTick).Cmp(end) < 0 {
		block("转录原件未覆盖当前声音的完整实际范围")
		return nil
	}
	mapped, e := MapTranscriptCaptions(doc, source, clip, nil)
	if e != nil {
		return e
	}
	if len(mapped) == 0 {
		block("当前声音没有可核对的非空字幕句段")
		return nil
	}
	segments := map[string]domain.TranscriptSegment{}
	for _, v := range doc.Segments {
		segments[v.ID] = v
	}
	used := map[string]bool{}
	for _, v := range mapped {
		if segments[v.SegmentID].Alignment != "human_checked" {
			block("仍有声音句段未由人核对文字与时间")
		}
		matches := 0
		for _, c := range captions {
			a := asRow(c["source_anchor"])
			if domain.String(a, "transcriptId") != id || domain.String(a, "segmentId") != v.SegmentID || domain.String(a, "usageId") != domain.String(clip, "id") {
				continue
			}
			matches++
			used[domain.String(c, "id")] = true
			if domain.String(c, "text") != v.Text {
				block("字幕文字与已核对转录不同，请先在转录校正并重新应用字幕")
			}
			if a["needsReview"] == true || domain.String(a, "assetId") != source.AssetID || domain.String(a, "takeId") != source.TakeID || int64(domain.Number(a, "sourceStartTick")) != v.SourceStartTick || int64(domain.Number(a, "sourceEndTick")) != v.SourceEndTick || int64(domain.Number(c, "start_tick")) != v.StartTick || int64(domain.Number(c, "end_tick")) != v.EndTick || domain.Number(c, "timebase") != 1000 || strings.TrimSpace(domain.String(c, "text")) == "" {
				block("有字幕的来源、时间或文字仍需核对")
			}
		}
		if matches != 1 {
			block("当前声音仍有缺失或重复字幕句段")
		}
	}
	for _, c := range captions {
		if !used[domain.String(c, "id")] {
			block("存在不属于当前声音完整句段的额外字幕")
		}
	}
	return nil
}
