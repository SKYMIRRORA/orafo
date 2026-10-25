package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/pricelist"
)

func agentMediaError(code, message string) error {
	return invocationError("AGENT_MEDIA_"+code, message)
}

func validateAgentMediaIntent(scope Scope, in AgentMediaPrepareRequestV1) (string, error) {
	op, allowed := creativeteam.MediaOperationFor(in.PersonaID, in.Modality)
	if in.SchemaVersion != 1 || in.Kind != AgentMediaKindV1 || !allowed || !domain.ValidID(in.CommandID) || !domain.ValidID(in.RunID) || !domain.ValidID(in.TargetObjectID) || !domain.ValidID(scope.WorkspaceID) || !domain.ValidID(scope.ActorID) || !domain.ValidID(scope.ProjectID) || !domain.ValidID(scope.BranchID) || in.ProjectID != scope.ProjectID || in.BranchID != scope.BranchID || in.ExpectedRevision < 1 || strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 32000 {
		return "", agentMediaError("INPUT_INVALID", "需要同岗实际工程、分支、对象版本与原制作身份；本次只授权一个明确媒体候选")
	}
	return op, nil
}

func agentMediaSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, in AgentMediaPrepareRequestV1) (AgentMediaSourceV1, error) {
	_, resources, err := dramaTaskSourceResourcesTx(ctx, tx, scope, in.TargetObjectID, in.ExpectedRevision, "professional."+in.PersonaID)
	if err != nil {
		return AgentMediaSourceV1{}, err
	}
	if len(resources) != 1 {
		return AgentMediaSourceV1{}, agentMediaError("SOURCE_INVALID", "实际来源不能核验，未以任务要求替代原件")
	}
	resource := resources[0]
	digest, err := drama.Digest(json.RawMessage(resource.Data))
	if err != nil || digest == "" || digest != resource.Digest {
		return AgentMediaSourceV1{}, agentMediaError("SOURCE_INVALID", "实际来源摘要不可核验")
	}
	return AgentMediaSourceV1{TargetObjectID: in.TargetObjectID, Revision: in.ExpectedRevision, Digest: digest, Data: resource.Data}, nil
}

func (r *Repository) resolveAgentMediaPreparationTx(ctx context.Context, tx pgx.Tx, scope Scope, in AgentMediaPrepareRequestV1) (AgentMediaBindingV1, error) {
	var binding AgentMediaBindingV1
	op, err := validateAgentMediaIntent(scope, in)
	if err != nil {
		return binding, err
	}
	if err := productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return binding, err
	}
	team, err := data.ResolveAgentMediaDefinitionTx(ctx, tx, scope.WorkspaceID, in.PersonaID, op)
	if err != nil {
		return binding, err
	}
	source, err := agentMediaSourceTx(ctx, tx, scope, in)
	if err != nil {
		return binding, err
	}
	return AgentMediaBindingV1{SchemaVersion: 1, Kind: AgentMediaKindV1, PrepareCommandID: in.CommandID, PersonaID: in.PersonaID, OperationID: op, DefinitionRef: *team.DefinitionRef, Definition: *team.Definition, Source: source, SourceDigest: source.Digest}, nil
}

// Resolve supplies the real definition/source before pure provider compilation.
// Save rechecks them under the same shared control/source locks before storing.
func (r *Repository) ResolveAgentMediaPreparation(ctx context.Context, scope Scope, in AgentMediaPrepareRequestV1) (AgentMediaBindingV1, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return AgentMediaBindingV1{}, err
	}
	defer tx.Rollback(ctx)
	binding, err := r.resolveAgentMediaPreparationTx(ctx, tx, scope, in)
	if err != nil {
		return binding, err
	}
	return binding, tx.Commit(ctx)
}

func AgentMediaQuoteDigest(base CreateRunRequest, binding AgentMediaBindingV1) string {
	return dramaHash(struct {
		Kind, PersonaID, OperationID, SourceDigest, ConfigurationID   string
		DefinitionRef                                                 creativeteam.Ref
		References                                                    []FrozenReferenceInput
		ReferenceModel, ReferenceConfigurationID, ExpectedBriefDigest string
		Request                                                       CreateRunRequest
		Quote                                                         pricelist.Quote
	}{AgentMediaKindV1, binding.PersonaID, binding.OperationID, binding.SourceDigest, binding.ModelConfigurationID, binding.DefinitionRef, binding.References, binding.ReferenceModel, binding.ReferenceConfigurationID, binding.ExpectedBriefDigest, base, binding.Quote})
}

func agentMediaInputDigest(scope Scope, in AgentMediaPrepareRequestV1, base CreateRunRequest, binding AgentMediaBindingV1) string {
	binding.InputDigest = ""
	return dramaHash(struct {
		Kind    string
		Scope   SkillInvocationScopeV1
		Intent  AgentMediaPrepareRequestV1
		Request CreateRunRequest
		Binding AgentMediaBindingV1
	}{AgentMediaKindV1, invocationIdentity(scope), in, base, binding})
}

func validateAgentMediaBase(in AgentMediaPrepareRequestV1, base CreateRunRequest, binding AgentMediaBindingV1) error {
	if base.ID != in.RunID || !domain.ValidID(base.SessionID) || base.ProjectID != in.ProjectID || base.BranchID != in.BranchID || base.TargetObjectID != in.TargetObjectID || base.Modality != in.Modality || base.Mode != "delegate" || strings.TrimSpace(base.Goal) == "" || len(base.Goal) > 96000 || base.Size != in.Size || base.ImageProvider != in.ImageProvider || base.ImageCapabilityID != in.ImageCapabilityID || base.ExpectedBriefDigest != in.ExpectedBriefDigest || base.ExpectedReferenceModel != in.ExpectedReferenceModel || !dramaJSONEqual(marshal(base.Speech), marshal(in.Speech)) || !dramaJSONEqual(marshal(base.Video), marshal(in.Video)) || !dramaJSONEqual(marshal(base.ReferenceInputs), marshal(in.ReferenceInputs)) || !dramaJSONEqual(marshal(base.ReferenceAssetIDs), marshal(in.ReferenceAssetIDs)) || base.SkillRef != "" || base.ContextPolicy != nil || base.ImageEdit != nil || base.MethodSelection != nil || base.PromptSelection != nil || base.PromptPreviewID != "" || base.Text != nil || base.NodeConversation != nil || base.CanvasAgent != nil || base.CanvasGeneration != nil || !reflect.DeepEqual(base.Prompt, PromptDefinition{}) {
		return agentMediaError("REQUEST_CONFLICT", "原媒体制作请求被替换或混入其它执行协议")
	}
	if err := base.Budget.Validate(); err != nil {
		return err
	}
	limits := binding.Definition.MediaLimits
	if limits == nil || base.Budget.MaxSteps != 1 || base.Budget.MaxDurationSeconds > limits.MaxDurationSeconds || int64(base.Budget.MaxDurationSeconds)*1000 > binding.Definition.Limits["deadlineMs"] || int64(base.Budget.MaxOutputTokens) > binding.Definition.Limits["outputTokenLimit"] {
		return agentMediaError("LIMIT_CONFLICT", "本次媒体预算超过已启用定义的独立限制")
	}
	switch in.Modality {
	case "image":
		if base.Budget.MaxImages != 1 || limits.MaxImages < 1 || base.Budget.MaxAudio != 0 || base.Budget.MaxVideos != 0 || in.Speech != nil || in.Video != nil {
			return agentMediaError("LIMIT_CONFLICT", "图片仅授权单张原候选，不混用声音或视频参数")
		}
	case "speech":
		if in.Speech == nil || in.Video != nil || strings.TrimSpace(in.Speech.Text) == "" || utf8.RuneCountInString(in.Speech.Text) > limits.MaxSpeechCharacters || base.Budget.MaxAudio != 1 || base.Budget.MaxImages != 0 || base.Budget.MaxVideos != 0 {
			return agentMediaError("LIMIT_CONFLICT", "声音须固定确切原文且只授权一个音频候选")
		}
	case "video":
		if in.Video == nil || in.Speech != nil || in.Video.DurationSeconds < 1 || in.Video.DurationSeconds > limits.MaxVideoSeconds || base.Budget.MaxVideos != 1 || base.Budget.MaxImages != 0 || base.Budget.MaxAudio != 0 {
			return agentMediaError("LIMIT_CONFLICT", "视频须固定实际参数且只授权一个视频候选")
		}
	default:
		return agentMediaError("INPUT_INVALID", "媒体类型未注册")
	}
	return nil
}

func validateAgentMediaPrepared(scope Scope, prepared AgentMediaPreparedV1) error {
	in, binding := prepared.Request, prepared.Binding
	op, err := validateAgentMediaIntent(scope, in)
	if err != nil {
		return err
	}
	if prepared.SchemaVersion != 1 || prepared.Kind != AgentMediaKindV1 || prepared.CommandID != in.CommandID || prepared.RunID != in.RunID || binding.SchemaVersion != 1 || binding.Kind != AgentMediaKindV1 || binding.PrepareCommandID != in.CommandID || binding.PersonaID != in.PersonaID || binding.OperationID != op || binding.Definition.PersonaID != in.PersonaID || binding.DefinitionRef.Kind != creativeteam.DefinitionKind || binding.DefinitionRef.ID != in.PersonaID || !creativeteam.ValidRef(binding.DefinitionRef) || creativeteam.Digest(marshal(binding.Definition)) != binding.DefinitionRef.Digest || binding.Source.TargetObjectID != in.TargetObjectID || binding.Source.Revision != in.ExpectedRevision || binding.Source.Digest != binding.SourceDigest || !domain.ValidSHA256(binding.SourceDigest) || binding.Model == "" || !domain.ValidSHA256(binding.ModelConfigurationID) || binding.Quote.Version != pricelist.Version || binding.Quote.SKU == "" || binding.Quote.Model != binding.Model || binding.Quote.Credits < 1 {
		return agentMediaError("BINDING_INVALID", "原岗位、来源、模型配置或原报价不可核验")
	}
	if err := creativeteam.CheckMediaDefinition(binding.Definition, op); err != nil {
		return err
	}
	sum, err := drama.Digest(json.RawMessage(binding.Source.Data))
	if err != nil || sum != binding.SourceDigest {
		return agentMediaError("SOURCE_INVALID", "原完整来源摘要不可核验")
	}
	if err := validateAgentMediaBase(in, prepared.CreateRunRequest, binding); err != nil {
		return err
	}
	if prepared.QuoteDigest == "" || prepared.QuoteDigest != binding.QuoteDigest || binding.QuoteDigest != AgentMediaQuoteDigest(prepared.CreateRunRequest, binding) || prepared.InputDigest == "" || prepared.InputDigest != binding.InputDigest || binding.InputDigest != agentMediaInputDigest(scope, in, prepared.CreateRunRequest, binding) {
		return agentMediaError("BINDING_INVALID", "原制作请求、报价或准备摘要不匹配")
	}
	return nil
}

func agentMediaIntentHash(scope Scope, in AgentMediaPrepareRequestV1) string {
	return dramaHash(struct {
		Kind  string
		Scope SkillInvocationScopeV1
		Input AgentMediaPrepareRequestV1
	}{AgentMediaKindV1, invocationIdentity(scope), in})
}

func loadAgentMediaPrepared(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, scope Scope, commandID string) (AgentMediaPreparedV1, string, error) {
	var prepared AgentMediaPreparedV1
	var actor, workspace, project, branch, requestHash string
	var request, snapshot []byte
	err := q.QueryRow(ctx, `SELECT actor_id::text,workspace_id::text,project_id::text,branch_id::text,request_hash,request,snapshot FROM drama_agent_prepares WHERE command_id=$1`, commandID).Scan(&actor, &workspace, &project, &branch, &requestHash, &request, &snapshot)
	if err != nil {
		return prepared, "", err
	}
	if actor != scope.ActorID || workspace != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
		return prepared, "", agentMediaError("SCOPE_DENIED", "不能回读其他作者、工作室、工程或分支的原准备")
	}
	var discriminator struct{ Kind string }
	if json.Unmarshal(request, &discriminator) != nil || discriminator.Kind != AgentMediaKindV1 || json.Unmarshal(snapshot, &prepared) != nil || prepared.Kind != AgentMediaKindV1 {
		return prepared, "", agentMediaError("IDEMPOTENCY_CONFLICT", "原准备身份属于其它合同，不能改作媒体请求")
	}
	if err := validateAgentMediaPrepared(scope, prepared); err != nil {
		return prepared, "", err
	}
	if requestHash != agentMediaIntentHash(scope, prepared.Request) || !dramaJSONEqual(request, marshal(prepared.Request)) {
		return prepared, "", agentMediaError("BINDING_INVALID", "原准备意图不能核验")
	}
	prepared.CreateRunRequest.AgentMedia = &prepared.Binding
	return prepared, requestHash, nil
}

func (r *Repository) AgentMediaPrepared(ctx context.Context, scope Scope, commandID string) (AgentMediaPreparedV1, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return AgentMediaPreparedV1{}, err
	}
	defer tx.Rollback(ctx)
	if err := productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return AgentMediaPreparedV1{}, err
	}
	prepared, _, err := loadAgentMediaPrepared(ctx, tx, scope, commandID)
	if err != nil {
		return prepared, err
	}
	return prepared, tx.Commit(ctx)
}

func (r *Repository) SaveAgentMediaPrepare(ctx context.Context, scope Scope, in AgentMediaPrepareRequestV1, base CreateRunRequest, binding AgentMediaBindingV1) (AgentMediaPreparedV1, error) {
	var out AgentMediaPreparedV1
	if _, err := validateAgentMediaIntent(scope, in); err != nil {
		return out, err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err := productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return out, err
	}
	// Lock absent identities too, so concurrent equal requests have one snapshot.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('agent-media-prepare:'||$1,0))`, in.CommandID); err != nil {
		return out, err
	}
	old, hash, err := loadAgentMediaPrepared(ctx, tx, scope, in.CommandID)
	if err == nil {
		if hash != agentMediaIntentHash(scope, in) {
			return out, agentMediaError("IDEMPOTENCY_CONFLICT", "同一准备身份不能更换制作意图")
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	current, err := r.resolveAgentMediaPreparationTx(ctx, tx, scope, in)
	if err != nil {
		return out, err
	}
	if current.DefinitionRef != binding.DefinitionRef || current.SourceDigest != binding.SourceDigest || !dramaJSONEqual(marshal(current.Definition), marshal(binding.Definition)) || !dramaJSONEqual(marshal(current.Source), marshal(binding.Source)) {
		return out, agentMediaError("PREPARE_CONFLICT", "编译期间实际来源或已启用定义已变化，请核对原准备，不替换冻结版本")
	}
	base.AgentMedia = nil
	binding.QuoteDigest = AgentMediaQuoteDigest(base, binding)
	binding.InputDigest = agentMediaInputDigest(scope, in, base, binding)
	out = AgentMediaPreparedV1{SchemaVersion: 1, Kind: AgentMediaKindV1, CommandID: in.CommandID, RunID: in.RunID, Request: in, CreateRunRequest: base, Binding: binding, InputDigest: binding.InputDigest, QuoteDigest: binding.QuoteDigest, RecordedAt: time.Now().UTC()}
	if err := validateAgentMediaPrepared(scope, out); err != nil {
		return AgentMediaPreparedV1{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO drama_agent_prepares(command_id,actor_id,workspace_id,project_id,branch_id,request_hash,request,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.CommandID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, agentMediaIntentHash(scope, in), marshal(in), marshal(out)); err != nil {
		return AgentMediaPreparedV1{}, err
	}
	out.CreateRunRequest.AgentMedia = &out.Binding
	return out, tx.Commit(ctx)
}

func agentMediaRunMatches(run Run, prepared AgentMediaPreparedV1) bool {
	b := prepared.CreateRunRequest
	return run.ID == b.ID && run.SessionID == b.SessionID && run.Scope.ProjectID == b.ProjectID && run.Scope.BranchID == b.BranchID && reflect.DeepEqual(run.Scope.ObjectIDs, []string{b.TargetObjectID}) && run.Scope.AllowGeneration && len(run.Scope.AllowedTools) == 0 && run.Modality == b.Modality && run.Mode == "delegate" && run.Goal == b.Goal && run.Size == b.Size && reflect.DeepEqual(run.Budget, b.Budget) && dramaJSONEqual(marshal(run.Speech), marshal(b.Speech)) && dramaJSONEqual(marshal(run.Video), marshal(b.Video)) && run.ImageProvider == b.ImageProvider && run.ImageCapabilityID == string(b.ImageCapabilityID) && dramaJSONEqual(marshal(run.ReferenceAssetIDs), marshal(b.ReferenceAssetIDs)) && run.ExpectedBriefDigest == b.ExpectedBriefDigest && run.SkillRef == "" && run.ContextPolicy == nil && run.ProductionDomain == nil && run.CanvasAgent == nil && run.PersonalAgent == nil && run.Method == nil && run.FrozenPrompt == nil && run.ImageEdit == nil && run.Text == nil && reflect.DeepEqual(run.Prompt, PromptDefinition{})
}

func (r *Repository) checkAgentMediaRunTx(ctx context.Context, tx pgx.Tx, run Run, admission bool) error {
	if run.AgentMedia == nil {
		return nil
	}
	if err := productionAuthority(ctx, tx, run.Scope, run.Scope.ActorID, true); err != nil {
		return err
	}
	prepared, _, err := loadAgentMediaPrepared(ctx, tx, run.Scope, run.AgentMedia.PrepareCommandID)
	if err != nil {
		return err
	}
	if !agentMediaRunMatches(run, prepared) || !dramaJSONEqual(marshal(run.AgentMedia), marshal(prepared.Binding)) {
		return agentMediaError("BINDING_INVALID", "原媒体Run与原准备请求不匹配，不能换任务或伪造岗位配置")
	}
	b := prepared.Binding
	if !reflect.DeepEqual(run.ReferenceInputs, b.References) || run.ReferenceModel != b.ReferenceModel || run.ReferenceConfigurationID != b.ReferenceConfigurationID || run.ExpectedBriefDigest != b.ExpectedBriefDigest {
		return agentMediaError("REFERENCE_CHANGED", "实际引用、首帧、模型或简报身份与原准备不匹配")
	}
	team := creativeteam.RuntimeBinding{DefinitionRef: &b.DefinitionRef, Definition: &b.Definition, MemberName: b.Definition.DisplayName}
	if admission {
		err = data.VerifyAgentMediaDefinitionTx(ctx, tx, run.Scope.WorkspaceID, b.PersonaID, b.OperationID, team)
	} else {
		err = data.CheckCreativeTeamRuntimeEnabledTx(ctx, tx, run.Scope.WorkspaceID, b.PersonaID, team)
	}
	if err != nil {
		return err
	}
	currentSource, err := agentMediaSourceTx(ctx, tx, run.Scope, prepared.Request)
	if err != nil {
		return err
	}
	if currentSource.Digest != b.SourceDigest {
		return agentMediaError("SOURCE_CHANGED", "固定来源已变化，原候选与费用回执保持，不发送或替换原任务")
	}
	if len(run.ReferenceInputs) > 0 {
		// Frozen identity alone is insufficient: selected/current Takes,
		// reference bindings and required Brief facts can change during Meter.
		// Original unknown/settled/ticket retrieval never enters a new-send gate.
		if err := r.lockReferenceAdmission(ctx, tx, run); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) lockAgentMediaAdmission(ctx context.Context, tx pgx.Tx, run Run) error {
	return r.checkAgentMediaRunTx(ctx, tx, run, true)
}

func (r *Repository) lockAgentMediaAttempt(ctx context.Context, tx pgx.Tx, run Run, attempt Attempt) error {
	if run.AgentMedia == nil {
		return nil
	}
	if attempt.MethodConfigurationID != run.AgentMedia.ModelConfigurationID || attempt.Step != 1 || attempt.Request.Modality != run.Modality || attempt.Request.Count != 1 || attempt.Request.Size != run.Size || len(attempt.Request.Tools) != 0 || attempt.Request.ImageEdit != nil || attempt.Request.Text != nil || !dramaJSONEqual(marshal(attempt.Request.Speech), marshal(run.Speech)) || !dramaJSONEqual(marshal(attempt.Request.Video), marshal(run.Video)) {
		return agentMediaError("BINDING_INVALID", "实际媒体派发与原冻结制作请求不符")
	}
	return r.checkAgentMediaRunTx(ctx, tx, run, false)
}

func (r *Repository) CheckAgentMediaRun(ctx context.Context, run Run) error {
	if run.AgentMedia == nil {
		return nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := r.checkAgentMediaRunTx(ctx, tx, run, false); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
