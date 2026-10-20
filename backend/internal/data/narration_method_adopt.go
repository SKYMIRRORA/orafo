package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

func (x *commandTx) narrationSpeechAdoption(r domain.NarrationStepRequestV1, s narrationStepState) error {
	a := r.Operation.Accept
	if a == nil || !a.Listened || s.Plan.Input.OutputMode != "dub" {
		return narrationStepConflict("请先试听这一实际候选，再明确采用")
	}
	candidate, e := narrationOwnedSoundCandidate(x, r, s, a.OperationID, a.SegmentID, a.TakeID, a.CandidateDigest)
	if e != nil {
		return e
	}
	take, e := x.load("take", a.TakeID, false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", candidate.AssetID, false)
	if e != nil {
		return e
	}
	if domain.String(take, "entity_id") != s.Plan.OutputEntityID || domain.String(take, "asset_id") != candidate.AssetID || domain.String(asset, "sha256") != candidate.SHA256 || int64(domain.Number(asset, "size")) != candidate.Bytes {
		return narrationStepConflict("原声音文件已变化，未替换成其他候选")
	}
	// The original speech.adopt primitive further validates full sentence digest,
	// selected voice and confirmed reading. It changes only the chosen sentence.
	return nil
}

// Original generation proof is shared by explicit listening adoption and
// per-sentence ASR. The latter does not manufacture a second listening claim.
func narrationOwnedSoundCandidate(x *commandTx, r domain.NarrationStepRequestV1, s narrationStepState, operationID, segmentID, takeID, candidateDigest string) (out domain.NarrationAudioCandidateV1, e error) {
	var result, pin []byte
	var runID string
	e = x.tx.QueryRow(x.ctx, `SELECT g.result,g.pin,g.run_id::text FROM narration_method_generations g WHERE g.operation_id=$1 AND g.invocation_id=$2 AND g.item_id=$3 AND g.kind='tts' AND g.state='delivered' AND g.source_digest=$4`, operationID, r.InvocationID, segmentID, r.SourceDigest).Scan(&result, &pin, &runID)
	if e != nil {
		return out, e
	}
	var proof struct {
		RunID     string                            `json:"runId"`
		RunState  string                            `json:"runState"`
		Candidate *domain.NarrationAudioCandidateV1 `json:"candidate"`
	}
	var source struct {
		Scope   domain.NarrationMethodScopeV1 `json:"scope"`
		Request struct {
			InvocationID string                   `json:"invocationId"`
			SourceDigest string                   `json:"sourceDigest"`
			Document     domain.FilmRevisionRefV1 `json:"document"`
			Segment      struct {
				SegmentID string `json:"segmentId"`
			} `json:"segment"`
		} `json:"request"`
	}
	if json.Unmarshal(result, &proof) != nil || json.Unmarshal(pin, &source) != nil || proof.Candidate == nil || proof.RunState != "succeeded" || proof.RunID != runID || source.Scope != s.Plan.Source.Scope || source.Request.InvocationID != r.InvocationID || source.Request.SourceDigest != r.SourceDigest || source.Request.Document.ID != s.Plan.SpeechDocumentID || source.Request.Segment.SegmentID != segmentID || proof.Candidate.TakeID != takeID {
		return out, narrationStepConflict("原候选不属于这次制作的这一句")
	}
	digest, e := domain.NarrationAudioCandidateDigestV1(*proof.Candidate)
	if e != nil || digest != candidateDigest {
		return out, narrationStepConflict("所试听候选与本次采用内容不一致")
	}
	return *proof.Candidate, nil
}
