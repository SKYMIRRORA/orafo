package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func researchMethodModelFixedConfigTx(ctx context.Context, tx pgx.Tx, scope Scope, id string, configuration string) (string, error) {
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT dependency_lock FROM research_method_invocations WHERE invocation_id=$1`, id).Scan(&raw); e != nil {
		return "", e
	}
	var lock MethodDependencyLock
	if e := json.Unmarshal(raw, &lock); e != nil {
		return "", e
	}
	actual, e := methodLockTx(ctx, tx, scope, lock.ID)
	if e != nil {
		return "", e
	}
	if !reflect.DeepEqual(actual, lock) || lock.Skill.DomainExecution == nil || lock.Skill.DomainExecution.Kind != "research-writing" || lock.Skill.DomainExecution.Validate() != nil {
		return "", invocationError("RESEARCH_METHOD_LOCK_CHANGED", "原资料写作固定方法合同不能核对")
	}
	matched := false
	for _, d := range lock.Dependencies {
		if d.Kind == "capability" && d.ID == "text.generate" && d.ConfigurationID == configuration {
			matched = true
		}
	}
	if !matched {
		return "", invocationError("RESEARCH_METHOD_CONFIGURATION_CHANGED", "实际文字服务与原准入依赖不一致")
	}
	return researchMethodCompilerForPackage(lock.Skill.DomainExecution.Research.PackageSHA256), nil
}
func (s *Service) prepareResearchMethodModelTx(ctx context.Context, tx pgx.Tx, scope Scope, in domain.ResearchMethodModelRequestV1) (Run, ResearchMethodModelPreviewV1, error) {
	var run Run
	var out ResearchMethodModelPreviewV1
	if in.Action.BranchID != scope.BranchID {
		return run, out, invocationError("RESEARCH_MODEL_INVALID", "原方案身份不同")
	}
	record, material, e := data.ResearchMethodModelMaterialTx(s.Repo.researchSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in, "")
	if e != nil {
		return run, out, runtimeDomainError(e)
	}
	if s.Gateway == nil {
		return run, out, invocationError("RESEARCH_METHOD_CONFIGURATION_UNAVAILABLE", "文字服务尚不可核对")
	}
	_, config, e := s.Gateway.DomainMethodConfiguration("text.generate")
	if e != nil {
		return run, out, e
	}
	compiler, e := researchMethodModelFixedConfigTx(ctx, tx, scope, in.Action.InvocationID, config)
	if e != nil {
		return run, out, e
	}
	key := researchModelKey(in)
	item := domain.ResearchMethodDerivedID(in.Action.InvocationID, "item", key)
	var lastRun, lastState string
	generation := 0
	e = tx.QueryRow(ctx, `SELECT run_id,generation,state FROM research_method_generations WHERE invocation_id=$1 AND item_id=$2 ORDER BY generation DESC LIMIT 1`, in.Action.InvocationID, item).Scan(&lastRun, &generation, &lastState)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return run, out, e
	}
	redo := 0
	if generation == 0 {
		if in.ReplacesRunID != "" {
			return run, out, invocationError("RESEARCH_MODEL_CHANGED", "此阶段没有原模型候选可重做")
		}
	} else {
		if in.ReplacesRunID != lastRun || lastState != "succeeded" && lastState != "failed" && lastState != "cancelled" {
			return run, out, invocationError("RESEARCH_MODEL_PENDING", "需要明确原已结束候选；未知结果不能另发请求")
		}
		unresolved, e := invocationUnresolved(ctx, tx, lastRun)
		if e != nil {
			return run, out, e
		}
		if unresolved {
			return run, out, invocationError("RESEARCH_MODEL_PENDING", "原外部结果仍未知，不能重做")
		}
		redo = 1
	}
	want := domain.ResearchMethodBudgetUsageV1{ProviderOperations: 1, ReservedOutputTokens: material.MaxOutputTokens, Redo: redo}
	// Keep one ledger slot for the original result's eventual registration.
	if _, e = domain.ReserveResearchMethodBudgetV1(record.InitialPlan.Input.Budget, record.UsedBudget, 1, material.MaxOutputTokens, 1, redo); e != nil {
		return run, out, runtimeDomainError(e)
	}
	runScope := scope
	runScope.ObjectIDs = []string{}
	runScope.AllowedTools = []string{researchMethodTool}
	runScope.AllowGeneration = false
	run = Run{ID: domain.ResearchMethodDerivedID(in.Action.MessageID, "run", "model"), SessionID: in.SessionID, Scope: runScope, Goal: material.Goal, Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: material.MaxOutputTokens, MaxDurationSeconds: record.InitialPlan.Input.Budget.MaxDurationSeconds}, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.ResearchMethodProfileV1, InvocationID: in.Action.InvocationID, OperationID: domain.ResearchMethodDerivedID(in.Action.MessageID, "operation", "model"), ItemID: item, Generation: generation + 1, SourceDigest: in.Action.SourcesDigest}}
	selection := &ResearchMethodModelSelectionV1{Compiler: compiler, SchemaVersion: 1, Material: material, Plan: record.CurrentPlan, Working: record.Working, ConfigurationID: config, TaskKey: key, ExecutionDigest: filmExecutionDigest(run)}
	selection.Digest = textRevisionHash(selection)
	run.ResearchMethodModel = selection
	if e = validateResearchMethodModelRun(run); e != nil {
		return run, out, e
	}
	if e = run.Budget.Validate(); e != nil {
		return run, out, e
	}
	render, e := compileResearchMethodSelectionPrompt(*selection)
	if e != nil {
		return run, out, e
	}
	out = ResearchMethodModelPreviewV1{SchemaVersion: 1, Kind: "research-model-preview", Scope: invocationIdentity(scope), Request: in, RunID: run.ID, ItemID: item, Generation: generation + 1, OperationID: run.ProductionDomain.OperationID, Selection: *selection, Render: render, Allocation: want}
	out.Digest = textRevisionHash(out)
	return run, out, nil
}
func (s *Service) PreviewResearchMethodModel(ctx context.Context, scope Scope, in domain.ResearchMethodModelRequestV1) (ResearchMethodModelPreviewV1, error) {
	var out ResearchMethodModelPreviewV1
	if e := in.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchAdmissionLock(ctx, tx, scope, in.Action.InvocationID); e != nil {
		return out, e
	}
	_, out, e = s.prepareResearchMethodModelTx(ctx, tx, scope, in)
	return out, e
}
func lockResearchMethodModel(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateResearchMethodModelRun(run); e != nil {
		return e
	}
	d := run.ProductionDomain
	p, e := lockProduction(ctx, tx, d.InvocationID)
	if e != nil {
		return e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原模型父计划范围不一致")
	}
	if e = researchAdmissionLock(ctx, tx, run.Scope, d.InvocationID); e != nil {
		return e
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT frozen FROM research_method_generations WHERE invocation_id=$1 AND operation_id=$2 AND item_id=$3 AND generation=$4 AND run_id=$5 AND source_digest=$6 AND state IN('queued','running')`, d.InvocationID, d.OperationID, d.ItemID, d.Generation, run.ID, d.SourceDigest).Scan(&raw); e != nil {
		return e
	}
	var saved ResearchMethodModelSelectionV1
	if e = json.Unmarshal(raw, &saved); e != nil {
		return e
	}
	if !reflect.DeepEqual(saved, *run.ResearchMethodModel) {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "派发不可替换原模型输入")
	}
	_, material, e := data.ResearchMethodModelMaterialTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, run.Scope.ProjectID, saved.Material.Request, run.ID)
	if e != nil {
		return runtimeDomainError(e)
	}
	if !reflect.DeepEqual(material, saved.Material) {
		return invocationError("RESEARCH_MODEL_CHANGED", "原完整资料、已审论断或正文已变化")
	}
	compiler, e := researchMethodModelFixedConfigTx(ctx, tx, run.Scope, d.InvocationID, saved.ConfigurationID)
	if e != nil {
		return e
	}
	if compiler != saved.Compiler {
		return invocationError("RESEARCH_METHOD_LOCK_CHANGED", "原方法版本与固定编译器不同，未派发")
	}
	return nil
}
func (a *Activities) checkResearchMethodModelConfiguration(run Run) error {
	if e := validateResearchMethodModelRun(run); e != nil {
		return e
	}
	if a.Gateway == nil {
		return invocationError("RESEARCH_METHOD_CONFIGURATION_UNAVAILABLE", "文字服务尚不可核对")
	}
	_, config, e := a.Gateway.DomainMethodConfiguration("text.generate")
	if e != nil {
		return e
	}
	if config != run.ResearchMethodModel.ConfigurationID {
		return invocationError("RESEARCH_METHOD_CONFIGURATION_CHANGED", "实际文字服务与原预览不同")
	}
	return nil
}
func validateResearchMethodModelAttempt(run Run, a Attempt) error {
	// Configuration is an admission-only value in the existing Attempt API;
	// it is deliberately not reconstructed as if it had been stored on replay.
	if run.ResearchMethodModel == nil || a.MethodConfigurationID != run.ResearchMethodModel.ConfigurationID {
		return invocationError("RESEARCH_METHOD_CONFIGURATION_CHANGED", "派发配置与原完整模型预览不同")
	}
	return validateResearchMethodModelRequest(run, a)
}
func validateResearchMethodModelRequest(run Run, a Attempt) error {
	if e := validateResearchMethodModelRun(run); e != nil {
		return e
	}
	render, e := compileResearchMethodSelectionPrompt(*run.ResearchMethodModel)
	if e != nil {
		return e
	}
	tools, e := researchMethodSelectionTools(*run.ResearchMethodModel)
	if e != nil {
		return e
	}
	if a.RunID != run.ID || a.Step != 1 || a.OperationID != run.ID+"-step-0001" || a.Request.OperationID != a.OperationID || a.Request.Modality != "text" || a.Request.Count != 1 || a.Request.MaxOutputTokens != run.Budget.MaxOutputTokens || a.Request.Size != "" || a.Request.Reference != nil || a.Request.Speech != nil || a.Request.ImageEdit != nil || a.Request.Video != nil || !reflect.DeepEqual(a.Render, render) || !reflect.DeepEqual(a.Request.Messages, render.Messages) || string(marshal(a.Request.Tools)) != string(marshal(tools)) {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "实际请求必须与原完整材料、预算和唯一提案工具逐字一致")
	}
	return nil
}
