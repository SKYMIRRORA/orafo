package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"
)

type NarrationAudioCandidateV1 = domain.NarrationAudioCandidateV1

type NarrationSoundResultV1 struct {
	Mix             *NarrationMixOutputV1       `json:"mix,omitempty"`
	AlignedOriginal *NarrationAlignedOriginalV1 `json:"alignedOriginal,omitempty"`
	RunID           string                      `json:"runId"`
	RunRevision     int64                       `json:"runRevision"`
	RunState        State                       `json:"runState"`
	OriginalResult  gateway.Result              `json:"originalResult"`
	Candidate       *NarrationAudioCandidateV1  `json:"candidate,omitempty"`
}

func (a *Activities) narrationAudioCandidateTx(ctx context.Context, tx pgx.Tx, run Run) (NarrationAudioCandidateV1, error) {
	var out NarrationAudioCandidateV1
	if len(run.Result.ArtifactRefs) != 1 || !strings.HasPrefix(run.Result.ArtifactRefs[0], "take:") {
		return out, invocationError("NARRATION_AUDIO_INVALID", "原运行没有一份可核对的声音候选")
	}
	return a.readNarrationCandidate(ctx, tx, run, strings.TrimPrefix(run.Result.ArtifactRefs[0], "take:"), run.ID+"-step-0001-output-0")
}
func (a *Activities) readNarrationCandidate(ctx context.Context, tx branchQuery, run Run, takeID, operation string) (NarrationAudioCandidateV1, error) {
	out := NarrationAudioCandidateV1{TakeID: takeID}
	var provenance []byte
	var mime string
	e := tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id=$5`, out.TakeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.NarrationMethodSound.Source.OutputEntityID).Scan(&out.AssetID, &out.SHA256, &out.Bytes, &mime, &provenance)
	if e != nil {
		return out, e
	}
	var p map[string]any
	loader := a.LoadAsset
	if a.NarrationLoadAudio != nil {
		loader = a.NarrationLoadAudio
	}
	if json.Unmarshal(provenance, &p) != nil || p["operationId"] != operation || mime != "audio/wav" || loader == nil {
		return out, invocationError("NARRATION_AUDIO_INVALID", "原声音产物与实际运行不匹配")
	}
	data, e := loader(ctx, run.Scope, out.AssetID)
	if e != nil {
		return out, e
	}
	if int64(len(data)) != out.Bytes || imageHash(data) != out.SHA256 {
		return out, invocationError("NARRATION_AUDIO_INVALID", "原声音字节与保存摘要不一致")
	}
	// Only actual PCM decoding qualifies a candidate. No model-reported duration,
	// padding, estimated waveform or synthetic transcript is accepted as evidence.
	child, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	ffmpeg := os.Getenv("ORAFO_FFMPEG")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	cmd := exec.CommandContext(child, ffmpeg, "-v", "error", "-xerror", "-nostdin", "-protocol_whitelist", "pipe", "-f", "wav", "-i", "pipe:0", "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "24000", "-f", "s16le", "pipe:1")
	cmd.Stdin = bytes.NewReader(data)
	pcm := &speechPCMBuffer{limit: 24000 * 2 * 1800}
	cmd.Stdout = pcm
	cmd.Stderr = &speechPCMBuffer{limit: 16384}
	if e = cmd.Run(); e != nil || pcm.Len() == 0 || pcm.Len()%2 != 0 {
		return out, invocationError("NARRATION_AUDIO_INVALID", "原声音不能完整解码，未创建可采用候选")
	}
	out.SampleRate = 24000
	out.Samples = int64(pcm.Len() / 2)
	out.PCMSHA256 = imageHash(pcm.Bytes())
	return out, nil
}
func (a *Activities) reconcileNarrationSoundsTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) ([]ProductionDispatch, error) {
	out := []ProductionDispatch{}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	capacity := p.Spec.MaxConcurrent - len(active)
	rows, e := tx.Query(ctx, `SELECT item_id::text,generation,operation_id::text,run_id::text FROM narration_method_generations WHERE invocation_id=$1 AND kind IN('tts','assembly','mix') AND state IN('queued','running','unknown') ORDER BY created_at,operation_id`, p.ID)
	if e != nil {
		return out, e
	}
	list := []ProductionDispatch{}
	for rows.Next() {
		d := ProductionDispatch{ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.NarrationMethodProfileV1, InvocationID: p.ID}}
		if e = rows.Scan(&d.TaskID, &d.Generation, &d.Domain.OperationID, &d.RunID); e != nil {
			rows.Close()
			return out, e
		}
		d.Domain.ItemID = d.TaskID
		list = append(list, d)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, d := range list {
		if active[d.RunID] {
			continue
		}
		run, e := applyRuntimeInputsTx(ctx, tx, d.RunID)
		if e != nil {
			return out, e
		}
		unresolved, e := invocationUnresolved(ctx, tx, run.ID)
		if e != nil {
			return out, e
		}
		if run.State.Terminal() || run.State == WaitingExternal || run.State == Interrupted || unresolved {
			if _, e = a.settleNarrationSoundTx(ctx, tx, p, d, false); e != nil {
				return out, e
			}
			continue
		}
		if p.Control != "" || capacity <= 0 || run.State == Paused || run.State == WaitingInput || run.Control != "" {
			continue
		}
		cause := lockProductionDomainAttempt(a.Repo.narrationSourceContext(ctx), tx, run)
		if cause == nil {
			cause = a.checkNarrationSoundConfiguration(run)
		}
		if cause != nil {
			if _, e = tx.Exec(ctx, `UPDATE narration_method_generations SET reason=$2,updated_at=now() WHERE operation_id=$1`, d.Domain.OperationID, cause.Error()); e != nil {
				return out, e
			}
			continue
		}
		if _, e = tx.Exec(ctx, `UPDATE narration_method_generations SET state='running',reason='',updated_at=now() WHERE operation_id=$1`, d.Domain.OperationID); e != nil {
			return out, e
		}
		out = append(out, d)
		capacity--
	}
	return out, nil
}
func (a *Activities) finishNarrationSound(ctx context.Context, in ProductionDispatch, failed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(in); e != nil {
		return out, e
	}
	if in.Domain.Kind != domain.NarrationMethodProfileV1 {
		return out, invocationError("NARRATION_RUN_UNVERIFIABLE", "原声音派发类型不一致")
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	out, e = a.settleNarrationSoundTx(ctx, tx, p, in, failed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) settleNarrationSoundTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	d := in.Domain
	if p.DomainProfile == nil || p.DomainProfile.SchemaVersion != 1 || p.DomainProfile.Kind != domain.NarrationMethodProfileV1 || d.Kind != p.DomainProfile.Kind || d.InvocationID != p.ID {
		return out, invocationError("NARRATION_RUN_UNVERIFIABLE", "原声音父计划不一致")
	}
	if e := narrationSettlementAuthority(ctx, tx, p); e != nil {
		return out, e
	}
	var state, source string
	var pin []byte
	if e := tx.QueryRow(ctx, `SELECT state,source_digest,pin FROM narration_method_generations WHERE invocation_id=$1 AND operation_id=$2 AND item_id=$3 AND generation=$4 AND run_id=$5`, p.ID, d.OperationID, d.ItemID, in.Generation, in.RunID).Scan(&state, &source, &pin); e != nil {
		return out, e
	}
	// Activity replay/late failure cannot revoke a delivered candidate or receipt.
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return out, nil
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, in.RunID))
	if e != nil {
		return out, e
	}
	if e = validateNarrationSoundRun(run); e != nil {
		return out, e
	}
	var original NarrationSoundSelectionV1
	if json.Unmarshal(pin, &original) != nil || !reflect.DeepEqual(original, *run.NarrationMethodSound) || run.ProductionDomain.OperationID != d.OperationID || run.ProductionDomain.ItemID != d.ItemID || run.ProductionDomain.Generation != in.Generation || run.ProductionDomain.SourceDigest != source || invocationIdentity(run.Scope) != invocationIdentity(p.Scope) {
		return out, invocationError("NARRATION_RUN_UNVERIFIABLE", "原声音代次与完整输入不一致")
	}
	unknown, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	next, reason := "unknown", "原声音外部结果待核对；不会自动重做"
	result := NarrationSoundResultV1{RunID: run.ID, RunRevision: run.Revision, RunState: run.State, OriginalResult: run.Result}
	if !unknown && run.State != WaitingExternal && run.State != Interrupted {
		switch run.State {
		case Succeeded:
			var status string
			var raw []byte
			if e = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE run_id=$1 AND step=1 AND operation_id=$2`, run.ID, run.ID+"-step-0001").Scan(&status, &raw); e != nil {
				return out, e
			}
			var receipt gateway.Result
			if json.Unmarshal(raw, &receipt) != nil || status != "succeeded" || !reflect.DeepEqual(publicProviderResult(receipt), run.Result) {
				return out, invocationError("NARRATION_RUN_UNVERIFIABLE", "原声音成功状态与实际执行回执不一致")
			}
			if p.Control == "cancel" {
				// Preserve the actual completed Run/Attempt and already published
				// artifact references. Ending cannot grant a fresh privileged media
				// read or turn the late result into a newly adoptable candidate.
				next, reason = "delivered", "本次制作已结束；原运行的实际结果与已发布原件均已保留"
				break
			}
			if run.NarrationMethodSound.Request.Kind == "mix" {
				candidate, err := a.narrationMixCandidateTx(ctx, tx, run)
				if err != nil {
					return out, err
				}
				result.Mix = &candidate
			} else {
				candidate, err := a.narrationAudioCandidateTx(ctx, tx, run)
				if err != nil {
					return out, err
				}
				result.Candidate = &candidate
				result.AlignedOriginal, err = a.narrationAlignedOriginal(ctx, run, candidate)
				if err != nil {
					return out, err
				}
			}
			next, reason = "delivered", "实际声音候选已保存；试听与采用仍需明确确认"
		case Failed:
			next, reason = "failed", run.Reason
		case Cancelled:
			next, reason = "cancelled", run.Reason
		default:
			if !childFailed {
				return out, nil
			}
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE narration_method_generations SET state=$2,reason=$3,result=$4,updated_at=now() WHERE operation_id=$1`, d.OperationID, next, reason, marshal(result)); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, nil
}
