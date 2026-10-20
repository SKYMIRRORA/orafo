package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

func seriesASRItem(r domain.SeriesStepRequestV1) string {
	return domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "asr-item", r.VariantKey+":"+r.Speech.Transcribe.SegmentID)
}

// VerifySeriesTranscriptionPlanV1 checks the stored typed command proof, not
// current authoring permission. Dispatch still requires LockSeriesTranscriptionTx.
func VerifySeriesTranscriptionPlanV1(plan domain.SeriesStepPlanV1) (domain.TranscriptSource, error) {
	if e := validateSeriesStep(plan); e != nil {
		return domain.TranscriptSource{}, e
	}
	return seriesTranscriptionSource(plan)
}
func (x *commandTx) seriesTranscriptionInput(r domain.SeriesStepRequestV1, s seriesStepState) (out domain.FilmTranscriptStartInputV1, e error) {
	a := r.Speech.Transcribe
	candidate, e := x.seriesSpeechCandidate(r, s, a.OperationID, a.SegmentID, a.TakeID, a.CandidateDigest)
	if e != nil {
		return out, e
	}
	row, e := x.load("speechDocument", domain.SeriesSpeechDocumentIDV1(r.InvocationID, r.VariantKey), false)
	if e != nil {
		return out, e
	}
	doc, e := decodeSpeech(row)
	if e != nil {
		return out, e
	}
	selected := false
	for _, part := range doc.Segments {
		if part.ID == a.SegmentID {
			voice, ok := domain.SpeechVoice(doc, part.VoiceVersionID)
			selected = ok && domain.SpeechSelectionCurrent(part, voice) && part.SelectedTakeID == a.TakeID
		}
	}
	if !selected {
		return out, seriesStepConflict("请先采用与当前原句、声线及送读一致的实际声音")
	}
	var previous int
	var pending bool
	e = x.tx.QueryRow(x.ctx, `SELECT COALESCE(max(generation),0),COALESCE(bool_or(state IN('queued','running','unknown')),false) FROM series_adaptation_generations WHERE invocation_id=$1 AND item_id=$2 AND kind='asr'`, r.InvocationID, seriesASRItem(r)).Scan(&previous, &pending)
	if e != nil {
		return out, e
	}
	if pending || a.Generation != previous+1 || a.Generation > 1+s.Plan.Input.Budget.MaxRedosPerVariant {
		return out, seriesStepConflict("原句转录尚有未明结果或原返工额度已用完")
	}
	asset, e := x.load("asset", candidate.AssetID, false)
	if e != nil {
		return out, e
	}
	duration := candidate.Samples * 1000 / int64(candidate.SampleRate)
	if duration < 1 || duration > 500000 || int64(domain.Number(asset, "duration_ms")) != duration {
		return out, seriesStepConflict("原句声音的完整毫秒区间无法核验；未截断转录")
	}
	return domain.FilmTranscriptStartInputV1{TakeID: a.TakeID, SourceRange: domain.FilmSourceRangeV1{StartTick: 0, EndTick: duration, Timebase: 1000}, Language: a.Language, Granularity: "sentence"}, nil
}

func seriesTranscriptionSource(plan domain.SeriesStepPlanV1) (source domain.TranscriptSource, e error) {
	r, c := plan.Request, plan.Command
	if r.Kind != "speech" || r.Speech == nil || r.Speech.Kind != "transcribe" || r.Speech.Transcribe == nil || c.Type != "transcript.start" || len(plan.Changes) != 1 {
		return source, seriesStepConflict("原句转录完整变更不可核对")
	}
	a := r.Speech.Transcribe
	ch := plan.Changes[0]
	var body domain.Row
	if json.Unmarshal(c.Payload, &body) != nil || len(body) != 6 || ch.ResourceType != "transcriptionJob" || ch.ResourceID != c.CommandID || ch.Before != nil || ch.After == nil || domain.String(ch.After, "id") != c.CommandID || domain.String(ch.After, "actor_id") != plan.Scope.ActorID {
		return source, seriesStepConflict("本次只能建立一个明确的原转录任务")
	}
	if json.Unmarshal(marshalJSON(ch.After["source"]), &source) != nil {
		return source, seriesStepConflict("原转录固定范围不完整")
	}
	if source.EntityID != domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey) || source.TakeID != a.TakeID || source.StartTick != 0 || source.EndTick < 1 || source.EndTick > 500000 || source.EndTick != source.DurationTick || source.Timebase != 1000 || source.MIME != "audio/wav" || !domain.ValidSHA256(source.SHA256) || !domain.ValidProjectRecipeID(source.AssetID) || source.EntityRevision < 1 || source.TakeRevision < 1 || domain.String(body, "entityId") != source.EntityID || domain.String(body, "takeId") != source.TakeID || domain.Number(body, "startTick") != 0 || int64(domain.Number(body, "endTick")) != source.EndTick || domain.String(body, "language") != a.Language || domain.String(body, "granularity") != "sentence" || domain.String(ch.After, "language") != a.Language || domain.String(ch.After, "granularity") != "sentence" {
		return source, seriesStepConflict("原转录命令、范围与完整变更不一致")
	}
	// The original transcript.start primitive owns entity/Take/job revisions.
	// The Series-only speech selection is additionally pinned in ReadResources,
	// and the bridge recompiles that complete set under the original locks.
	jobRevision, hasJob := c.ExpectedRevisions[c.CommandID]
	if len(c.ExpectedRevisions) != 3 || !hasJob || c.ExpectedRevisions[source.EntityID] != source.EntityRevision || c.ExpectedRevisions[source.TakeID] != source.TakeRevision || jobRevision != 0 {
		return source, seriesStepConflict("原转录只能读取所选对象、候选、声稿并新建一个任务")
	}
	want := map[string]int64{"entity:" + source.EntityID: source.EntityRevision, "take:" + source.TakeID: source.TakeRevision, "asset:" + source.AssetID: 0, "speechDocument:" + domain.SeriesSpeechDocumentIDV1(r.InvocationID, r.VariantKey): -1}
	if len(plan.ReadResources) != len(want) {
		return source, seriesStepConflict("原转录读取范围缺项或扩大")
	}
	for _, ref := range plan.ReadResources {
		key := ref.ResourceType + ":" + ref.ResourceID
		revision, ok := want[key]
		if !ok || !domain.ValidSHA256(ref.SHA256) || (revision >= 0 && ref.Revision != revision) || (revision < 0 && ref.Revision < 1) {
			return source, seriesStepConflict("原转录读取的固定资源不一致")
		}
		delete(want, key)
	}
	return source, nil
}
