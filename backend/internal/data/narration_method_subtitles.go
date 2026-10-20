package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Resolves the complete adopted draft, never the subset supplied by a browser.
// Must be called under parent -> current project/member/branch locks.
func ResolveNarrationSubtitlesTx(ctx context.Context, tx pgx.Tx, p Principal, project string, parent string, revision int64, sourceDigest string, selection domain.NarrationSubtitleSelectionV1) (domain.NarrationSubtitlePlanV1, error) {
	var zero domain.NarrationSubtitlePlanV1
	var branch string
	if e := tx.QueryRow(ctx, `SELECT branch_id::text FROM narration_method_invocations WHERE invocation_id=$1`, parent).Scan(&branch); e != nil {
		return zero, e
	}
	request := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: parent, MessageID: domain.NarrationMethodDerivedID(parent, "preview", "subtitles"), BranchID: branch, ExpectedRevision: revision, SourceDigest: sourceDigest}
	s, e := narrationStepStateTx(ctx, tx, p, project, request)
	if e != nil {
		return zero, e
	}
	return resolveNarrationSubtitlesStateTx(ctx, tx, p, project, parent, sourceDigest, selection, s)
}
func resolveNarrationSubtitlesStateTx(ctx context.Context, tx pgx.Tx, p Principal, project, parent, sourceDigest string, selection domain.NarrationSubtitleSelectionV1, s narrationStepState) (domain.NarrationSubtitlePlanV1, error) {
	var zero domain.NarrationSubtitlePlanV1
	branch := s.Plan.Source.Scope.BranchID
	current, e := ReadNarrationCurrentAlignmentsTx(ctx, tx, s.Plan, s.Draft.OriginalTranscript, s.Draft.Alignments)
	if e != nil {
		return zero, e
	}
	chosen := map[string]domain.NarrationMethodTranscriptSnapshotV1{}
	used := map[string]bool{}
	for _, pick := range selection.Tracks {
		if _, ok := chosen[pick.SentenceID]; ok || used[pick.Transcript.ID] {
			return zero, narrationStepConflict("每句需选择唯一的实际转录")
		}
		found := false
		for _, a := range current {
			if a.SentenceID == pick.SentenceID && a.Transcript != nil && a.Transcript.ID == pick.Transcript.ID && a.Transcript.Revision == pick.Transcript.Revision {
				chosen[pick.SentenceID] = *a.Transcript
				found = true
				break
			}
		}
		if !found {
			return zero, narrationStepConflict("所选转录不属于原句或修订已改变")
		}
		used[pick.Transcript.ID] = true
	}
	tracks := []domain.NarrationSubtitleTrackV1{}
	if s.Plan.Input.OutputMode == "preserve-audio" {
		m := s.Plan.Source.Media
		t, ok := chosen[""]
		if !ok || len(chosen) != 1 || m == nil {
			return zero, narrationStepConflict("请选择固定原声的完整转录")
		}
		tracks = append(tracks, domain.NarrationSubtitleTrackV1{TakeID: m.TakeID, AssetID: m.AssetID, SHA256: m.SHA256, SourceStartMS: m.StartMS, SourceEndMS: m.EndMS, Samples: s.Plan.Source.AudioProof.DecodedSamples, Transcript: t})
	} else {
		if len(chosen) != len(s.Draft.Text.Sentences) {
			return zero, narrationStepConflict("仍有句子没有选择当前声音的完整转录")
		}
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1 AND project_id=$2 AND branch_id=$3`, s.Plan.SpeechDocumentID, project, branch).Scan(&raw); e != nil {
			return zero, e
		}
		var speech domain.SpeechDocument
		if json.Unmarshal(raw, &speech) != nil || len(speech.Segments) != len(s.Draft.Text.Sentences) {
			return zero, narrationStepConflict("当前声音稿与已确认文稿不一致")
		}
		for i, part := range speech.Segments {
			original := s.Draft.Text.Sentences[i]
			voice, ok := domain.SpeechVoice(speech, part.VoiceVersionID)
			if !ok || part.ID != original.ID || part.Text != original.Text || part.PauseAfterMS != original.PauseAfterMS || !domain.SpeechSelectionCurrent(part, voice) {
				return zero, narrationStepConflict("本句修改后尚未采用当前文字和声线的声音")
			}
			transcript, ok := chosen[part.ID]
			if !ok || transcript.Source.TakeID != part.SelectedTakeID {
				return zero, narrationStepConflict("有句子缺少当前已采用声音的对齐")
			}
			var proofRaw []byte
			var assetSHA, assetID string
			var size int64
			e = tx.QueryRow(ctx, `SELECT g.result,a.id::text,a.sha256,a.size FROM narration_method_generations g JOIN takes t ON t.id::text=g.result->'candidate'->>'takeId' JOIN assets a ON a.id=t.asset_id WHERE g.invocation_id=$1 AND g.item_id=$2 AND g.kind='tts' AND g.state='delivered' AND t.id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 AND t.entity_id=$7`, parent, part.ID, part.SelectedTakeID, p.WorkspaceID, project, branch, s.Plan.OutputEntityID).Scan(&proofRaw, &assetID, &assetSHA, &size)
			if e != nil {
				return zero, e
			}
			var proof struct {
				Candidate *domain.NarrationAudioCandidateV1 `json:"candidate"`
			}
			if json.Unmarshal(proofRaw, &proof) != nil || proof.Candidate == nil {
				return zero, narrationStepConflict("实际声音样本证明不完整")
			}
			a := proof.Candidate
			if _, e = domain.NarrationAudioCandidateDigestV1(*a); e != nil || a.AssetID != assetID || a.SHA256 != assetSHA || a.Bytes != size || a.TakeID != part.SelectedTakeID {
				return zero, narrationStepConflict("原声音字节证明已变化")
			}
			tracks = append(tracks, domain.NarrationSubtitleTrackV1{SentenceID: part.ID, TakeID: a.TakeID, AssetID: a.AssetID, SHA256: a.SHA256, SourceStartMS: 0, SourceEndMS: a.Samples / 24, Samples: a.Samples, PauseAfterMS: part.PauseAfterMS, Transcript: transcript})
		}
	}
	return domain.CompileNarrationSubtitlesV1(sourceDigest, tracks, selection.Style)
}
func (s *Store) PreviewNarrationSubtitles(ctx context.Context, p Principal, project, branch, parent string, revision int64, sourceDigest string, selection domain.NarrationSubtitleSelectionV1) (domain.NarrationSubtitlePlanV1, error) {
	var zero domain.NarrationSubtitlePlanV1
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	if e = lockNarrationStep(ctx, tx, parent); e != nil {
		return zero, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, branch); e != nil {
		return zero, e
	}
	var actualBranch string
	if e = tx.QueryRow(ctx, `SELECT branch_id::text FROM narration_method_invocations WHERE invocation_id=$1`, parent).Scan(&actualBranch); e != nil {
		return zero, e
	}
	if actualBranch != branch {
		return zero, domain.E("not_found", "原字幕制作不在当前分支")
	}
	return ResolveNarrationSubtitlesTx(ctx, tx, p, project, parent, revision, sourceDigest, selection)
}
func NarrationSubtitleSRT(plan domain.NarrationSubtitlePlanV1) string {
	cues := []domain.Row{}
	for _, c := range plan.Cues {
		cues = append(cues, domain.Row{"startTick": c.StartTick, "endTick": c.EndTick, "timebase": c.Timebase, "text": c.Text})
	}
	return DeliverySRT(cues)
}
