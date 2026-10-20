package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"
)

// Original identity lookup grants no dispatch or fresh media read. It is also
// usable to settle an already stopped parent after its actor loses authoring.
func originalSeriesSoundTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch) (Run, string, error) {
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || p.DomainProfile.InvocationID != p.ID || in.Domain == nil || in.Domain.Kind != p.DomainProfile.Kind || in.Domain.InvocationID != p.ID {
		return Run{}, "", invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音父计划身份不一致")
	}
	var raw []byte
	var runID, state, item, digest string
	var generation int
	if e := tx.QueryRow(ctx, `SELECT pin,run_id,state,item_id::text,generation,source_digest FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND kind='tts'`, p.ID, in.Domain.OperationID).Scan(&raw, &runID, &state, &item, &generation, &digest); e != nil {
		return Run{}, "", e
	}
	var preview SeriesSoundPreviewV1
	if json.Unmarshal(raw, &preview) != nil || validateSeriesSoundPreview(preview) != nil || preview.Scope != invocationIdentity(p.Scope) || !reflect.DeepEqual(seriesSoundDispatch(preview), in) || runID != in.RunID || item != in.TaskID || generation != in.Generation || digest != preview.Digest {
		return Run{}, "", invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音代次与完整预览不一致")
	}
	run, e := scanRun(tx.QueryRow(ctx, "SELECT "+runColumns+" FROM runtime_runs WHERE id=$1", runID))
	if e != nil {
		return run, state, e
	}
	if e = validateSeriesSoundRun(run); e != nil {
		return run, state, e
	}
	if !reflect.DeepEqual(run.SeriesSound, &preview) {
		return Run{}, "", invocationError("SERIES_SOUND_UNVERIFIABLE", "原运行不能替换已受理的配音输入")
	}
	return run, state, nil
}

type SeriesSoundResultV1 struct {
	RunID          string                         `json:"runId"`
	RunRevision    int64                          `json:"runRevision"`
	RunState       State                          `json:"runState"`
	OriginalResult gateway.Result                 `json:"originalResult"`
	Candidate      *domain.SeriesAudioCandidateV1 `json:"candidate"`
}

func seriesDispatchRunIDs(list []ProductionDispatch) []string {
	out := []string{}
	for _, v := range list {
		out = append(out, v.RunID)
	}
	return out
}
func (a *Activities) finishSeriesCreative(ctx context.Context, in ProductionDispatch, failed bool) (ProductionTick, error) {
	if in.Domain == nil || in.Domain.Kind != domain.SeriesAdaptationProfileV1 {
		return ProductionTick{}, invocationError("SERIES_RUN_UNVERIFIABLE", "原领域派发身份不一致")
	}
	var kind string
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT kind FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND run_id=$3`, in.Domain.InvocationID, in.Domain.OperationID, in.RunID).Scan(&kind); e != nil {
		return ProductionTick{}, e
	}
	if kind == "tts" {
		return a.finishSeriesSound(ctx, in, failed)
	}
	if kind == "translation" {
		return a.finishSeriesTranslation(ctx, in, failed)
	}
	return ProductionTick{}, invocationError("SERIES_RUN_UNVERIFIABLE", "原代次不是已注册的生成操作")
}
func (a *Activities) seriesAudioCandidateTx(ctx context.Context, tx pgx.Tx, run Run) (out domain.SeriesAudioCandidateV1, e error) {
	f := run.SeriesSound
	if f == nil || len(run.Result.ArtifactRefs) != 1 || !strings.HasPrefix(run.Result.ArtifactRefs[0], "take:") {
		return out, invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音未保存唯一实际声音原件")
	}
	operation := run.ID + "-step-0001-output-0"
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+run.Scope.WorkspaceID+":"+run.Scope.ProjectID+":"+operation)).String()
	out.TakeID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":take")).String()
	out.AssetID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":asset")).String()
	if run.Result.ArtifactRefs[0] != "take:"+out.TakeID {
		return out, invocationError("SERIES_SOUND_UNVERIFIABLE", "声音候选不属于原配音保存操作")
	}
	var mime string
	var provenance []byte
	e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id WHERE t.id=$1 AND t.asset_id=$2 AND t.entity_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 FOR SHARE OF t,a`, out.TakeID, out.AssetID, f.Segment.EntityID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&out.SHA256, &out.Bytes, &mime, &provenance)
	if e != nil {
		return
	}
	var p map[string]any
	if json.Unmarshal(provenance, &p) != nil || p["runId"] != run.ID || p["operationId"] != operation || p["speechDocumentId"] != f.Request.Segment.DocumentID || p["speechSegmentId"] != f.Request.Segment.SegmentID || p["speechDigest"] != f.Request.ExpectedAudioDigest || mime != "audio/wav" || a.LoadAsset == nil {
		return out, invocationError("SERIES_SOUND_UNVERIFIABLE", "原声音与实际句稿来源不一致")
	}
	raw, e := a.LoadAsset(ctx, run.Scope, out.AssetID)
	if e != nil {
		return out, e
	}
	if int64(len(raw)) != out.Bytes || imageHash(raw) != out.SHA256 {
		return out, invocationError("SERIES_SOUND_UNVERIFIABLE", "原声音实际字节不匹配")
	}
	child, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	ffmpeg := os.Getenv("ORAFO_FFMPEG")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	commandLine := exec.CommandContext(child, ffmpeg, "-v", "error", "-xerror", "-nostdin", "-protocol_whitelist", "pipe", "-f", "wav", "-i", "pipe:0", "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "24000", "-f", "s16le", "pipe:1")
	commandLine.Stdin = bytes.NewReader(raw)
	pcm := &speechPCMBuffer{limit: 24000 * 2 * 500}
	commandLine.Stdout = pcm
	commandLine.Stderr = &speechPCMBuffer{limit: 16384}
	if e = commandLine.Run(); e != nil || pcm.Len() == 0 || pcm.Len()%2 != 0 {
		return out, invocationError("SERIES_SOUND_UNVERIFIABLE", "原声音无法完整解码，未创建可采用候选")
	}
	out.SampleRate = 24000
	out.Samples = int64(pcm.Len() / 2)
	out.PCMSHA256 = imageHash(pcm.Bytes())
	return out, out.Validate()
}
func (a *Activities) finishSeriesSound(ctx context.Context, in ProductionDispatch, failed bool) (ProductionTick, error) {
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.Domain.InvocationID); e != nil {
		return ProductionTick{}, e
	}
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return ProductionTick{}, e
	}
	out, e := a.settleSeriesSoundTx(ctx, tx, p, in, failed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) settleSeriesSoundTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, failed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	run, state, e := originalSeriesSoundTx(ctx, tx, p, in)
	if e != nil {
		return out, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return out, nil
	}
	if p.Control != "cancel" {
		if e = projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
			return out, e
		}
		if e = validateBranch(ctx, tx, p.Scope, true); e != nil {
			return out, e
		}
	}
	unknown, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	if unknown && run.State == Running && !failed {
		return out, nil
	}
	next, reason := "unknown", "原配音外部结果尚待核对，不会自动重做"
	result := SeriesSoundResultV1{RunID: run.ID, RunRevision: run.Revision, RunState: run.State, OriginalResult: publicProviderResult(run.Result)}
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
				return out, invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音成功状态与实际请求回执不一致")
			}
			next = "delivered"
			if p.Control == "cancel" {
				reason = "制作已结束，原配音结果和原件保留；未继续采用"
				break
			}
			candidate, err := a.seriesAudioCandidateTx(ctx, tx, run)
			if err != nil {
				return out, err
			}
			if candidate.Samples > run.SeriesSound.Request.MaxAudioMilliseconds*24 {
				reason = "原配音请求已完成，但实际声音超出本句明确的接收时长；原件保留，未通过候选检查"
			} else {
				result.Candidate = &candidate
				reason = "本句实际声音候选已就绪，仍需亲自试听并明确采用"
			}
		case Failed:
			next, reason = "failed", run.Reason
		case Cancelled:
			next, reason = "cancelled", run.Reason
		default:
			if !failed {
				return out, nil
			}
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state=$2,reason=$3,result=$4,updated_at=now() WHERE operation_id=$1`, in.Domain.OperationID, next, reason, marshal(result)); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, nil
}

type SeriesSoundGenerationV1 struct {
	OperationID string               `json:"operationId"`
	VariantKey  string               `json:"variantKey"`
	ItemID      string               `json:"itemId"`
	Generation  int                  `json:"generation"`
	RunID       string               `json:"runId"`
	RunState    State                `json:"runState"`
	State       string               `json:"state"`
	Reason      string               `json:"reason"`
	Preview     SeriesSoundPreviewV1 `json:"preview"`
	Result      *SeriesSoundResultV1 `json:"result"`
	CreatedAt   time.Time            `json:"createdAt"`
}

func seriesSoundGenerationsTx(ctx context.Context, tx pgx.Tx, p seriesInvocationRecord) ([]SeriesSoundGenerationV1, error) {
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.variant_key::text,g.item_id::text,g.generation,g.run_id,r.state,g.state,g.reason,g.pin,g.result,g.created_at FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.kind='tts' ORDER BY g.created_at,g.operation_id`, p.Plan.InvocationID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []SeriesSoundGenerationV1{}
	for rows.Next() {
		var v SeriesSoundGenerationV1
		var raw, result []byte
		if e = rows.Scan(&v.OperationID, &v.VariantKey, &v.ItemID, &v.Generation, &v.RunID, &v.RunState, &v.State, &v.Reason, &raw, &result, &v.CreatedAt); e != nil {
			return nil, e
		}
		v.CreatedAt = v.CreatedAt.UTC()
		if json.Unmarshal(raw, &v.Preview) != nil || validateSeriesSoundPreview(v.Preview) != nil || v.Preview.Scope != p.Scope || v.Preview.Request.InvocationID != p.Plan.InvocationID || v.Preview.Request.OperationID != v.OperationID || v.Preview.Request.VariantKey != v.VariantKey || v.Preview.Request.Generation != v.Generation || seriesSoundRun(v.Preview).ID != v.RunID || seriesSoundRun(v.Preview).ProductionDomain.ItemID != v.ItemID {
			return nil, invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音代次记录无法核对")
		}
		if len(result) > 0 && string(result) != "null" {
			if json.Unmarshal(result, &v.Result) != nil || v.Result == nil || v.Result.RunID != v.RunID || v.Result.RunRevision < 1 {
				return nil, invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音实际结果无法核对")
			}
		}
		if v.Result != nil && v.Result.Candidate != nil {
			c := v.Result.Candidate
			if v.State != "delivered" || v.RunState != Succeeded || c.Validate() != nil || c.Samples > v.Preview.Request.MaxAudioMilliseconds*24 {
				return nil, invocationError("SERIES_SOUND_UNVERIFIABLE", "声音候选不属于此已完成任务")
			}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
