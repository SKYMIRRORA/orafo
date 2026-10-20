package domain

import (
	"encoding/json"
	"sort"
	"strings"
)

type NarrationSubtitleTrackSelectionV1 struct {
	SentenceID string            `json:"sentenceId"`
	Transcript FilmRevisionRefV1 `json:"transcript"`
}
type NarrationSubtitleSelectionV1 struct {
	Tracks []NarrationSubtitleTrackSelectionV1 `json:"tracks"`
	Style  CaptionStyle                        `json:"style"`
}

func (v *NarrationSubtitleSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSubtitleSelectionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"tracks", "style"}); e != nil {
		return e
	}
	*v = NarrationSubtitleSelectionV1(p)
	return v.Style.Validate()
}
func (v *NarrationSubtitleTrackSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSubtitleTrackSelectionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"sentenceId", "transcript"}); e != nil {
		return e
	}
	*v = NarrationSubtitleTrackSelectionV1(p)
	return nil
}

// Only the server resolver supplies audio facts and full current transcripts.
// The browser selects exact revisions; it cannot submit a shortened cue list.
type NarrationSubtitleTrackV1 struct {
	SentenceID    string                              `json:"sentenceId"`
	TakeID        string                              `json:"takeId"`
	AssetID       string                              `json:"assetId"`
	SHA256        string                              `json:"sha256"`
	SourceStartMS int64                               `json:"sourceStartMs"`
	SourceEndMS   int64                               `json:"sourceEndMs"`
	Samples       int64                               `json:"samples"`
	PauseAfterMS  int                                 `json:"pauseAfterMs"`
	Transcript    NarrationMethodTranscriptSnapshotV1 `json:"transcript"`
}
type NarrationSubtitleCueV1 struct {
	SentenceID         string         `json:"sentenceId"`
	TranscriptID       string         `json:"transcriptId"`
	TranscriptRevision int64          `json:"transcriptRevision"`
	SegmentID          string         `json:"segmentId"`
	SpeakerID          string         `json:"speakerId"`
	StartTick          int64          `json:"startTick"`
	EndTick            int64          `json:"endTick"`
	Timebase           int            `json:"timebase"`
	Text               string         `json:"text"`
	SourceStartMS      int64          `json:"sourceStartMs"`
	SourceEndMS        int64          `json:"sourceEndMs"`
	TakeID             string         `json:"takeId"`
	AssetID            string         `json:"assetId"`
	Reading            CaptionReading `json:"reading"`
}
type NarrationSubtitlePlanV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	SourceDigest     string                     `json:"sourceDigest"`
	Tracks           []NarrationSubtitleTrackV1 `json:"tracks"`
	Cues             []NarrationSubtitleCueV1   `json:"cues"`
	Style            CaptionStyle               `json:"style"`
	StyleLocation    string                     `json:"styleLocation"`
	OriginalSamples  int64                      `json:"originalSamples"`
	OutputDurationMS int64                      `json:"outputDurationMs"`
	Digest           string                     `json:"digest"`
}

func CompileNarrationSubtitlesV1(sourceDigest string, tracks []NarrationSubtitleTrackV1, style CaptionStyle) (NarrationSubtitlePlanV1, error) {
	out := NarrationSubtitlePlanV1{SchemaVersion: 1, Kind: "narration-subtitle-plan", SourceDigest: sourceDigest, Tracks: tracks, Cues: []NarrationSubtitleCueV1{}, Style: style, StyleLocation: "subtitle-style.json"}
	fail := func(message string) (NarrationSubtitlePlanV1, error) {
		return NarrationSubtitlePlanV1{}, E("narration_subtitles_incomplete", message)
	}
	if !ValidSHA256(sourceDigest) || len(tracks) < 1 || len(tracks) > 120 {
		return fail("需核对全部已采用句子的实际转录")
	}
	if e := style.Validate(); e != nil {
		return out, e
	}
	seen := map[string]bool{}
	var offset int64
	for _, track := range tracks {
		if (track.SentenceID != "" && !ValidProjectRecipeID(track.SentenceID)) || seen[track.SentenceID] || !ValidProjectRecipeID(track.TakeID) || !ValidProjectRecipeID(track.AssetID) || !ValidSHA256(track.SHA256) || track.Samples < 1 || track.Samples > 24000*1800 || track.PauseAfterMS < 0 || track.PauseAfterMS > 5000 || track.SourceStartMS < 0 || track.SourceEndMS <= track.SourceStartMS || (track.SourceEndMS-track.SourceStartMS) != track.Samples/24 {
			return fail("声音身份、实际样本或停顿不可核对")
		}
		seen[track.SentenceID] = true
		t := track.Transcript
		s := t.Source
		if !ValidProjectRecipeID(t.ID) || t.Revision < 1 || s.Timebase != 1000 || s.TakeID != track.TakeID || s.AssetID != track.AssetID || s.SHA256 != track.SHA256 || s.StartTick > track.SourceStartMS || s.EndTick < track.SourceEndMS || len(t.Document.Segments) < 1 || len(t.Document.Segments) > 100000 {
			return fail("当前使用的声音缺少覆盖完整范围的转录")
		}
		speakers := map[string]bool{}
		for _, speaker := range t.Document.Speakers {
			if speakers[speaker.ID] || !speaker.Confirmed || !ValidProjectRecipeID(speaker.ConfirmedBy) || strings.TrimSpace(speaker.Label) == "" {
				return fail("请先回听并确认转录说话人")
			}
			speakers[speaker.ID] = true
		}
		segments := append([]TranscriptSegment{}, t.Document.Segments...)
		sort.SliceStable(segments, func(i, j int) bool { return segments[i].StartTick < segments[j].StartTick })
		ids := map[string]bool{}
		count := 0
		previous := int64(-1)
		for _, part := range segments {
			if !ValidProjectRecipeID(part.ID) || ids[part.ID] || part.StartTick < s.StartTick || part.EndTick > s.EndTick || part.EndTick <= part.StartTick {
				return fail("转录句段身份或原时间范围无效")
			}
			ids[part.ID] = true
			a, b := part.StartTick, part.EndTick
			if a < track.SourceStartMS {
				a = track.SourceStartMS
			}
			if b > track.SourceEndMS {
				b = track.SourceEndMS
			}
			if a >= b {
				continue
			}
			if part.Alignment != "human_checked" || !speakers[part.SpeakerID] || strings.TrimSpace(part.Text) == "" {
				return fail("请逐句回听、校正文稿并确认时间，不跳过空白或未确认句段")
			}
			// Inward integer rounding preserves exact actual sample offsets, including
			// fractional-millisecond tails in preceding adopted sentences.
			start := (offset + (a-track.SourceStartMS)*24 + 23) / 24
			end := (offset + (b-track.SourceStartMS)*24) / 24
			if start < previous || ValidateStyledCaption(part.Text, start, end) != nil {
				return fail("字幕重叠、过短或文字超限，请先校对原句段")
			}
			previous = end
			out.Cues = append(out.Cues, NarrationSubtitleCueV1{SentenceID: track.SentenceID, TranscriptID: t.ID, TranscriptRevision: t.Revision, SegmentID: part.ID, SpeakerID: part.SpeakerID, StartTick: start, EndTick: end, Timebase: 1000, Text: part.Text, SourceStartMS: a, SourceEndMS: b, TakeID: track.TakeID, AssetID: track.AssetID, Reading: CaptionReadingStats(part.Text, start, end)})
			count++
		}
		if count == 0 {
			return fail("此声音范围没有完整且已确认的字幕句段")
		}
		offset += track.Samples + int64(track.PauseAfterMS)*24
		if offset > 24000*1800 {
			return fail("本次完整声音超过三十分钟，未截断输出")
		}
	}
	out.OriginalSamples = offset
	out.OutputDurationMS = (offset + 23) / 24
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	return out, nil
}
