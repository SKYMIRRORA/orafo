package harness

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"strings"
	"unicode/utf8"
)

func (r *Repository) admitExperimentAttempt(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if run.Experiment == nil {
		return nil
	}
	var stopped bool
	var tokenLimit int
	var payload []byte
	e := tx.QueryRow(ctx, `SELECT e.stopped,e.output_token_limit,e.payload FROM runtime_prompt_experiments e JOIN runtime_prompt_experiment_samples s ON s.experiment_id=e.id WHERE e.id=$1 AND s.id=$2 AND s.run_id=$3 AND e.workspace_id=$4 AND e.project_id=$5 FOR SHARE OF e`, run.Experiment.ExperimentID, run.Experiment.SampleID, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&stopped, &tokenLimit, &payload)
	if e != nil {
		return e
	}
	if stopped {
		return &RuntimeError{"CONTROL_PENDING", "本轮已停止尚未派发样本，原结果与回执保留"}
	}
	if run.Modality != "text" || run.Budget.MaxSteps != 1 || a.Step != 1 || a.Request.Modality != "text" || a.Request.Count != 1 || a.Request.MaxOutputTokens != run.Budget.MaxOutputTokens || len(a.Request.Tools) != 0 || len(run.Scope.ObjectIDs) != 0 || run.FrozenPrompt == nil || run.FrozenPrompt.Selection.Policy != "fixed" || run.Budget.MaxOutputTokens > tokenLimit {
		return &RuntimeError{"EXPERIMENT_BUDGET_CONFLICT", "实验仅允许已冻结的单步文字样本和授权输出预算"}
	}
	return nil
}

// The first experiment adapter accepts bounded UTF-8 text only. Bytes live in a
// restricted experiment table, never the ordinary Asset/Take/document sink.
func (r *Repository) SaveExperimentArtifact(ctx context.Context, run Run, operation string, file gateway.Artifact) (string, error) {
	if run.Experiment == nil {
		return "", &RuntimeError{"EXPERIMENT_SCOPE_REQUIRED", "实验结果缺少服务端冻结的归属"}
	}
	if (file.MIME != "text/plain" && file.MIME != "text/markdown") || len(file.Data) < 1 || len(file.Data) > 2<<20 || !utf8.Valid(file.Data) {
		return "", &RuntimeError{"EXPERIMENT_OUTPUT_UNSUPPORTED", "当前实验仅接收2MiB以内的UTF-8文字候选"}
	}
	if !strings.HasPrefix(operation, run.ID+"-step-0001-output-") {
		return "", &RuntimeError{"EXPERIMENT_OPERATION_CONFLICT", "结果操作不属于固定样本的唯一制作步骤"}
	}
	id := experimentID(run.Experiment.SampleID, "result:"+operation)
	sum := imageHash(file.Data)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	if e = promptWriteAuthority(ctx, tx, run.Scope); e != nil {
		return "", e
	}
	var found string
	e = tx.QueryRow(ctx, `SELECT s.id FROM runtime_prompt_experiment_samples s JOIN runtime_prompt_experiments e ON e.id=s.experiment_id WHERE s.id=$1 AND s.run_id=$2 AND e.id=$3 AND e.workspace_id=$4 AND e.project_id=$5 FOR SHARE OF e`, run.Experiment.SampleID, run.ID, run.Experiment.ExperimentID, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&found)
	if e != nil {
		return "", e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "experiment-result:"+operation); e != nil {
		return "", e
	}
	var oldHash, oldMIME string
	var deleted bool
	e = tx.QueryRow(ctx, `SELECT sha256,mime_type,deleted FROM runtime_prompt_experiment_results WHERE operation_id=$1`, operation).Scan(&oldHash, &oldMIME, &deleted)
	if e == nil {
		if oldHash != sum || oldMIME != file.MIME || deleted {
			return "", &RuntimeError{"EXPERIMENT_OUTPUT_CONFLICT", "原结果已存在或已清除，不覆盖也不重新生成"}
		}
		return "experiment:" + id, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return "", e
	}
	var purged bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE operation_id=$1)`, run.ID+"-step-0001").Scan(&purged); e != nil {
		return "", e
	}
	if purged {
		return "", &RuntimeError{"SOURCE_DELETED", "原输入已清除，不能恢复实验结果"}
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_results(id,sample_id,operation_id,mime_type,name,sha256,size_bytes,content) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, run.Experiment.SampleID, operation, file.MIME, "实验文字候选.md", sum, len(file.Data), file.Data)
	if e != nil {
		return "", e
	}
	if e = experimentAudit(ctx, tx, run.Experiment.ExperimentID, run.Scope.ActorID, "result.registered", map[string]any{"sampleId": run.Experiment.SampleID, "resultId": id, "sha256": sum, "sizeBytes": len(file.Data)}); e != nil {
		return "", e
	}
	return "experiment:" + id, tx.Commit(ctx)
}

func (r *Repository) experimentResult(ctx context.Context, scope Scope, experimentID, resultID string) (ExperimentResult, error) {
	var out ExperimentResult
	e := r.Pool.QueryRow(ctx, `SELECT o.id,o.sample_id,o.name,o.mime_type,o.sha256,o.size_bytes,o.content,o.deleted FROM runtime_prompt_experiment_results o JOIN runtime_prompt_experiment_samples s ON s.id=o.sample_id JOIN runtime_prompt_experiments e ON e.id=s.experiment_id WHERE o.id=$1 AND e.id=$2 AND e.workspace_id=$3 AND e.project_id=$4`, resultID, experimentID, scope.WorkspaceID, scope.ProjectID).Scan(&out.ID, &out.SampleID, &out.Name, &out.MIME, &out.SHA256, &out.SizeBytes, &out.Content, &out.Deleted)
	if e == nil && out.Deleted {
		return out, &RuntimeError{"EXPERIMENT_RESULT_DELETED", "此实验原件已清除，身份与审计仍保留"}
	}
	return out, e
}
