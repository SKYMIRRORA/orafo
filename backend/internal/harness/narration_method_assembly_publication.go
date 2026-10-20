package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"strings"
)

// The raw assembly remains its own actual Asset/Take. Only this bounded
// narration profile additionally publishes a separately identified aligned WAV.
// Stable operation IDs make both registrations recoverable after either reply
// is lost. The original Creative spool keeps the unmodified raw assembly.
type NarrationAlignedOriginalV1 struct {
	Original domain.NarrationAudioCandidateV1     `json:"original"`
	Padding  domain.NarrationMillisecondPaddingV1 `json:"padding"`
}

func (a *Activities) prepareNarrationAssemblyPublication(ctx context.Context, run Run, operation string, f gateway.Artifact) (gateway.Artifact, error) {
	if e := validateNarrationSoundRun(run); e != nil {
		return f, e
	}
	if run.NarrationMethodSound.Request.Kind != "assembly" || operation != run.ID+"-step-0001" || f.MIME != "audio/wav" || a.Sink == nil {
		return f, invocationError("NARRATION_AUDIO_INVALID", "原拼接输出身份无法核验")
	}
	original := f
	original.Name = "旁白-原始逐句拼接.wav"
	ref, e := a.Sink(ctx, run, operation+"-source-0", original)
	if e != nil {
		return f, e
	}
	if !strings.HasPrefix(ref, "take:") {
		return f, invocationError("NARRATION_AUDIO_INVALID", "原拼接未保存为实际声音候选")
	}
	candidate, e := a.readNarrationCandidate(ctx, a.Repo.Pool, run, strings.TrimPrefix(ref, "take:"), operation+"-source-0")
	if e != nil {
		return f, e
	}
	if candidate.SHA256 != imageHash(f.Data) || candidate.Bytes != int64(len(f.Data)) {
		return f, invocationError("NARRATION_AUDIO_INVALID", "原拼接字节与保存原件不一致")
	}
	aligned, padding, e := media.PrepareNarrationMillisecondWAV(f.Data, candidate)
	if e != nil {
		return f, e
	}
	provenance := map[string]any{}
	for k, v := range f.Provenance {
		provenance[k] = v
	}
	provenance["narrationPCMAlignment"] = NarrationAlignedOriginalV1{Original: candidate, Padding: padding}
	f.Provenance = provenance
	f.Data = aligned
	f.Name = "旁白-完整样本对齐.wav"
	return f, nil
}
func (a *Activities) narrationAlignedOriginal(ctx context.Context, run Run, selected domain.NarrationAudioCandidateV1) (*NarrationAlignedOriginalV1, error) {
	if run.NarrationMethodSound.Request.Kind != "assembly" {
		return nil, nil
	}
	var raw []byte
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT provenance FROM takes WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, selected.TakeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&raw); e != nil {
		return nil, e
	}
	var p struct {
		Alignment *NarrationAlignedOriginalV1 `json:"narrationPCMAlignment"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Alignment == nil {
		return nil, invocationError("NARRATION_AUDIO_INVALID", "原拼接补样证明缺失")
	}
	expected, e := a.readNarrationCandidate(ctx, a.Repo.Pool, run, p.Alignment.Original.TakeID, run.ID+"-step-0001-source-0")
	if e != nil {
		return nil, e
	}
	if string(marshal(expected)) != string(marshal(p.Alignment.Original)) {
		return nil, invocationError("NARRATION_AUDIO_INVALID", "原拼接证明与实际声音不一致")
	}
	loader := a.LoadAsset
	if a.NarrationLoadAudio != nil {
		loader = a.NarrationLoadAudio
	}
	rawAudio, e := loader(ctx, run.Scope, expected.AssetID)
	if e != nil {
		return nil, e
	}
	aligned, padding, e := media.PrepareNarrationMillisecondWAV(rawAudio, expected)
	if e != nil {
		return nil, e
	}
	output, e := loader(ctx, run.Scope, selected.AssetID)
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(output, aligned) || !bytes.Equal(marshal(padding), marshal(p.Alignment.Padding)) || selected.SHA256 != padding.OutputSHA256 || selected.PCMSHA256 != padding.OutputPCMSHA256 || selected.Samples != padding.OutputSamples {
		return nil, fmt.Errorf("narration aligned output no longer matches complete original PCM")
	}
	return p.Alignment, nil
}
