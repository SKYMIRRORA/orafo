package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"os"
	"strings"
)

type SeriesAssemblyCandidateV1 struct {
	RunID         string                        `json:"runId"`
	Candidate     domain.SeriesAudioCandidateV1 `json:"candidate"`
	PreviewDigest string                        `json:"previewDigest"`
	Plan          domain.SeriesAssemblyPlanV1   `json:"plan"`
}

func (s *SeriesLocal) loadSeriesAssemblyCandidate(ctx context.Context, scope Scope, c SeriesAssemblyCandidateV1) ([]byte, error) {
	if s == nil || s.Assets == nil {
		return nil, invocationError("SERIES_RENDER_UNAVAILABLE", "原拼接素材读取尚未配置")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	load := func(x context.Context, id string) ([]byte, error) {
		file, e := s.Assets.Resolve(x, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(file)
	}
	wav, plan, e := media.CompileSeriesAssemblyV1(ctx, c.Plan.Source, load)
	if e != nil {
		return nil, e
	}
	actual, e := load(ctx, c.Candidate.AssetID)
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(wav, actual) || imageHash(marshal(plan)) != imageHash(marshal(c.Plan)) || imageHash(actual) != c.Candidate.SHA256 {
		return nil, invocationError("SERIES_RENDER_UNVERIFIABLE", "原完整音轨与实际逐句来源无法核验")
	}
	return actual, nil
}

func (a *Activities) executeSeriesAssembly(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if a.SeriesLocal == nil || a.Repo == nil || a.Sink == nil || a.LoadAsset == nil {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNAVAILABLE", "本地拼接与原件保存服务尚未配置")
	}
	lock, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer lock.Rollback(context.WithoutCancel(ctx))
	if _, e = lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-local:"+in.RunID); e != nil {
		return ProductionTick{}, e
	}
	prepared, run, state, e := a.SeriesLocal.assemblyGate(ctx, in)
	if e != nil {
		return ProductionTick{}, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	plan := prepared.preview.AssemblyPlan
	ref, e := a.Sink(ctx, run, run.ID+"-series-assembly-v1", gateway.Artifact{Name: "本版逐句拼接.wav", MIME: "audio/wav", Data: prepared.wav, Provenance: map[string]any{"kind": "series_local_assembly", "seriesInvocationId": in.Domain.InvocationID, "seriesOperationId": in.Domain.OperationID, "previewDigest": prepared.preview.Digest, "assemblyPlanDigest": plan.Digest, "sourceDigest": plan.SourceDigest, "pcmSHA256": plan.PCMSHA256, "loudnessProcessing": "none", "adoption": "candidate_only"}})
	if e != nil {
		return ProductionTick{}, e
	}
	if !strings.HasPrefix(ref, "take:") {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "实际拼接未返回原候选")
	}
	c := SeriesAssemblyCandidateV1{RunID: run.ID, Candidate: domain.SeriesAudioCandidateV1{TakeID: strings.TrimPrefix(ref, "take:"), SHA256: plan.SHA256, Bytes: plan.Bytes, SampleRate: 24000, Samples: plan.OutputSamples, PCMSHA256: plan.PCMSHA256}, PreviewDigest: prepared.preview.Digest, Plan: plan}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.Domain.InvocationID); e != nil {
		return ProductionTick{}, e
	}
	parent, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return ProductionTick{}, e
	}
	fresh, _, state, e := a.SeriesLocal.assemblyGateTx(ctx, tx, parent, in)
	if e != nil {
		return ProductionTick{}, e
	}
	if state == "delivered" || state == "failed" || state == "cancelled" {
		return ProductionTick{Done: true}, nil
	}
	var hash, mime string
	var size int64
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id=$5`, c.Candidate.TakeID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0]).Scan(&c.Candidate.AssetID, &hash, &size, &mime, &raw)
	if e != nil {
		return ProductionTick{}, e
	}
	var proof domain.Row
	if c.Candidate.Validate() != nil || hash != plan.SHA256 || size != plan.Bytes || mime != "audio/wav" || json.Unmarshal(raw, &proof) != nil || domain.String(proof, "operationId") != run.ID+"-series-assembly-v1" || domain.String(proof, "previewDigest") != fresh.preview.Digest || domain.String(proof, "assemblyPlanDigest") != plan.Digest {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "保存的实际拼接与原固定计划不一致")
	}
	actual, e := a.LoadAsset(ctx, run.Scope, c.Candidate.AssetID)
	if e != nil {
		return ProductionTick{}, e
	}
	if !bytes.Equal(actual, fresh.wav) || imageHash(actual) != plan.SHA256 {
		return ProductionTick{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "原拼接字节与逐样本计划不一致")
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state='delivered',result=$2,reason='实际拼接已保存，仍须完整试听后采用',updated_at=now() WHERE operation_id=$1`, in.Domain.OperationID, marshal(c)); e != nil {
		return ProductionTick{}, e
	}
	if e = productionRunState(ctx, tx, run.ID, Succeeded, ""); e != nil {
		return ProductionTick{}, e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, run.ID, marshal(productionResult([]string{"take:" + c.Candidate.TakeID}))); e != nil {
		return ProductionTick{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, parent.ID, "orafo-plan-"+parent.ID, domain.SeriesAdaptationDerivedIDV1(in.Domain.OperationID, "signal", "assembly-delivered")); e != nil {
		return ProductionTick{}, e
	}
	return ProductionTick{Done: true}, tx.Commit(ctx)
}

// Keep the persisted candidate separate from any later listening decision.
func seriesAssemblyCandidateTx(ctx context.Context, tx pgx.Tx, scope Scope, parent, variant, operation string) (SeriesAssemblyCandidateV1, error) {
	var out SeriesAssemblyCandidateV1
	var raw, pin []byte
	var state, runState string
	e := tx.QueryRow(ctx, `SELECT g.result,g.pin,g.state,r.state FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.variant_key=$2 AND g.operation_id=$3 AND g.kind='assembly' AND r.workspace_id=$4 AND r.project_id=$5 AND r.actor_id=$6`, parent, variant, operation, scope.WorkspaceID, scope.ProjectID, scope.ActorID).Scan(&raw, &pin, &state, &runState)
	if e != nil {
		return out, e
	}
	var preview SeriesAssemblyRenderPreviewV1
	if state != "delivered" || runState != string(Succeeded) || json.Unmarshal(pin, &preview) != nil || validateSeriesAssemblyRenderPreview(preview) != nil || preview.Scope != invocationIdentity(scope) || json.Unmarshal(raw, &out) != nil || out.Candidate.Validate() != nil || out.PreviewDigest != preview.Digest || out.RunID != domain.SeriesAdaptationDerivedIDV1(operation, "run", "assembly") || imageHash(marshal(out.Plan)) != imageHash(marshal(preview.AssemblyPlan)) || out.Candidate.SHA256 != out.Plan.SHA256 || out.Candidate.Bytes != out.Plan.Bytes || out.Candidate.Samples != out.Plan.OutputSamples || out.Candidate.PCMSHA256 != out.Plan.PCMSHA256 {
		return SeriesAssemblyCandidateV1{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "原拼接候选和完整声音来源无法核验")
	}
	return out, nil
}
