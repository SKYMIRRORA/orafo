package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"reflect"
)

// A deterministic local step inside the original Creative workflow. Retrying
// this renderer never issues a provider request. Original paid unknowns remain
// blocked by the parent admission guards and are not converted into local jobs.
func (a *Activities) executeNarrationMix(ctx context.Context, run Run, step int) (StepResult, error) {
	if step != 1 || validateNarrationSoundRun(run) != nil || run.NarrationMethodSound.Request.Kind != "mix" || a.Repo.NarrationAssets == nil {
		return StepResult{}, invocationError("NARRATION_RUN_UNVERIFIABLE", "原混音执行环境或身份无法核对")
	}
	op := run.ID + "-step-0001"
	attempt, e := a.Repo.Attempt(ctx, op)
	if e == nil {
		if attempt.Status == "succeeded" || attempt.Status == "failed" {
			return attemptStep(attempt), nil
		}
		if result, se := a.loadSpool(op); se == nil {
			attempt.Result = result
			return a.finalize(ctx, run, attempt)
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return StepResult{}, e
	} else {
		attempt = Attempt{OperationID: op, RunID: run.ID, Step: 1, Status: "dispatching", Request: gateway.Request{OperationID: op, Modality: "audio_mix", Count: 1, MaxOutputTokens: 1}, Render: PromptRender{}}
		ok, e := a.Repo.PrepareAttempt(ctx, run, attempt)
		if e != nil {
			return StepResult{Step: 1, Outcome: "requires_input", Reason: e.Error()}, nil
		}
		if !ok {
			return a.executeNarrationMix(ctx, run, step)
		}
	}
	callCtx, finish := a.providerContext(ctx, run.ID, op)
	defer finish()
	files := a.Repo.NarrationAssets
	p := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID, Role: "editor"}
	mix := run.NarrationMethodSound.Source.Mix
	root := a.SpoolRoot
	if root == "" {
		return StepResult{}, invocationError("NARRATION_LOCAL_AUDIO_UNAVAILABLE", "本地混音保留目录未连接")
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return StepResult{}, e
	}
	dir, e := os.MkdirTemp(root, "narration-mix-")
	if e != nil {
		return StepResult{}, e
	}
	defer os.RemoveAll(dir)
	output := filepath.Join(dir, "mixed.wav")
	resolver := func(ctx context.Context, s domain.RenderSource) (string, error) {
		if s.ProjectID != run.Scope.ProjectID {
			return "", invocationError("NARRATION_SOUND_CONFLICT", "原音轨不属于此项目")
		}
		path, e := files.Resolve(ctx, p, s.AssetID)
		if e != nil {
			return "", e
		}
		hash, size, e := objectstore.HashFileContext(ctx, path)
		if e != nil {
			return "", e
		}
		if hash != s.SHA256 || size != s.Size {
			return "", invocationError("NARRATION_SOUND_CONFLICT", "原音轨字节已变化")
		}
		return path, nil
	}
	report, e := media.RenderAudioDeliveryV1(callCtx, mix.Render, resolver, output)
	if e != nil {
		return StepResult{Step: 1, Outcome: "requires_input", Reason: "NARRATION_LOCAL_MIX_HELD: " + e.Error() + "；原计划已保留，恢复仅重做同一本地渲染"}, nil
	}
	proof := data.NarrationAudioPublicationV1{InvocationID: run.ProductionDomain.InvocationID, OperationID: run.ProductionDomain.OperationID, RunID: run.ID, Plan: *mix, Report: marshal(report), SHA256: report.Output.SHA256, Size: report.Output.Size}
	_, take, e := files.RegisterNarrationMixOutputV1(callCtx, p, proof, run.NarrationMethodSound.Source.OutputEntityID, "旁白与字幕-混音候选.wav", output)
	if e != nil {
		return StepResult{Step: 1, Outcome: "requires_input", Reason: "NARRATION_MIX_PUBLICATION_HELD: " + e.Error()}, nil
	}
	result := gateway.Result{Outcome: "completed", UsageCertainty: "not_applicable", ArtifactRefs: []string{"take:" + take.ID}}
	if e = a.saveSpool(op, result); e != nil {
		return StepResult{}, e
	}
	attempt.Result = result
	return a.finalize(ctx, run, attempt)
}
func (a *Activities) narrationMixCandidateTx(ctx context.Context, tx pgx.Tx, run Run) (NarrationMixOutputV1, error) {
	var out NarrationMixOutputV1
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT p.asset_id::text,p.take_id::text,p.proof,a.sha256,a.size FROM narration_method_audio_publications p JOIN takes t ON t.id=p.take_id JOIN assets a ON a.id=p.asset_id AND a.id=t.asset_id WHERE p.operation_id=$1 AND p.invocation_id=$2 AND p.run_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6`, run.ProductionDomain.OperationID, run.ProductionDomain.InvocationID, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&out.AssetID, &out.TakeID, &raw, &out.SHA256, &out.Bytes)
	if e != nil {
		return out, e
	}
	var proof data.NarrationAudioPublicationV1
	if json.Unmarshal(raw, &proof) != nil || data.ValidateNarrationAudioPublicationV1(proof) != nil || !reflect.DeepEqual(proof.Plan, *run.NarrationMethodSound.Source.Mix) || proof.SHA256 != out.SHA256 || proof.Size != out.Bytes || len(run.Result.ArtifactRefs) != 1 || run.Result.ArtifactRefs[0] != "take:"+out.TakeID || a.Repo.NarrationAssets == nil {
		return out, invocationError("NARRATION_RUN_UNVERIFIABLE", "原混音产物与完整运行证明不一致")
	}
	if e = json.Unmarshal(proof.Report, &out.Report); e != nil {
		return out, e
	}
	path, e := a.Repo.NarrationAssets.Resolve(ctx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID, Role: "editor"}, out.AssetID)
	if e != nil {
		return out, e
	}
	hash, size, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return out, e
	}
	if hash != out.SHA256 || size != out.Bytes {
		return out, invocationError("NARRATION_AUDIO_INVALID", "实际混音原件已缺失或损坏")
	}
	return out, nil
}
