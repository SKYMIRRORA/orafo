package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

// The admission and candidate are server-held evidence. The client only names
// one original operation and explicitly confirms listening; it cannot provide
// a substitute result or nominate another variant's Take.
func (x *commandTx) seriesSpeechAdoption(r domain.SeriesStepRequestV1, s seriesStepState) error {
	a := r.Speech.Accept
	if a == nil || a.Validate() != nil {
		return seriesStepConflict("请先试听原候选，再明确采用本句")
	}
	_, e := x.seriesSpeechCandidate(r, s, a.OperationID, a.SegmentID, a.TakeID, a.CandidateDigest)
	return e
}
func (x *commandTx) seriesSpeechCandidateProof(r domain.SeriesStepRequestV1, s seriesStepState, operationID, segmentID, takeID, candidateDigest string) (out domain.SeriesAudioCandidateV1, e error) {
	var raw, pin []byte
	var runID, digest string
	item := domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "speech-item", r.VariantKey+":"+segmentID)
	e = x.tx.QueryRow(x.ctx, `SELECT result,pin,run_id,source_digest FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND variant_key=$3 AND item_id=$4 AND kind='tts' AND state='delivered'`, r.InvocationID, operationID, r.VariantKey, item).Scan(&raw, &pin, &runID, &digest)
	if e != nil {
		return out, e
	}
	var result struct {
		RunID     string                         `json:"runId"`
		RunState  string                         `json:"runState"`
		Candidate *domain.SeriesAudioCandidateV1 `json:"candidate"`
	}
	var source struct {
		SchemaVersion int                  `json:"schemaVersion"`
		Kind          string               `json:"kind"`
		Scope         domain.SeriesScopeV1 `json:"scope"`
		Digest        string               `json:"digest"`
		Request       struct {
			InvocationID            string `json:"invocationId"`
			OperationID             string `json:"operationId"`
			BranchID                string `json:"branchId"`
			VariantKey              string `json:"variantKey"`
			ExpectedVariantRevision int64  `json:"expectedVariantRevision"`
			MasterDigest            string `json:"masterDigest"`
			ExpectedPlanDigest      string `json:"expectedPlanDigest"`
			Segment                 struct {
				DocumentID string `json:"documentId"`
				SegmentID  string `json:"segmentId"`
			} `json:"segment"`
		} `json:"request"`
	}
	if json.Unmarshal(raw, &result) != nil || json.Unmarshal(pin, &source) != nil || result.Candidate == nil || result.RunState != "succeeded" || result.RunID != runID || runID != domain.SeriesAdaptationDerivedIDV1(operationID, "run", "sound") || source.SchemaVersion != 1 || source.Kind != "series-sound-preview" || source.Scope != s.Plan.Master.Scope || source.Digest != digest || !domain.ValidSHA256(digest) || source.Request.InvocationID != r.InvocationID || source.Request.OperationID != operationID || source.Request.BranchID != r.BranchID || source.Request.VariantKey != r.VariantKey || source.Request.ExpectedVariantRevision < 1 || !domain.ValidSHA256(source.Request.ExpectedPlanDigest) || source.Request.MasterDigest != s.Plan.MasterDigest || source.Request.Segment.DocumentID != domain.SeriesSpeechDocumentIDV1(r.InvocationID, r.VariantKey) || source.Request.Segment.SegmentID != segmentID || result.Candidate.TakeID != takeID {
		return out, seriesStepConflict("此声音不是当前版本原句的已核验候选")
	}
	h, e := result.Candidate.Digest()
	if e != nil || h != candidateDigest {
		return out, seriesStepConflict("所试听声音与本次采用的原件不一致")
	}
	take, e := x.load("take", takeID, false)
	if e != nil {
		return out, e
	}
	asset, e := x.load("asset", result.Candidate.AssetID, false)
	if e != nil {
		return out, e
	}
	if domain.String(take, "entity_id") != domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey) || domain.String(take, "asset_id") != result.Candidate.AssetID || domain.String(asset, "sha256") != result.Candidate.SHA256 || int64(domain.Number(asset, "size")) != result.Candidate.Bytes || domain.String(asset, "mime_type") != "audio/wav" {
		return out, seriesStepConflict("原声音文件已变化，不能换用其他候选")
	}
	return *result.Candidate, nil
}
