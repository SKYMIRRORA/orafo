package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

func (x *commandTx) seriesAlignmentInput(r domain.SeriesStepRequestV1, s seriesStepState) (out domain.FilmTranscriptCorrectInputV1, e error) {
	a := r.Speech.Alignment
	var raw, source []byte
	var jobState string
	e = x.tx.QueryRow(x.ctx, `SELECT g.pin,j.source,j.state FROM series_adaptation_generations g JOIN transcription_jobs j ON j.id=g.transcription_job_id JOIN series_adaptation_actions a ON a.invocation_id=g.invocation_id AND a.operation_id=g.operation_id AND a.state='applied' WHERE g.invocation_id=$1 AND g.variant_key=$2 AND g.transcription_job_id=$3 AND g.kind='asr' AND g.state='delivered' AND j.workspace_id=$4 AND j.project_id=$5 AND j.branch_id=$6 AND j.actor_id=$7`, r.InvocationID, r.VariantKey, a.JobID, x.p.WorkspaceID, x.c.ProjectID, r.BranchID, x.p.UserID).Scan(&raw, &source, &jobState)
	if e != nil {
		return out, e
	}
	var plan domain.SeriesStepPlanV1
	if json.Unmarshal(raw, &plan) != nil || jobState != "ready" || plan.Request.InvocationID != r.InvocationID || plan.Request.VariantKey != r.VariantKey || plan.Command.CommandID != a.JobID || plan.Scope != s.Plan.Master.Scope {
		return out, seriesStepConflict("只能校对本版已经返回的原转录")
	}
	fixed, e := VerifySeriesTranscriptionPlanV1(plan)
	if e != nil || !sameTextRevisionJSON(source, marshalJSON(fixed)) {
		return out, seriesStepConflict("原任务的声音范围无法核对")
	}
	selection := plan.Request.Speech.Transcribe
	candidate, e := x.seriesSpeechCandidate(r, s, selection.OperationID, selection.SegmentID, selection.TakeID, selection.CandidateDigest)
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
	current := false
	for _, part := range doc.Segments {
		if part.ID == selection.SegmentID {
			voice, ok := domain.SpeechVoice(doc, part.VoiceVersionID)
			current = ok && domain.SpeechSelectionCurrent(part, voice) && part.SelectedTakeID == candidate.TakeID
		}
	}
	if !current {
		return out, seriesStepConflict("本句已采用的声音发生变化，请核对对应原件")
	}
	row, e = x.load("transcript", a.JobID, false)
	if e != nil {
		return out, e
	}
	_, actual, e := decodeTranscript(row)
	if e != nil || int64(domain.Number(row, "revision")) != a.TranscriptRevision || actual != fixed {
		return out, seriesStepConflict("原转录版本或固定声音范围已变化")
	}
	return domain.FilmTranscriptCorrectInputV1{TranscriptID: a.JobID, Patches: a.Patches, Reason: a.Reason}, nil
}

// Check complete before/after facts, including any original caption invalidation.
// This does not manufacture human approval: only the explicit confirmTiming
// fields in the original request may set human_checked.
func validateSeriesAlignmentChanges(v domain.SeriesStepPlanV1) error {
	a := v.Request.Speech.Alignment
	c := v.Command
	var body domain.Row
	if a == nil || a.Validate() != nil || json.Unmarshal(c.Payload, &body) != nil || len(body) != 3 || domain.String(body, "id") != a.JobID || domain.String(body, "reason") != a.Reason || !sameTextRevisionJSON(marshalJSON(body["patches"]), marshalJSON(a.Patches)) || c.ExpectedRevisions[a.JobID] != a.TranscriptRevision {
		return seriesStepConflict("校对的完整原命令与请求不一致")
	}
	patches := map[string]domain.TranscriptSegmentPatch{}
	for _, p := range a.Patches {
		patches[p.ID] = p
	}
	seen := map[string]bool{}
	transcripts := 0
	for _, ch := range v.Changes {
		key := ch.ResourceType + ":" + ch.ResourceID
		if seen[key] || ch.Before == nil || ch.After == nil || domain.String(ch.Before, "id") != ch.ResourceID || domain.String(ch.After, "id") != ch.ResourceID {
			return seriesStepConflict("校对变更组重复或缺少原件")
		}
		seen[key] = true
		var want domain.Row
		if json.Unmarshal(marshalJSON(ch.Before), &want) != nil {
			return seriesStepConflict("原件无法核对")
		}
		want["revision"] = domain.Number(ch.Before, "revision") + 1
		switch ch.ResourceType {
		case "transcript":
			transcripts++
			d, src, e := decodeTranscript(ch.Before)
			if e != nil || ch.ResourceID != a.JobID || int64(domain.Number(ch.Before, "revision")) != a.TranscriptRevision || src.EntityID != domain.SeriesSpeechEntityIDV1(v.Request.InvocationID, v.Request.VariantKey) {
				return seriesStepConflict("校对不能替换原转录身份或声音范围")
			}
			found := map[string]bool{}
			for i := range d.Segments {
				part := &d.Segments[i]
				p, ok := patches[part.ID]
				if !ok {
					continue
				}
				found[p.ID] = true
				if p.Text != nil && part.Text != *p.Text {
					part.Text = *p.Text
					part.Alignment = "text_changed"
				}
				if p.SpeakerID != nil {
					part.SpeakerID = *p.SpeakerID
				}
				if p.StartTick != nil {
					part.StartTick = *p.StartTick
				}
				if p.EndTick != nil {
					part.EndTick = *p.EndTick
				}
				if p.ConfirmTiming {
					part.Alignment = "human_checked"
				}
			}
			if len(found) != len(patches) || validateTranscript(d, src) != nil {
				return seriesStepConflict("原句段缺失或校对越过固定音频范围")
			}
			want["document"] = asRow(d)
		case "caption":
			anchor := asRow(want["source_anchor"])
			if _, ok := patches[domain.String(anchor, "segmentId")]; !ok || domain.String(anchor, "transcriptId") != a.JobID {
				return seriesStepConflict("校对不能影响无关字幕")
			}
			anchor["needsReview"] = true
			want["source_anchor"] = anchor
		default:
			return seriesStepConflict("校对不能附带其他资源修改")
		}
		if !sameTextRevisionJSON(marshalJSON(filmSemanticRow(want)), marshalJSON(filmSemanticRow(ch.After))) {
			return seriesStepConflict("校对结果与明确输入或原有未改句段不一致")
		}
	}
	if transcripts != 1 {
		return seriesStepConflict("校对必须完整修改一个原转录")
	}
	return nil
}
