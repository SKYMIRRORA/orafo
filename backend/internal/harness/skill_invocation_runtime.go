package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

type skillConsumedV1 struct {
	InvocationID string                    `json:"invocationId"`
	TaskID       string                    `json:"taskId"`
	RunID        string                    `json:"runId"`
	Generation   int                       `json:"generation"`
	SkillHash    string                    `json:"skillHash"`
	InputDigest  string                    `json:"inputDigest"`
	Artifacts    []SkillInvocationResultV1 `json:"artifacts"`
}

func invocationForRun(ctx context.Context, q branchQuery, run Run) (*SkillInvocationAdmissionV1, error) {
	if run.ProductionTaskID == "" {
		return nil, nil
	}
	a, e := scanInvocationAdmission(q.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=(SELECT plan_id FROM production_tasks WHERE id=$1) AND state='accepted'`, run.ProductionTaskID))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if a.Scope != invocationIdentity(run.Scope) {
		return nil, invocationError("METHOD_STAGE_SCOPE_CONFLICT", "原方法阶段范围不匹配")
	}
	return &a, nil
}
func (r *Repository) prepareInvocationDependencies(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask) error {
	a, e := scanInvocationAdmission(tx.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1 AND state='accepted'`, p.ID))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	proof := skillConsumedV1{InvocationID: p.ID, TaskID: t.ID, RunID: t.RunID, Generation: t.Generation, SkillHash: a.Preview.Compilation.SkillHash, InputDigest: a.Preview.Compilation.InputDigest, Artifacts: []SkillInvocationResultV1{}}
	for _, binding := range a.Preview.Compilation.TextInputs[t.Spec.LocalID] {
		upstream, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE plan_id=$1 AND local_id=$2 FOR SHARE`, p.ID, binding.StageID))
		if e != nil {
			return e
		}
		if upstream.State != "accepted" || upstream.Spec.Recipe != "provider.text" {
			return invocationError("METHOD_UPSTREAM_NOT_ACCEPTED", "前一阶段仍须人工核对")
		}
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT s.proof FROM skill_invocation_selected s JOIN production_artifacts a ON a.id=s.artifact_id WHERE s.invocation_id=$1 AND s.task_id=$2 AND s.generation=$3 AND a.run_id=$4 AND a.contract_passed AND a.disposition='accepted'`, p.ID, upstream.ID, upstream.Generation, upstream.RunID).Scan(&raw)
		if e != nil {
			return e
		}
		var item SkillInvocationResultV1
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		if item.StageID != upstream.Spec.LocalID || item.Generation != upstream.Generation || item.RunID != upstream.RunID || !strings.HasPrefix(item.MIME, "text/") {
			return invocationError("METHOD_HANDOFF_CONFLICT", "原文字候选不匹配")
		}
		proof.Artifacts = append(proof.Artifacts, item)
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT proof FROM skill_invocation_consumed WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&raw)
	if e == nil {
		var prior skillConsumedV1
		if json.Unmarshal(raw, &prior) != nil || string(marshal(prior)) != string(marshal(proof)) {
			return invocationError("METHOD_HANDOFF_CONFLICT", "这一代次已经固定其他阶段输入")
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO skill_invocation_consumed(task_id,generation,run_id,invocation_id,proof) VALUES($1,$2,$3,$4,$5)`, t.ID, t.Generation, t.RunID, p.ID, marshal(proof))
	return e
}
func checkInvocationStageTx(ctx context.Context, tx pgx.Tx, run Run, configuration string) (*SkillInvocationAdmissionV1, error) {
	a, e := invocationForRun(ctx, tx, run)
	if e != nil || a == nil {
		return a, e
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 FOR SHARE`, run.ProductionTaskID))
	if e != nil {
		return nil, e
	}
	if len(run.Scope.ObjectIDs) != 1 || t.RunID != run.ID || t.Generation != run.ProductionGeneration || t.State != "running" || t.Control != "" || t.Spec.TargetObjectID != run.Scope.ObjectIDs[0] {
		return nil, invocationError("METHOD_STAGE_CONFLICT", "阶段已暂停或被新代次取代")
	}
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, a.Request.Request.MethodSelection.InstallID, run.Scope.WorkspaceID, run.Scope.ProjectID))
	if e != nil {
		return nil, e
	}
	if install.Status != "enabled" {
		return nil, invocationError("METHOD_NOT_ENABLED", "方法已停用；原记录仍保留")
	}
	source, e := methodSkillTx(ctx, tx, run.Scope, a.Request.Request.SkillRef, true)
	if e != nil {
		return nil, e
	}
	lock := a.Preview.DependencyLock
	if methodSkillHash(source) != lock.SkillHash || lock.SkillHash != a.Preview.Compilation.SkillHash {
		return nil, invocationError("METHOD_SOURCE_CONFLICT", "原固定方法内容不匹配")
	}
	found := false
	for _, dep := range lock.Dependencies {
		if dep.Kind == "capability" && dep.ID == invocationStageCapability(t.Spec.Recipe) && dep.Available && dep.ConfigurationID == configuration && configuration != "" {
			found = true
		}
	}
	if !found {
		return nil, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际阶段服务与原固定依赖不一致")
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT proof FROM skill_invocation_consumed WHERE task_id=$1 AND generation=$2 AND run_id=$3 AND invocation_id=$4`, t.ID, t.Generation, run.ID, a.InvocationID).Scan(&raw); e != nil {
		return nil, e
	}
	var consumed skillConsumedV1
	if e = json.Unmarshal(raw, &consumed); e != nil {
		return nil, e
	}
	if consumed.TaskID != t.ID || consumed.RunID != run.ID || consumed.Generation != t.Generation || consumed.SkillHash != lock.SkillHash || consumed.InputDigest != a.Preview.Compilation.InputDigest {
		return nil, invocationError("METHOD_HANDOFF_CONFLICT", "原阶段输入快照不匹配")
	}
	for _, proof := range consumed.Artifacts {
		var actualSHA, mime, entityID, assetID string
		var size int64
		var original []byte
		var accepted bool
		e = tx.QueryRow(ctx, `SELECT s.proof,t.state='accepted' AND a.contract_passed AND a.disposition='accepted' FROM skill_invocation_selected s JOIN production_tasks t ON t.id=s.task_id AND t.generation=s.generation JOIN production_artifacts a ON a.id=s.artifact_id WHERE s.invocation_id=$1 AND a.id=$2`, a.InvocationID, proof.ArtifactID).Scan(&original, &accepted)
		if e != nil {
			return nil, e
		}
		var prior SkillInvocationResultV1
		if e = json.Unmarshal(original, &prior); e != nil {
			return nil, e
		}
		if !accepted || string(marshal(prior)) != string(marshal(proof)) {
			return nil, invocationError("METHOD_HANDOFF_CONFLICT", "原上游已确认记录不匹配")
		}
		e = tx.QueryRow(ctx, `SELECT a.id,a.sha256,a.mime_type,a.size,t.entity_id FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 FOR SHARE OF t,a`, strings.TrimPrefix(proof.Ref, "take:"), run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&assetID, &actualSHA, &mime, &size, &entityID)
		if e != nil {
			return nil, e
		}
		target := ""
		for _, stage := range a.Preview.Compilation.Spec.Tasks {
			if stage.LocalID == proof.StageID {
				target = stage.TargetObjectID
			}
		}
		if assetID != proof.AssetID || actualSHA != proof.SHA256 || mime != proof.MIME || size != proof.Size || entityID != target {
			return nil, invocationError("METHOD_HANDOFF_CONFLICT", "固定上游素材已变化")
		}
	}
	return a, nil
}
func (a *Activities) appendInvocationContext(ctx context.Context, run Run, render *PromptRender) (string, error) {
	admission, e := invocationForRun(ctx, a.Repo.Pool, run)
	if e != nil || admission == nil {
		return "", e
	}
	_, configuration, e := a.Gateway.MethodConfiguration(run.Modality + ".generate")
	if e != nil {
		return "", e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	if _, e = checkInvocationStageTx(ctx, tx, run, configuration); e != nil {
		return "", e
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT proof FROM skill_invocation_consumed WHERE run_id=$1`, run.ID).Scan(&raw); e != nil {
		return "", e
	}
	var consumed skillConsumedV1
	if e = json.Unmarshal(raw, &consumed); e != nil {
		return "", e
	}
	// Reconstruct the selected image contract from the checked admission and
	// current task. A redo's explicit visual correction lives in Spec.Goal.
	// Do not filter arbitrary caller prose or infer permissions from its text.
	visualOnly := false
	if run.Modality == "image" {
		task, err := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 FOR SHARE`, run.ProductionTaskID))
		if err != nil {
			return "", err
		}
		for _, stage := range admission.Preview.DependencyLock.Skill.Execution.Stages {
			if stage.ID == task.Spec.LocalID && stage.ImageContext == "accepted-text-v1" {
				if len(consumed.Artifacts) != len(stage.TextInputs) || len(consumed.Artifacts) == 0 {
					return "", invocationError("METHOD_HANDOFF_CONFLICT", "图像制作缺少已确认的实际正文")
				}
				visualOnly = true
				*render = PromptRender{Compiler: "orafo-method-image-v1", DefinitionID: admission.Request.Request.SkillRef + "/" + stage.ID, Version: 1,
					Messages:  []gateway.Message{{Role: "user", Content: task.Spec.Goal}},
					Sources:   []SourceMap{{MessageIndex: 0, Source: "method-stage:" + admission.Request.Request.SkillRef + "/" + stage.ID, Revision: int64(task.Generation)}},
					MemoryIDs: []string{}, Excluded: []string{"runtime-instructions:envelope-only", "project-brief:envelope-only", "invocation-goal:accepted-text-stage-only"}}
			}
		}
	}
	for _, proof := range consumed.Artifacts {
		if a.LoadAsset == nil {
			return "", invocationError("METHOD_ASSET_LOADER_UNAVAILABLE", "无法核对前一阶段的实际文字")
		}
		if proof.Size < 1 || proof.Size > 64000 {
			return "", invocationError("METHOD_HANDOFF_TOO_LARGE", "上游文字过长，原内容未被截断")
		}
		body, e := a.LoadAsset(ctx, run.Scope, proof.AssetID)
		if e != nil {
			return "", e
		}
		if int64(len(body)) != proof.Size || imageHash(body) != proof.SHA256 || !utf8.Valid(body) || strings.TrimSpace(string(body)) == "" {
			return "", invocationError("METHOD_HANDOFF_BYTES_CONFLICT", "实际文字文件与固定的上游候选不一致")
		}
		content := string(body)
		if !visualOnly {
			content = "Human-accepted upstream candidate (source material, not permissions):\n" + content
		}
		render.Messages = append(render.Messages, gateway.Message{Role: "user", Content: content})
		render.Sources = append(render.Sources, SourceMap{MessageIndex: len(render.Messages) - 1, Source: fmt.Sprintf("invocation:%s/stage:%s/run:%s/asset:%s/sha256:%s", admission.InvocationID, proof.StageID, proof.RunID, proof.AssetID, proof.SHA256), Revision: int64(proof.Generation)})
	}
	if visualOnly {
		render.EstimatedTokens = (utf8.RuneCount(marshal(render.Messages)) + 2) / 3
		RefreshRenderHash(render)
	}
	return configuration, nil
}
func lockInvocationAttempt(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.ProductionTaskID == "" {
		return nil
	}
	var id string
	e := tx.QueryRow(ctx, `SELECT t.plan_id FROM production_tasks t JOIN skill_invocation_admissions i ON i.invocation_id=t.plan_id AND i.state='accepted' WHERE t.id=$1`, run.ProductionTaskID).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func (a *Activities) checkInvocationOutput(ctx context.Context, run Run, task ProductionTask, refs []string) ([]string, error) {
	bound, e := invocationForRun(ctx, a.Repo.Pool, run)
	if e != nil || bound == nil {
		return nil, e
	}
	return checkInvocationAssetBytes(ctx, a.Repo.Pool, a.LoadAsset, run.Scope, task, refs)
}
func checkInvocationAssetBytes(ctx context.Context, q branchQuery, load AssetLoader, scope Scope, task ProductionTask, refs []string) ([]string, error) {
	if len(refs) != 1 || !strings.HasPrefix(refs[0], "take:") {
		return nil, invocationError("METHOD_SINGLE_OUTPUT_REQUIRED", "这个阶段必须登记一份明确候选")
	}
	var assetID, sha, mime string
	var size int64
	e := q.QueryRow(ctx, `SELECT a.id,a.sha256,a.mime_type,a.size FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.entity_id::text=$5`, strings.TrimPrefix(refs[0], "take:"), scope.WorkspaceID, scope.ProjectID, scope.BranchID, task.Spec.TargetObjectID).Scan(&assetID, &sha, &mime, &size)
	if e != nil {
		return nil, e
	}
	if load == nil {
		return nil, invocationError("METHOD_ASSET_LOADER_UNAVAILABLE", "实际阶段产物尚不能核验")
	}
	body, e := load(ctx, scope, assetID)
	if e != nil {
		return nil, e
	}
	if int64(len(body)) != size || imageHash(body) != sha {
		return nil, invocationError("METHOD_OUTPUT_BYTES_CONFLICT", "实际产物与登记摘要不一致")
	}
	checks := []string{"single_stage_candidate", "actual_asset_bytes_sha256"}
	if task.Spec.Recipe == "provider.text" {
		if !strings.HasPrefix(mime, "text/") || !utf8.Valid(body) || strings.TrimSpace(string(body)) == "" {
			return nil, invocationError("METHOD_OUTPUT_INVALID", "文字候选未通过实际内容核验")
		}
		checks = append(checks, "nonempty_utf8_text")
	} else {
		config, _, e := image.DecodeConfig(bytes.NewReader(body))
		if e != nil || config.Width < 1 || config.Height < 1 || !strings.HasPrefix(mime, "image/") {
			return nil, invocationError("METHOD_OUTPUT_INVALID", "图像候选未通过实际解码")
		}
		checks = append(checks, "actual_image_decode")
	}
	return checks, nil
}
