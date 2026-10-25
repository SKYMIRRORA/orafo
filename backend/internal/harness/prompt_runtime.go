package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"strings"
	"unicode"
)

func samePromptRunRequest(old Run, in CreateRunRequest) bool {
	if in.PromptSelection == nil {
		return old.FrozenPrompt == nil && promptEqual(old.Prompt, in.Prompt) && in.PromptPreviewID == ""
	}
	return old.FrozenPrompt != nil && old.FrozenPrompt.PreviewID == in.PromptPreviewID && promptEqual(old.FrozenPrompt.Selection, *in.PromptSelection) && len(in.Prompt.Sections) == 0 && len(in.Prompt.Variables) == 0
}
func (s *Service) freezePromptRun(ctx context.Context, run *Run, in CreateRunRequest) error {
	if in.PromptSelection == nil {
		if in.PromptPreviewID != "" {
			return &RuntimeError{"PROMPT_SELECTION_REQUIRED", "预览需要对应明确发布版选择"}
		}
		return nil
	}
	if in.PromptPreviewID == "" || len(in.Prompt.Sections) > 0 || len(in.Prompt.Variables) > 0 || in.SkillRef != "" || in.ImageEdit != nil || in.Speech != nil || in.SpeechSegment != nil || len(in.ReferenceInputs) > 0 {
		return &RuntimeError{"PROMPT_RECIPE_CONFLICT", "正式Prompt使用自己的冻结输入，不混合另一套方法、蒙版、语音或参考载荷"}
	}
	selection := *in.PromptSelection
	if selection.Policy != "fixed" && selection.Policy != "default" {
		return &RuntimeError{"PROMPT_POLICY_INVALID", "明确选择固定发布版或新任务默认"}
	}
	preview, e := s.Repo.PromptPreview(ctx, run.Scope.WorkspaceID, run.Scope.ProjectID, in.PromptPreviewID)
	if e != nil {
		return e
	}
	if !preview.Ready || preview.Scope.WorkspaceID != run.Scope.WorkspaceID || preview.Scope.ProjectID != run.Scope.ProjectID || preview.Scope.BranchID != run.Scope.BranchID || !promptEqual(preview.Scope.ObjectIDs, run.Scope.ObjectIDs) || preview.Goal != in.Goal || preview.Prompt.Modality != in.Modality || preview.Prompt.ID != selection.DefinitionID {
		return &RuntimeError{"PROMPT_PREVIEW_CONFLICT", "运行目标、方案或输入与刚核对的冻结预览不一致"}
	}
	if e = s.checkPromptCapability(preview); e != nil {
		return e
	}
	var revision = selection.Revision
	if selection.Policy == "default" {
		record, e := scanPromptRecord(s.Repo.Pool.QueryRow(ctx, `SELECT `+promptRecordColumns+` FROM runtime_prompt_definitions WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, selection.DefinitionID, run.Scope.WorkspaceID, run.Scope.ProjectID))
		if e != nil {
			return e
		}
		if record.DefaultRevision == nil || selection.ExpectedDefaultRevision == nil || record.MetadataRevision != selection.ExpectedMetadataRevision || *record.DefaultRevision != *selection.ExpectedDefaultRevision {
			return &RuntimeError{"PROMPT_DEFAULT_CONFLICT", "默认来源与核对时不同，请保留输入并重新确认"}
		}
		revision = *record.DefaultRevision
	}
	definition, e := s.Repo.Prompt(ctx, run.Scope.WorkspaceID, run.Scope.ProjectID, selection.DefinitionID, revision)
	if e != nil {
		return e
	}
	if definition.Status != "published" {
		return &RuntimeError{"PROMPT_NOT_PUBLISHED", "运行需要明确已发布版"}
	}
	if preview.Prompt.Version != revision || preview.Prompt.Status != "published" || promptDefinitionHash(definition) != promptDefinitionHash(preview.Prompt) {
		return &RuntimeError{"PROMPT_PREVIEW_CONFLICT", "请针对所选发布版编译完整输入后再创建运行"}
	}
	req, e := promptGatewayRequest(preview.Prompt, preview.Render)
	if e != nil {
		return e
	}
	if req.Size != run.Size || !promptEqual(req.Video, run.Video) {
		return &RuntimeError{"PROMPT_PARAMETER_CONFLICT", "提交参数与编译快照不一致"}
	}
	if len(preview.References) > 0 && (!run.Scope.AllowGeneration || len(run.Scope.ObjectIDs) != 1 || run.Budget.MaxSteps != 1) {
		return &RuntimeError{"CONTROL_UNSUPPORTED", "参考制作需要单目标、一次明确委派"}
	}
	run.Prompt = preview.Prompt
	run.Brief = preview.Brief
	run.FrozenPrompt = &FrozenPrompt{Selection: selection, PreviewID: preview.ID, ResolvedRevision: revision, DefinitionHash: promptDefinitionHash(definition), CapabilityDigest: preview.CapabilityDigest, Render: preview.Render, Sources: preview.Sources, Parameters: preview.Prompt.Parameters}
	run.FrozenPrompt.Render.BasePreviewID = preview.ID
	run.ReferenceInputs = preview.References
	if run.Brief != nil {
		run.ExpectedBriefDigest = ReferenceBriefDigest(*run.Brief)
	}
	if len(preview.References) > 0 {
		run.ReferenceModel, run.ReferenceConfigurationID, e = s.Gateway.ReferenceConfiguration(run.Modality)
		if e != nil {
			return e
		}
		a := Activities{Repo: s.Repo, Authorize: s.projectAccess, LoadAsset: s.loadAsset}
		prepared, e := a.PreparePinnedReferenceInputs(ctx, *run, run.ReferenceInputs, run.ReferenceModel)
		if e != nil {
			return e
		}
		req.Reference = prepared.Input
	}
	if e = s.Repo.checkBrief(ctx, *run); e != nil {
		return e
	}
	return s.Gateway.Validate(req)
}
func (r *Repository) lockFrozenPrompt(ctx context.Context, tx pgx.Tx, run Run, admission bool) error {
	pin := run.FrozenPrompt
	if pin == nil {
		return nil
	}
	var raw []byte
	var status string
	e := tx.QueryRow(ctx, `SELECT status,definition FROM runtime_prompt_revisions WHERE id=$1 AND revision=$2 AND workspace_id=$3 AND project_id=$4 FOR SHARE`, pin.Selection.DefinitionID, pin.ResolvedRevision, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&status, &raw)
	if e != nil {
		return e
	}
	var p PromptDefinition
	if e = json.Unmarshal(raw, &p); e != nil {
		return e
	}
	if status != "published" || promptDefinitionHash(p) != pin.DefinitionHash {
		return &RuntimeError{"PROMPT_VERSION_UNAVAILABLE", "原发布版已撤销或不匹配；不会改用新的默认"}
	}
	if pin.Render.PayloadDeleted {
		return &RuntimeError{"SOURCE_DELETED", "编译材料已删除，不能重建或再次派发旧内容"}
	}
	if e = r.checkBriefTx(ctx, tx, run); e != nil {
		return e
	}
	if admission && pin.Selection.Policy == "default" {
		record, e := scanPromptRecord(tx.QueryRow(ctx, `SELECT `+promptRecordColumns+` FROM runtime_prompt_definitions WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, pin.Selection.DefinitionID, run.Scope.WorkspaceID, run.Scope.ProjectID))
		if e != nil {
			return e
		}
		if record.DefaultRevision == nil || pin.Selection.ExpectedDefaultRevision == nil || record.MetadataRevision != pin.Selection.ExpectedMetadataRevision || *record.DefaultRevision != *pin.Selection.ExpectedDefaultRevision {
			return &RuntimeError{"PROMPT_DEFAULT_CONFLICT", "提交期间默认指针已变化；请重新核对"}
		}
	}
	return r.lockPromptSources(ctx, tx, run.Scope, pin.Sources)
}
func (a *Activities) frozenPromptRender(run Run) (PromptRender, error) {
	pin := run.FrozenPrompt
	if pin == nil {
		return PromptRender{}, &RuntimeError{"PROMPT_PREVIEW_REQUIRED", "未冻结Prompt预览"}
	}
	var current gateway.Capability
	for _, cap := range a.Gateway.Capabilities() {
		if cap.ID == run.Prompt.CapabilityID {
			current = cap
		}
	}
	if capabilityPromptDigest(current) != pin.CapabilityDigest {
		return PromptRender{}, &RuntimeError{"PROMPT_CAPABILITY_CONFLICT", "模型或支持参数已变化；恢复原配置后才可派发新请求"}
	}
	var render PromptRender
	_ = json.Unmarshal(marshal(pin.Render), &render)
	if render.PayloadDeleted {
		return render, &RuntimeError{"SOURCE_DELETED", "冻结预览的材料已删除，不能恢复旧内容"}
	}
	if run.Goal != "" {
		// Steer/material receipts create a new final render while the reviewed preview
		// remains immutable. The original goal is already in that preview.
		if run.PlanRevision > 1 {
			index := len(render.Messages)
			render.Messages = append(render.Messages, gateway.Message{Role: "user", Content: run.Goal})
			render.Sources = append(render.Sources, SourceMap{MessageIndex: index, Source: "run.goal", Revision: run.PlanRevision})
			render.DetailedSources = append(render.DetailedSources, PromptSource{Kind: "text", FieldPath: "/goal", Source: "run.goal", Revision: run.PlanRevision, MessageIndex: index, Start: 0, End: len([]rune(run.Goal))})
		}
	}
	render.BasePreviewID = pin.PreviewID
	return render, nil
}
func promptRunDescription(p FrozenPrompt) string {
	return fmt.Sprintf("%s@%d", p.Selection.DefinitionID, p.ResolvedRevision)
}

// Only the display filename changes. Operation IDs and candidate adoption stay
// independent; a published template's exact revision is the visible source.
func promptCandidateFilename(run Run) string {
	title := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		switch r {
		case '/':
			return '／'
		case '\\':
			return '＼'
		case ':':
			return '：'
		case '*':
			return '＊'
		case '?':
			return '？'
		case '"':
			return '＂'
		case '<':
			return '＜'
		case '>':
			return '＞'
		case '|':
			return '｜'
		}
		return r
	}, strings.TrimSpace(run.Prompt.Title))
	chars := []rune(title)
	if len(chars) > 60 {
		title = string(chars[:60]) + "…"
	}
	if title == "" {
		title = "Prompt"
	}
	return fmt.Sprintf("%s · 发布 v%d · 候选.md", title, run.FrozenPrompt.ResolvedRevision)
}
