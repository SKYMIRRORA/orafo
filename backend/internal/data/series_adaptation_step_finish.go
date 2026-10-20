package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func (b *seriesCommandBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	r := b.plan.Request
	receipt, e := scanSeriesStepReceipt(tx.QueryRow(ctx, "SELECT "+seriesStepColumns+" FROM series_adaptation_actions WHERE operation_id=$1", r.OperationID))
	if e != nil {
		return e
	}
	if receipt.State != "received" || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) {
		return seriesStepConflict("原保留操作已改变，整次未写入")
	}
	if r.Kind == "speech" && r.Speech.Kind == "transcribe" {
		if _, e = seriesTranscriptionSource(b.plan); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_generations(operation_id,invocation_id,variant_key,item_id,generation,kind,transcription_job_id,state,source_digest,pin) VALUES($1,$2,$3,$4,$5,'asr',$6,'queued',$7,$8)`, r.OperationID, r.InvocationID, r.VariantKey, seriesASRItem(r), r.Speech.Transcribe.Generation, c.CommandID, b.plan.Digest, marshalJSON(b.plan)); e != nil {
			return e
		}
	}
	if r.Kind == "candidate-adopt" {
		var review []byte
		if e = tx.QueryRow(ctx, `SELECT review FROM series_adaptation_variants WHERE invocation_id=$1 AND variant_key=$2`, r.InvocationID, r.VariantKey).Scan(&review); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_variants SET adopted=jsonb_build_object('candidate',$3::jsonb,'review',$4::jsonb,'commandId',$5::text,'operationId',$6::text,'planDigest',$7::text) WHERE invocation_id=$1 AND variant_key=$2`, r.InvocationID, r.VariantKey, marshalJSON(r.Candidate), review, c.CommandID, r.OperationID, r.ExpectedPlanDigest); e != nil {
			return e
		}
	}
	tag, e := tx.Exec(ctx, `UPDATE series_adaptation_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2`, r.InvocationID, r.ExpectedRevision)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return seriesStepConflict("制作修订已改变，整次未写入")
	}
	if r.Kind == "package-publish" {
		proof := r.Package
		assetID := domain.SeriesAdaptationDerivedIDV1(c.CommandID, "asset", "package")
		takeID := domain.SeriesAdaptationDerivedIDV1(c.CommandID, "take", "package")
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_packages(package_id,invocation_id,revision,manifest,manifest_sha256,state,accepted_by,accepted_at,asset_id,take_id,command_id,sha256,size) VALUES($1,$2,$3,$4,$5,'complete',$6,now(),$7,$8,$9,$10,$11)`, proof.Plan.Manifest.Request.PackageID, r.InvocationID, r.ExpectedRevision+1, marshalJSON(proof.Plan.Manifest), proof.Plan.ManifestSHA256, p.UserID, assetID, takeID, c.CommandID, proof.ArchiveSHA256, proof.ArchiveSize); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_invocations SET stage='complete' WHERE invocation_id=$1`, r.InvocationID); e != nil {
			return e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_revisions(invocation_id,revision,snapshot,actor_id,operation_id) SELECT invocation_id,revision,jsonb_build_object('invocation',to_jsonb(n),'variants',(SELECT jsonb_agg(to_jsonb(v) ORDER BY variant_key) FROM series_adaptation_variants v WHERE v.invocation_id=n.invocation_id),'commandId',$3::text),actor_id,$2 FROM series_adaptation_invocations n WHERE invocation_id=$1`, r.InvocationID, r.OperationID, c.CommandID); e != nil {
		return e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	at = at.UTC()
	receipt.State = "applied"
	receipt.AppliedAt = &at
	receipt.Result = &result
	receipt.Revision = r.ExpectedRevision + 1
	receipt.Code = "SERIES_STEP_APPLIED"
	receipt.Message = "本版输出位置已建立，尚未制作或采用候选"
	if r.Kind == "speech" {
		receipt.Message = "本版声音修改已保存；尚未调用语音服务或自动采用候选"
		if r.Speech.Kind == "transcribe" {
			receipt.Message = "原句转录已登记；结果由原任务核对，尚未人工校时"
		}
		if r.Speech.Kind == "adopt" {
			receipt.Message = "本句已明确采用所试听的固定声音；字幕时点仍待核对"
		}
		if r.Speech.Kind == "alignment-correct" {
			receipt.Message = "原转录的文字与时间修改已保存；仅明确确认的句段标记为已校时"
		}
	}
	if r.Kind == "candidate-adopt" {
		receipt.Message = "本版已明确采用核对后的原候选；主作品与其他版本保持"
	}
	if r.Kind == "package-publish" {
		receipt.Message = "已固定全部采用版本、原素材、可编辑工程与人工决定；父任务完成状态另行核对"
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_actions SET state='applied',receipt=$2 WHERE operation_id=$1 AND state='received'`, r.OperationID, marshalJSON(receipt)); e != nil {
		return e
	}
	var actual string
	if e = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, c.CommandID).Scan(&actual); e != nil {
		return e
	}
	if actual != Hash(string(canonical)) {
		return seriesStepConflict("原命令与修改回执不一致")
	}
	return nil
}
