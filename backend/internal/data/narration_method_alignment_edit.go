package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

func narrationOriginalAlignments(plan domain.NarrationMethodInitialPlanV1, original *domain.NarrationMethodTranscriptSnapshotV1, lines []domain.NarrationSentenceAlignmentV1) []domain.NarrationSentenceAlignmentV1 {
	out := append([]domain.NarrationSentenceAlignmentV1{}, lines...)
	if original != nil {
		out = append(out, domain.NarrationSentenceAlignmentV1{Transcript: *original})
	} else if plan.Source.Transcript != nil {
		out = append(out, domain.NarrationSentenceAlignmentV1{Transcript: *plan.Source.Transcript})
	}
	return out
}
func (x *commandTx) narrationAlignmentCommand(r domain.NarrationStepRequestV1, s narrationStepState) (domain.Command, error) {
	c := x.c
	edit := r.Operation.Edit
	var original *domain.NarrationSentenceAlignmentV1
	for _, a := range narrationOriginalAlignments(s.Plan, s.Draft.OriginalTranscript, s.Draft.Alignments) {
		if a.Transcript.ID == edit.Transcript.ID {
			v := a
			original = &v
			break
		}
	}
	if original == nil {
		return c, narrationStepConflict("这份转录不属于本次固定原声或已采用句段")
	}
	row, e := x.load("transcript", edit.Transcript.ID, true)
	if e != nil {
		return c, e
	}
	doc, source, e := decodeTranscript(row)
	if e != nil {
		return c, e
	}
	if int64(domain.Number(row, "revision")) != edit.Transcript.Revision || !reflect.DeepEqual(source, original.Transcript.Source) {
		return c, narrationStepConflict("转录修订或固定原声已变化，请读取当前记录")
	}
	if e = validateTranscript(doc, source); e != nil {
		return c, e
	}
	take, e := x.load("take", source.TakeID, false)
	if e != nil {
		return c, e
	}
	asset, e := x.load("asset", source.AssetID, false)
	if e != nil {
		return c, e
	}
	if domain.String(take, "asset_id") != source.AssetID || domain.String(take, "entity_id") != source.EntityID || domain.String(asset, "sha256") != source.SHA256 {
		return c, narrationStepConflict("原声音版本不可核对")
	}
	if original.SentenceID != "" {
		row, e := x.load("speechDocument", s.Plan.SpeechDocumentID, false)
		if e != nil {
			return c, e
		}
		speech, e := decodeSpeech(row)
		if e != nil {
			return c, e
		}
		current := false
		for _, part := range speech.Segments {
			voice, ok := domain.SpeechVoice(speech, part.VoiceVersionID)
			if part.ID == original.SentenceID {
				current = ok && domain.SpeechSelectionCurrent(part, voice) && part.SelectedTakeID == source.TakeID
			}
		}
		if !current {
			return c, narrationStepConflict("本句已改字、换声线或采用另一声音，请先核对当前声音的对齐")
		}
	} else if s.Plan.Input.OutputMode != "preserve-audio" {
		return c, narrationStepConflict("配音字幕需核对实际已采用的每句声音，不能借用原声时间")
	}
	c.ExpectedRevisions["transcript:"+edit.Transcript.ID] = edit.Transcript.Revision
	switch r.Operation.Kind {
	case "alignment-correct":
		c.Type = "transcript.correct"
		c.Payload = marshalJSON(domain.Row{"id": edit.Transcript.ID, "patches": edit.Patches, "reason": "旁白与字幕：逐句校正"})
	case "alignment-resegment":
		c.Type = "transcript.correct"
		c.Payload = marshalJSON(domain.Row{"id": edit.Transcript.ID, "resegment": edit.Resegment, "reason": "旁白与字幕：人工拆合与校时"})
	case "alignment-speakers":
		c.Type = "transcript.speakers"
		c.Payload = marshalJSON(domain.Row{"id": edit.Transcript.ID, "speakers": edit.Speakers, "reason": "旁白与字幕：明确说话人"})
	default:
		return c, narrationStepConflict("转录操作类型不支持")
	}
	return c, nil
}

// The caller has already verified current project/branch membership. This query
// exposes current authorized documents separately from immutable ASR snapshots.
func ReadNarrationCurrentAlignmentsTx(ctx context.Context, tx pgx.Tx, plan domain.NarrationMethodInitialPlanV1, original *domain.NarrationMethodTranscriptSnapshotV1, lines []domain.NarrationSentenceAlignmentV1) ([]domain.NarrationCurrentAlignmentV1, error) {
	out := []domain.NarrationCurrentAlignmentV1{}
	seen := map[string]bool{}
	for _, a := range narrationOriginalAlignments(plan, original, lines) {
		if seen[a.Transcript.ID] {
			continue
		}
		seen[a.Transcript.ID] = true
		v := domain.NarrationCurrentAlignmentV1{SentenceID: a.SentenceID, OriginalRevision: a.Transcript.Revision}
		var source, doc []byte
		var rev int64
		e := tx.QueryRow(ctx, `SELECT revision,source,document FROM transcripts WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, a.Transcript.ID, plan.Source.Scope.WorkspaceID, plan.Source.Scope.ProjectID, plan.Source.Scope.BranchID).Scan(&rev, &source, &doc)
		if errors.Is(e, pgx.ErrNoRows) {
			v.Code = "transcript_unavailable"
			v.Message = "原转录目前不可读取"
			out = append(out, v)
			continue
		}
		if e != nil {
			return nil, e
		}
		t := domain.NarrationMethodTranscriptSnapshotV1{ID: a.Transcript.ID, Revision: rev}
		if json.Unmarshal(source, &t.Source) != nil || json.Unmarshal(doc, &t.Document) != nil || !reflect.DeepEqual(t.Source, a.Transcript.Source) || validateTranscript(t.Document, t.Source) != nil {
			return nil, narrationStepConflict("原转录资料无法核对")
		}
		v.Transcript = &t
		out = append(out, v)
	}
	return out, nil
}
