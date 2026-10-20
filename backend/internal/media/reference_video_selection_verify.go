package media

import "encoding/json"

// ValidateReferenceVideoSelectionEvidence checks a separate human-boundary
// result; it never reclassifies the stored algorithm result or confirms content.
func ValidateReferenceVideoSelectionEvidence(prior ReferenceVideoAnalysisV1, v ReferenceVideoSelectionV1) error {
	if e := ValidateReferenceVideoEvidence(prior); e != nil {
		return e
	}
	if e := v.Request.Validate(); e != nil {
		return e
	}
	digest := v.Digest
	v.Digest = ""
	if digest == "" || referenceDigest(v) != digest || v.SchemaVersion != 1 || v.Kind != "reference-video-human-boundary-selection" || v.ParentAnalysisDigest != prior.Digest || v.Request.AnalysisDigest != prior.Digest || v.FrameManifestDigest != prior.FrameManifestDigest || len(v.Segments) != len(v.Request.Boundaries)-1 || len(v.Segments) > prior.Request.Budget.MaxSegments {
		return referenceError("evidence_changed", "人工边界原件身份或摘要不一致")
	}
	// Reuse the exact pixel/PTS verifier on a private validation copy after
	// independently enforcing the human origin and every requested boundary.
	check := prior
	check.Segments = append([]ReferenceVideoSegmentV1(nil), v.Segments...)
	totalRaw, _ := json.Marshal(v)
	total := int64(len(totalRaw))
	for i, s := range v.Segments {
		if s.Origin != "human-boundary-input" || s.HumanContentConfirmed || s.StartPTS != v.Request.Boundaries[i] || s.EndPTS != v.Request.Boundaries[i+1] {
			return referenceError("evidence_changed", "人工边界或内容确认状态被改变")
		}
		check.Segments[i].Origin = "algorithm-candidate"
		total += s.Evidence.PNGBytes
	}
	if total > prior.Request.Budget.MaxOutputBytes {
		return referenceError("budget_exceeded", "人工关键帧结果超过原冻结输出量")
	}
	check.Digest = ""
	check.Digest = referenceDigest(check)
	return ValidateReferenceVideoEvidence(check)
}
