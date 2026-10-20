package domain

import (
	"encoding/json"
	"strings"
)

type SeriesAssemblyAlignmentV1 struct {
	SegmentID          string `json:"segmentId"`
	JobID              string `json:"jobId"`
	TranscriptRevision int64  `json:"transcriptRevision"`
}

// The caller selects one actual ASR revision per adopted sentence. It cannot
// submit audio, transcript contents, offsets or a claim that timing is approved.
type SeriesAssemblyRequestV1 struct {
	SchemaVersion           int                         `json:"schemaVersion"`
	InvocationID            string                      `json:"invocationId"`
	OperationID             string                      `json:"operationId"`
	BranchID                string                      `json:"branchId"`
	ExpectedRevision        int64                       `json:"expectedRevision"`
	VariantKey              string                      `json:"variantKey"`
	ExpectedVariantRevision int64                       `json:"expectedVariantRevision"`
	ExpectedPlanDigest      string                      `json:"expectedPlanDigest"`
	DocumentRevision        int64                       `json:"documentRevision"`
	Alignments              []SeriesAssemblyAlignmentV1 `json:"alignments"`
	PadToVariant            bool                        `json:"padToVariant"`
}

func (v SeriesAssemblyRequestV1) Validate() error {
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || v.ExpectedVariantRevision < 1 || v.DocumentRevision < 1 || !ValidSHA256(v.ExpectedPlanDigest) || len(v.Alignments) < 1 || len(v.Alignments) > 480 {
		return E("series_assembly_invalid", "请固定本版完整声稿和每一句已校时的原转录")
	}
	for _, id := range []string{v.InvocationID, v.OperationID, v.BranchID, v.VariantKey} {
		if !ValidProjectRecipeID(id) {
			return E("series_assembly_invalid", "本地合成身份不完整")
		}
	}
	seen, jobs := map[string]bool{}, map[string]bool{}
	for _, a := range v.Alignments {
		if !ValidProjectRecipeID(a.SegmentID) || !ValidProjectRecipeID(a.JobID) || a.TranscriptRevision < 1 || seen[a.SegmentID] || jobs[a.JobID] {
			return E("series_assembly_invalid", "每一句只能选择一份对应的实际转录，不能重复或缺项")
		}
		seen[a.SegmentID], jobs[a.JobID] = true, true
	}
	return nil
}
func (v *SeriesAssemblyRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAssemblyRequestV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "variantKey", "expectedVariantRevision", "expectedPlanDigest", "documentRevision", "alignments", "padToVariant"}, nil); e != nil {
		return e
	}
	*v = SeriesAssemblyRequestV1(p)
	return v.Validate()
}
func (v *SeriesAssemblyAlignmentV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAssemblyAlignmentV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"segmentId", "jobId", "transcriptRevision"}, nil); e != nil {
		return e
	}
	*v = SeriesAssemblyAlignmentV1(p)
	return nil
}

type SeriesAssemblyPartV1 struct {
	SegmentID          string                 `json:"segmentId"`
	ContentRevision    int64                  `json:"contentRevision"`
	AudioDigest        string                 `json:"audioDigest"`
	SoundOperationID   string                 `json:"soundOperationId"`
	Candidate          SeriesAudioCandidateV1 `json:"candidate"`
	PauseAfterMS       int                    `json:"pauseAfterMs"`
	TranscriptID       string                 `json:"transcriptId"`
	TranscriptRevision int64                  `json:"transcriptRevision"`
	Source             TranscriptSource       `json:"source"`
	Transcript         TranscriptDocument     `json:"transcript"`
}
type SeriesAssemblySourceV1 struct {
	SchemaVersion     int                     `json:"schemaVersion"`
	Scope             SeriesScopeV1           `json:"scope"`
	Request           SeriesAssemblyRequestV1 `json:"request"`
	MasterDigest      string                  `json:"masterDigest"`
	DocumentID        string                  `json:"documentId"`
	VariantDurationMS int64                   `json:"variantDurationMs"`
	Parts             []SeriesAssemblyPartV1  `json:"parts"`
}

func (v SeriesAssemblySourceV1) Validate() error {
	bad := func() error {
		return E("series_assembly_invalid", "原声音、逐句校时或本版完整范围无法核验")
	}
	if v.SchemaVersion != 1 || v.Request.Validate() != nil || v.Scope.BranchID != v.Request.BranchID || !ValidSHA256(v.MasterDigest) || v.DocumentID != SeriesSpeechDocumentIDV1(v.Request.InvocationID, v.Request.VariantKey) || v.VariantDurationMS < 1 || v.VariantDurationMS > SeriesAdaptationMaxMillisecondsV1 || len(v.Parts) != len(v.Request.Alignments) {
		return bad()
	}
	for _, id := range []string{v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID} {
		if !ValidProjectRecipeID(id) {
			return bad()
		}
	}
	for i, p := range v.Parts {
		a := v.Request.Alignments[i]
		if p.SegmentID != a.SegmentID || p.TranscriptID != a.JobID || p.TranscriptRevision != a.TranscriptRevision || p.ContentRevision < 1 || !ValidSHA256(p.AudioDigest) || !ValidProjectRecipeID(p.SoundOperationID) || p.Candidate.Validate() != nil || p.PauseAfterMS < 0 || p.PauseAfterMS > 5000 {
			return bad()
		}
		s := p.Source
		if s.EntityID != SeriesSpeechEntityIDV1(v.Request.InvocationID, v.Request.VariantKey) || s.EntityRevision < 1 || s.TakeRevision < 1 || s.TakeID != p.Candidate.TakeID || s.AssetID != p.Candidate.AssetID || s.SHA256 != p.Candidate.SHA256 || s.MIME != "audio/wav" || s.Timebase != 1000 || s.StartTick != 0 || s.EndTick != p.Candidate.Samples/24 || s.DurationTick != s.EndTick || s.EndTick < 1 || p.Transcript.SchemaVersion != 1 || len(p.Transcript.Segments) < 1 || len(p.Transcript.Segments) > 1000 {
			return bad()
		}
		seen, nonempty, end := map[string]bool{}, 0, int64(0)
		for _, part := range p.Transcript.Segments {
			if !ValidProjectRecipeID(part.ID) || seen[part.ID] || part.StartTick < end || part.EndTick <= part.StartTick || part.EndTick > s.EndTick {
				return bad()
			}
			seen[part.ID], end = true, part.EndTick
			if strings.TrimSpace(part.Text) != "" {
				if part.Alignment != "human_checked" || len(part.Text) > 40000 {
					return bad()
				}
				nonempty++
			}
		}
		if nonempty == 0 {
			return bad()
		}
	}
	return nil
}
func (v SeriesAssemblySourceV1) Digest() (string, error) {
	if e := v.Validate(); e != nil {
		return "", e
	}
	b, e := json.Marshal(v)
	return ScriptHash(string(b)), e
}

type SeriesAssemblyCaptionV1 struct {
	SegmentID          string `json:"segmentId"`
	TranscriptID       string `json:"transcriptId"`
	TranscriptRevision int64  `json:"transcriptRevision"`
	PartID             string `json:"partId"`
	Text               string `json:"text"`
	SourceStartMS      int64  `json:"sourceStartMs"`
	SourceEndMS        int64  `json:"sourceEndMs"`
	StartMS            int64  `json:"startMs"`
	EndMS              int64  `json:"endMs"`
}
type SeriesAssemblyPlacementV1 struct {
	SegmentID    string                        `json:"segmentId"`
	StartSample  int64                         `json:"startSample"`
	EndSample    int64                         `json:"endSample"`
	PauseSamples int64                         `json:"pauseSamples"`
	Padding      NarrationMillisecondPaddingV1 `json:"padding"`
}
type SeriesAssemblyPlanV1 struct {
	SchemaVersion   int                         `json:"schemaVersion"`
	Recipe          string                      `json:"recipe"`
	Source          SeriesAssemblySourceV1      `json:"source"`
	SourceDigest    string                      `json:"sourceDigest"`
	Placements      []SeriesAssemblyPlacementV1 `json:"placements"`
	Captions        []SeriesAssemblyCaptionV1   `json:"captions"`
	OriginalSamples int64                       `json:"originalSamples"`
	PaddingSamples  int64                       `json:"paddingSamples"`
	PauseSamples    int64                       `json:"pauseSamples"`
	TailSamples     int64                       `json:"tailSamples"`
	OutputSamples   int64                       `json:"outputSamples"`
	SHA256          string                      `json:"sha256"`
	PCMSHA256       string                      `json:"pcmSHA256"`
	Bytes           int64                       `json:"bytes"`
	DurationMS      int64                       `json:"durationMs"`
	Digest          string                      `json:"digest"`
}
