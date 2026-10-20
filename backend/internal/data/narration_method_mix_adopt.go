package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
)

type NarrationMixFileVerifier func(context.Context, Principal, string, string, int64) error
type narrationMixVerifierKey struct{}

func WithNarrationMixFileVerifier(ctx context.Context, v NarrationMixFileVerifier) context.Context {
	return context.WithValue(ctx, narrationMixVerifierKey{}, v)
}

func (x *commandTx) narrationMixAdoption(r domain.NarrationStepRequestV1, s narrationStepState) error {
	a := r.Operation.Mix
	if a == nil || a.Validate() != nil {
		return narrationStepConflict("请先试听完整混音并核对字幕")
	}
	var raw, pin, result []byte
	var assetID, runID string
	e := x.tx.QueryRow(x.ctx, `SELECT a.proof,a.asset_id::text,a.run_id::text,g.pin,g.result FROM narration_method_audio_publications a JOIN narration_method_generations g ON g.operation_id=a.operation_id AND g.invocation_id=a.invocation_id AND g.run_id=a.run_id WHERE a.operation_id=$1 AND a.invocation_id=$2 AND a.take_id=$3 AND g.kind='mix' AND g.state='delivered'`, a.OperationID, r.InvocationID, a.TakeID).Scan(&raw, &assetID, &runID, &pin, &result)
	if e != nil {
		return e
	}
	var proof NarrationAudioPublicationV1
	var frozen struct {
		Scope   domain.NarrationMethodScopeV1 `json:"scope"`
		Request struct {
			Document domain.NarrationSoundDocumentV1 `json:"document"`
			Mix      struct {
				Subtitles domain.NarrationSubtitleSelectionV1 `json:"subtitles"`
			} `json:"mix"`
		} `json:"request"`
		Source struct {
			TextDigest string                          `json:"textDigest"`
			Mix        *domain.NarrationMixPlanV1      `json:"mix"`
			Subtitles  *domain.NarrationSubtitlePlanV1 `json:"subtitles"`
		} `json:"source"`
	}
	var actual struct {
		RunID    string `json:"runId"`
		RunState string `json:"runState"`
		Mix      *struct {
			TakeID  string          `json:"takeId"`
			AssetID string          `json:"assetId"`
			SHA256  string          `json:"sha256"`
			Bytes   int64           `json:"bytes"`
			Report  json.RawMessage `json:"report"`
		} `json:"mix"`
	}
	if json.Unmarshal(raw, &proof) != nil || ValidateNarrationAudioPublicationV1(proof) != nil || json.Unmarshal(pin, &frozen) != nil || json.Unmarshal(result, &actual) != nil || proof.Plan.Digest != a.PlanDigest || proof.OperationID != a.OperationID || proof.InvocationID != r.InvocationID || proof.RunID != runID || frozen.Scope != s.Plan.Source.Scope || frozen.Source.Mix == nil || frozen.Source.Subtitles == nil || !sameTextRevisionJSON(marshalJSON(frozen.Source.Mix), marshalJSON(proof.Plan)) || frozen.Source.TextDigest != s.Draft.TextAcceptedDigest || actual.Mix == nil || actual.RunID != runID || actual.RunState != "succeeded" || actual.Mix.TakeID != a.TakeID || actual.Mix.AssetID != assetID || actual.Mix.SHA256 != proof.SHA256 || actual.Mix.Bytes != proof.Size || !sameTextRevisionJSON(actual.Mix.Report, proof.Report) {
		return narrationStepConflict("所试听混音与原运行完整报告不一致")
	}
	// Re-check the complete currently adopted sentence/voice/timing collection,
	// not just the presence of any captions. Own reservation is already excluded
	// by narrationStepStateTx; unrelated pending operations remain forbidden.
	subtitles, e := resolveNarrationSubtitlesStateTx(x.ctx, x.tx, x.p, x.c.ProjectID, r.InvocationID, r.SourceDigest, frozen.Request.Mix.Subtitles, s)
	if e != nil {
		return e
	}
	if subtitles.Digest != proof.Plan.SubtitleDigest || !sameTextRevisionJSON(marshalJSON(subtitles), marshalJSON(frozen.Source.Subtitles)) {
		return narrationStepConflict("当前声音或字幕已改变，请重新混音并审听")
	}
	if s.Plan.Input.OutputMode == "dub" {
		doc, e := x.load("speechDocument", s.Plan.SpeechDocumentID, false)
		if e != nil {
			return e
		}
		if frozen.Request.Document.ID != s.Plan.SpeechDocumentID || int64(domain.Number(doc, "revision")) != frozen.Request.Document.Revision {
			return narrationStepConflict("当前声音稿已改变，请重新核对混音")
		}
	}
	take, e := x.load("take", a.TakeID, false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", assetID, false)
	if e != nil {
		return e
	}
	if domain.String(take, "entity_id") != s.Plan.OutputEntityID || domain.String(take, "asset_id") != assetID || domain.String(asset, "sha256") != proof.SHA256 || int64(domain.Number(asset, "size")) != proof.Size {
		return narrationStepConflict("原混音文件已改变")
	}
	verify, _ := x.ctx.Value(narrationMixVerifierKey{}).(NarrationMixFileVerifier)
	if verify == nil {
		return domain.E("narration_source_unavailable", "实际混音文件核验器尚未连接")
	}
	if e = verify(x.ctx, x.p, assetID, proof.SHA256, proof.Size); e != nil {
		return e
	}
	for _, l := range proof.Plan.Choices.Layers {
		t, e := x.load("take", l.Source.TakeID, false)
		if e != nil {
			return e
		}
		source, e := x.load("asset", l.Source.AssetID, false)
		if e != nil {
			return e
		}
		if domain.String(t, "entity_id") != l.Source.EntityID || domain.String(t, "asset_id") != l.Source.AssetID || domain.String(source, "sha256") != l.Source.SHA256 || int64(domain.Number(source, "size")) != l.Source.Size {
			return narrationStepConflict("固定混音原件已改变")
		}
		if e = verify(x.ctx, x.p, l.Source.AssetID, l.Source.SHA256, l.Source.Size); e != nil {
			return e
		}
	}
	return nil
}
