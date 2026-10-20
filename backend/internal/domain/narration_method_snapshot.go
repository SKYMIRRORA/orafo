package domain

import "encoding/json"

type NarrationMethodScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type NarrationMethodMediaPinV1 struct {
	EntityID       string `json:"entityId"`
	EntityRevision int64  `json:"entityRevision"`
	EntityTitle    string `json:"entityTitle"`
	TakeID         string `json:"takeId"`
	TakeRevision   int64  `json:"takeRevision"`
	AssetID        string `json:"assetId"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	MIMEType       string `json:"mimeType"`
	Name           string `json:"name"`
	DurationMS     int64  `json:"durationMs"`
	StartMS        int64  `json:"startMs"`
	EndMS          int64  `json:"endMs"`
}

// This proof is filled by actual authorized file hashing and decoding, never
// from browser duration/waveforms or a saved asset metadata duration alone.
type NarrationMethodAudioProofV1 struct {
	AssetSHA256    string `json:"assetSHA256"`
	Size           int64  `json:"size"`
	StartMS        int64  `json:"startMs"`
	EndMS          int64  `json:"endMs"`
	DecodedSamples int64  `json:"decodedSamples"`
	SampleRate     int    `json:"sampleRate"`
	PCM_SHA256     string `json:"pcmSHA256"`
}
type NarrationMethodTranscriptSnapshotV1 struct {
	ID       string             `json:"id"`
	Revision int64              `json:"revision"`
	Source   TranscriptSource   `json:"source"`
	Document TranscriptDocument `json:"document"`
}
type NarrationMethodSourceSnapshotV1 struct {
	SchemaVersion int                                  `json:"schemaVersion"`
	Kind          string                               `json:"kind"`
	Scope         NarrationMethodScopeV1               `json:"scope"`
	Selection     NarrationMethodSourceV1              `json:"selection"`
	Media         *NarrationMethodMediaPinV1           `json:"media,omitempty"`
	AudioProof    *NarrationMethodAudioProofV1         `json:"audioProof,omitempty"`
	Transcript    *NarrationMethodTranscriptSnapshotV1 `json:"transcript,omitempty"`
}

func NarrationSourceSnapshotDigestV1(v NarrationMethodSourceSnapshotV1) (string, error) {
	if e := v.Selection.Validate(); e != nil {
		return "", e
	}
	if v.SchemaVersion != 1 || v.Kind != "narration-method-source" {
		return "", E("narration_source_invalid", "旁白来源快照版本无效")
	}
	for _, id := range []string{v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID} {
		if !ValidProjectRecipeID(id) {
			return "", E("narration_source_invalid", "旁白来源范围无效")
		}
	}
	if v.Selection.Kind == "manuscript" {
		if v.Media != nil || v.AudioProof != nil || v.Transcript != nil {
			return "", E("narration_source_invalid", "文稿不能含未提供的音视频结果")
		}
	} else {
		if v.Media == nil || v.AudioProof == nil {
			return "", E("narration_source_unavailable", "尚未核对实际音视频字节")
		}
		m, p, s := v.Media, v.AudioProof, v.Selection.Media
		if m.EntityID != s.EntityID || m.EntityRevision != s.EntityRevision || m.TakeID != s.TakeID || m.TakeRevision != s.TakeRevision || m.AssetID != s.AssetID || m.SHA256 != s.SHA256 || m.StartMS != s.StartTick || m.EndMS != s.EndTick || m.DurationMS < m.EndMS || m.Size < 1 || p.AssetSHA256 != m.SHA256 || p.Size != m.Size || p.StartMS != m.StartMS || p.EndMS != m.EndMS || p.SampleRate != 24000 || p.DecodedSamples != (m.EndMS-m.StartMS)*24 || !ValidSHA256(p.PCM_SHA256) {
			return "", E("narration_source_invalid", "实际声音范围与原来源证明不一致")
		}
		if (s.Transcript == nil) != (v.Transcript == nil) {
			return "", E("narration_source_invalid", "原转录证明不完整")
		}
		if t := v.Transcript; t != nil {
			if t.ID != s.Transcript.ID || t.Revision != s.Transcript.Revision || t.Source.TakeID != m.TakeID || t.Source.AssetID != m.AssetID || t.Source.SHA256 != m.SHA256 || t.Source.Timebase != 1000 || t.Source.StartTick > m.StartMS || t.Source.EndTick < m.EndMS {
				return "", E("narration_source_invalid", "已有转录不覆盖本次固定原声")
			}
		}
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(raw)), nil
}
