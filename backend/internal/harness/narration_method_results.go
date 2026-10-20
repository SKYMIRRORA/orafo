package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type NarrationBudgetUsageV1 struct {
	TTSOperations   int   `json:"ttsOperations"`
	ASROperations   int   `json:"asrOperations"`
	ASRMilliseconds int64 `json:"asrMilliseconds"`
	LocalMixes      int   `json:"localMixes"`
	Commands        int   `json:"commands"`
}

// A generation is the saved result of the original Run/job. It is never a
// substitute for the original actor's full admission/action receipt.
type NarrationGenerationV1 struct {
	OperationID           string                                      `json:"operationId"`
	ItemID                string                                      `json:"itemId"`
	Generation            int                                         `json:"generation"`
	Kind                  string                                      `json:"kind"`
	State                 string                                      `json:"state"`
	Reason                string                                      `json:"reason"`
	RunID                 string                                      `json:"runId"`
	TranscriptionJobID    string                                      `json:"transcriptionJobId"`
	HasUnresolvedExternal bool                                        `json:"hasUnresolvedExternal"`
	RunState              State                                       `json:"runState"`
	Sound                 *NarrationSoundSelectionV1                  `json:"sound"`
	Result                *NarrationSoundResultV1                     `json:"result"`
	Transcript            *domain.NarrationMethodTranscriptSnapshotV1 `json:"transcript"`
	CreatedAt             time.Time                                   `json:"createdAt"`
}
type NarrationPackageResultV1 struct {
	PackageID  string                        `json:"packageId"`
	Revision   int64                         `json:"revision"`
	Plan       domain.NarrationPackagePlanV1 `json:"plan"`
	AssetID    string                        `json:"assetId"`
	TakeID     string                        `json:"takeId"`
	CommandID  string                        `json:"commandId"`
	SHA256     string                        `json:"sha256"`
	Size       int64                         `json:"size"`
	AcceptedBy string                        `json:"acceptedBy"`
	AcceptedAt time.Time                     `json:"acceptedAt"`
}

func readNarrationResultsTx(ctx context.Context, tx pgx.Tx, out *NarrationMethodInvocationV1) error {
	if e := tx.QueryRow(ctx, `SELECT tts_spent,asr_spent,asr_milliseconds_spent,mixes_spent,commands_spent FROM narration_method_invocations WHERE invocation_id=$1`, out.InvocationID).Scan(&out.Usage.TTSOperations, &out.Usage.ASROperations, &out.Usage.ASRMilliseconds, &out.Usage.LocalMixes, &out.Usage.Commands); e != nil {
		return e
	}
	out.Generations = []NarrationGenerationV1{}
	out.Packages = []NarrationPackageResultV1{}
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.item_id::text,g.generation,g.kind,g.state,g.reason,COALESCE(g.run_id::text,''),COALESCE(g.transcription_job_id::text,''),g.pin,g.result,g.created_at,COALESCE(r.state,''),EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=g.run_id::text AND a.status IN('dispatching','accepted_pending','unknown_outcome')) OR COALESCE(j.state IN('dispatching','receipt_saved','unknown_outcome'),false) FROM narration_method_generations g LEFT JOIN runtime_runs r ON r.id=g.run_id::text LEFT JOIN transcription_jobs j ON j.id=g.transcription_job_id WHERE g.invocation_id=$1 ORDER BY g.created_at,g.operation_id`, out.InvocationID)
	if e != nil {
		return e
	}
	for rows.Next() {
		var v NarrationGenerationV1
		var pin, result []byte
		if e = rows.Scan(&v.OperationID, &v.ItemID, &v.Generation, &v.Kind, &v.State, &v.Reason, &v.RunID, &v.TranscriptionJobID, &pin, &result, &v.CreatedAt, &v.RunState, &v.HasUnresolvedExternal); e != nil {
			rows.Close()
			return e
		}
		v.CreatedAt = v.CreatedAt.UTC()
		if v.Kind == "asr" {
			if len(result) > 0 && string(result) != "null" {
				v.Transcript = &domain.NarrationMethodTranscriptSnapshotV1{}
				if e = json.Unmarshal(result, v.Transcript); e != nil {
					rows.Close()
					return e
				}
			}
		} else {
			v.Sound = &NarrationSoundSelectionV1{}
			if e = json.Unmarshal(pin, v.Sound); e != nil {
				rows.Close()
				return e
			}
			if v.Sound.Request.InvocationID != out.InvocationID || v.Sound.Request.Generation != v.Generation || v.Sound.Scope != (SkillInvocationScopeV1{WorkspaceID: out.Plan.Source.Scope.WorkspaceID, ProjectID: out.Plan.Source.Scope.ProjectID, BranchID: out.Plan.Source.Scope.BranchID, ActorID: out.Plan.Source.Scope.ActorID}) {
				rows.Close()
				return invocationError("NARRATION_METHOD_UNVERIFIABLE", "原声音来源不属于本次制作")
			}
			if len(result) > 0 && string(result) != "null" {
				v.Result = &NarrationSoundResultV1{}
				if e = json.Unmarshal(result, v.Result); e != nil {
					rows.Close()
					return e
				}
				if v.Result.RunID != v.RunID {
					rows.Close()
					return invocationError("NARRATION_METHOD_UNVERIFIABLE", "原声音结果身份不一致")
				}
			}
		}
		out.Generations = append(out.Generations, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	rows, e = tx.Query(ctx, `SELECT package_id::text,revision,manifest,asset_id::text,take_id::text,command_id::text,sha256,size,accepted_by::text,accepted_at FROM narration_method_packages WHERE invocation_id=$1 ORDER BY revision,package_id`, out.InvocationID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var v NarrationPackageResultV1
		var raw []byte
		if e = rows.Scan(&v.PackageID, &v.Revision, &raw, &v.AssetID, &v.TakeID, &v.CommandID, &v.SHA256, &v.Size, &v.AcceptedBy, &v.AcceptedAt); e != nil {
			return e
		}
		v.AcceptedAt = v.AcceptedAt.UTC()
		if json.Unmarshal(raw, &v.Plan) != nil || domain.ValidateNarrationPackagePlanV1(v.Plan) != nil || v.Plan.Request.InvocationID != out.InvocationID || v.Plan.Manifest.Scope != out.Plan.Source.Scope {
			return invocationError("NARRATION_METHOD_UNVERIFIABLE", "原固定包清单无法核对")
		}
		out.Packages = append(out.Packages, v)
	}
	return rows.Err()
}
