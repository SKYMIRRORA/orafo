package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"strings"
	"unicode/utf8"
)

func (r *Repository) resolvePromptBindings(ctx context.Context, scope Scope, p PromptDefinition) (map[string]Binding, []PromptInputPin, []ReferenceInputSelection, []PromptDiagnostic) {
	resolved := map[string]Binding{}
	pins := []PromptInputPin{}
	refs := []ReferenceInputSelection{}
	issues := []PromptDiagnostic{}
	p = normalizedPrompt(p)
	for _, v := range p.Variables {
		b, exists := p.Bindings[v.Name]
		if !exists {
			continue
		}
		if v.Type != "object-ref" && v.Type != "time-range" && v.Type != "asset-ref" {
			continue
		}
		path := "/bindings/" + escapePointer(v.Name)
		m, ok := b.Value.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["id"].(string)
		revision, valid := m["revision"].(float64)
		if !promptIdentityValid(id) || !valid || revision < 1 {
			continue
		}
		if v.Type == "asset-ref" {
			refs = append(refs, ReferenceInputSelection{BindingID: id, ExpectedRevision: int64(revision)})
			continue
		}
		if v.Type == "object-ref" {
			field, _ := m["field"].(string)
			if field != "title" && field != "content" && field != "properties" {
				issues = append(issues, promptIssue("SOURCE_FIELD_UNSUPPORTED", "只支持明确的标题、正文或完整创作参数字段", path, v.Name))
				continue
			}
			var rev int64
			var title, content string
			var properties []byte
			e := r.Pool.QueryRow(ctx, `SELECT revision,title,content,properties FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&rev, &title, &content, &properties)
			if e != nil {
				issues = append(issues, promptIssue("SOURCE_UNAVAILABLE", "来源不在当前可访问方案", path, v.Name))
				continue
			}
			if rev != int64(revision) {
				issues = append(issues, promptIssue("SOURCE_VERSION_UNAVAILABLE", "此对象字段修订已改变；无法用最新值冒充旧值", path, v.Name))
				continue
			}
			var value any = title
			if field == "content" {
				value = content
			}
			if field == "properties" {
				if e = json.Unmarshal(properties, &value); e != nil {
					issues = append(issues, promptIssue("SOURCE_INVALID", "来源结构无法解析", path, v.Name))
					continue
				}
			}
			resolved[v.Name] = Binding{Value: value, Source: "domain:entity:" + id + ":" + field, Revision: rev, Locked: true}
			pins = append(pins, PromptInputPin{Kind: "entity", ID: id, Revision: rev, Field: field, ValueHash: imageHash(marshal(value)), Variable: v.Name})
		} else {
			var rev, duration int64
			var asset, sha string
			e := r.Pool.QueryRow(ctx, `SELECT t.revision,a.id,a.sha256,a.duration_ms FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id::text=$2 AND t.project_id::text=$3 AND t.branch_id::text=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&rev, &asset, &sha, &duration)
			end, _ := m["end"].(float64)
			if e != nil || rev != int64(revision) || duration <= 0 || end > float64(duration)/1000 {
				issues = append(issues, promptIssue("SOURCE_RANGE_CONFLICT", "Take版本或时间范围不可用；仅使用实际有时长的源", path, v.Name))
				continue
			}
			resolved[v.Name] = Binding{Value: map[string]any{"takeId": id, "assetId": asset, "start": m["start"], "end": m["end"], "unit": "seconds", "adaptation": "data_only_no_media_crop"}, Source: "domain:take:" + id, Revision: rev, Locked: true}
			pins = append(pins, PromptInputPin{Kind: "take", ID: id, Revision: rev, AssetID: asset, SHA256: sha, Variable: v.Name})
		}
	}
	return resolved, pins, refs, issues
}

// Callers hold the aggregate project lock before this check. Domain mutations
// take that same aggregate lock, so a parsed snapshot cannot race admission.
func (r *Repository) lockPromptSources(ctx context.Context, tx pgx.Tx, scope Scope, pins []PromptInputPin) error {
	if e := validateBranch(ctx, tx, scope, true); e != nil {
		return e
	}
	for _, pin := range pins {
		if pin.Kind == "entity" {
			var rev int64
			var title, content string
			var properties []byte
			e := tx.QueryRow(ctx, `SELECT revision,title,content,properties FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, pin.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&rev, &title, &content, &properties)
			var value any = title
			if pin.Field == "content" {
				value = content
			}
			if pin.Field == "properties" {
				_ = json.Unmarshal(properties, &value)
			}
			if e != nil || rev != pin.Revision || imageHash(marshal(value)) != pin.ValueHash {
				return &RuntimeError{"PROMPT_SOURCE_CONFLICT", "对象来源已变化；保留输入并重新核对编译"}
			}
		} else if pin.Kind == "take" {
			var rev int64
			var asset, sha string
			e := tx.QueryRow(ctx, `SELECT t.revision,a.id,a.sha256 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id::text=$1 AND t.workspace_id::text=$2 AND t.project_id::text=$3 AND t.branch_id::text=$4 FOR SHARE OF t,a`, pin.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&rev, &asset, &sha)
			if e != nil || rev != pin.Revision || asset != pin.AssetID || sha != pin.SHA256 {
				return &RuntimeError{"PROMPT_SOURCE_CONFLICT", "Take原件或版本已变化；不会自动换成新来源"}
			}
		} else {
			return &RuntimeError{"PROMPT_SOURCE_INVALID", "未知来源类型"}
		}
	}
	return nil
}
func (s *Service) promptCapability(p PromptDefinition) (gateway.Capability, error) {
	for _, c := range s.Gateway.Capabilities() {
		if c.ID == p.CapabilityID && c.Modality == p.Modality {
			if c.ID == "text.generate" || c.ID == "image.generate" || c.ID == "image.reference" || c.ID == "video.generate" || c.ID == "video.first_frame" {
				return c, nil
			}
		}
	}
	return gateway.Capability{}, &RuntimeError{"CAPABILITY_UNSUPPORTED", "选择当前适配器支持的文字、图片或视频能力"}
}
func capabilityPromptDigest(c gateway.Capability) string {
	c.Verification = ""
	return imageHash(marshal(c))
}
func promptGatewayRequest(p PromptDefinition, render PromptRender) (gateway.Request, error) {
	req := gateway.Request{Modality: p.Modality, Messages: render.Messages, Count: 1, MaxOutputTokens: 4096}
	allowed := map[string]bool{}
	if p.Modality == "image" {
		allowed["size"] = true
		if v, ok := p.Parameters["size"].(string); ok {
			req.Size = v
		}
	}
	if p.Modality == "video" {
		allowed["durationSeconds"] = true
		allowed["resolution"] = true
		allowed["ratio"] = true
		req.Video = &gateway.VideoInput{}
		if e := json.Unmarshal(marshal(p.Parameters), req.Video); e != nil {
			return req, &RuntimeError{"CONTROL_INVALID", "视频参数格式不正确"}
		}
		req.Checkpoint = func(context.Context, gateway.ProviderJob) error { return nil }
	}
	for key := range p.Parameters {
		if !allowed[key] {
			return req, &RuntimeError{"CONTROL_UNSUPPORTED", "未实现的模型参数：" + key}
		}
	}
	return req, nil
}
func (s *Service) CompilePromptPreview(ctx context.Context, scope Scope, in PromptCompileRequest) (PromptPreview, error) {
	p := sanitizeAuthoredPrompt(in.Prompt)
	if p.Modality == "" {
		p.Modality = "text"
	}
	if p.CapabilityID == "" {
		p.CapabilityID = p.Modality + ".generate"
	}
	out := PromptPreview{ID: in.ID, Scope: scope, Prompt: p, Goal: in.Goal, InputDigest: imageHash(marshal(in)), Diagnostics: []PromptDiagnostic{}, Checks: []PromptCheck{}, Sources: []PromptInputPin{}, References: []FrozenReferenceInput{}, Memories: []MemoryEntry{}, UseMemories: in.UseMemories}
	if !promptIdentityValid(out.ID) {
		return out, &RuntimeError{"PROMPT_PREVIEW_ID_INVALID", "编译需要预先保存的UUID以便只读找回"}
	}
	cap, e := s.promptCapability(p)
	if e != nil {
		out.Diagnostics = append(out.Diagnostics, promptIssue("CAPABILITY_UNSUPPORTED", e.Error(), "/capabilityId", ""))
	}
	out.Capability = cap
	out.CapabilityDigest = capabilityPromptDigest(cap)
	out.Brief, e = s.Repo.freezeBrief(ctx, scope)
	if e != nil {
		return out, e
	}
	// Resolve media selections separately, then verify actual binary before ready.
	var selections []ReferenceInputSelection
	out.Resolved, out.Sources, selections, out.Diagnostics = s.Repo.resolvePromptBindings(ctx, scope, p)
	if cap.ID == "" {
		out.Diagnostics = append(out.Diagnostics, promptIssue("CAPABILITY_UNSUPPORTED", "所选能力未实现", "/capabilityId", ""))
	}
	if len(selections) > 0 {
		if p.CapabilityID != "image.reference" && p.CapabilityID != "video.first_frame" {
			out.Diagnostics = append(out.Diagnostics, promptIssue("CONTROL_UNSUPPORTED", "媒体绑定必须选择已实现的参考制作能力", "/capabilityId", ""))
		} else {
			out.References, e = s.Repo.PinReferenceInputs(ctx, scope, selections, p.Modality, cap.Model)
			if e != nil {
				out.Diagnostics = append(out.Diagnostics, promptIssue("REFERENCE_INVALID", e.Error(), "/bindings", ""))
			}
		}
	} else if p.CapabilityID == "image.reference" || p.CapabilityID == "video.first_frame" {
		out.Diagnostics = append(out.Diagnostics, promptIssue("VARIABLE_REQUIRED", "参考制作需要一张已确认来源", "/bindings", ""))
	}
	var memoryPin *MemoryRetrievalPinV1
	if in.UseMemories {
		q := defaultMemoryQuery(scope, "prompt:"+in.ID, in.Goal)
		q.StoryPoint = in.StoryPoint
		record, err := s.Repo.RetrieveMemories(ctx, scope, q)
		if err != nil {
			return out, err
		}
		memoryPin = &MemoryRetrievalPinV1{record.ID, record.Digest}
		if record.State != "ready" {
			out.Diagnostics = append(out.Diagnostics, promptIssue("MEMORY_RETRIEVAL_BLOCKED", strings.Join(record.BlockingCodes, ","), "/memories", ""))
		} else {
			out.Memories = record.Selected
		}
	}
	var issues []PromptDiagnostic
	out.Render, issues = CompilePromptAuthor(p, in.Goal, out.Resolved, out.Memories)
	BindMemoryRetrieval(&out.Render, memoryPin)
	out.Diagnostics = append(out.Diagnostics, issues...)
	run := Run{Scope: scope, Modality: p.Modality, Brief: out.Brief, ReferenceInputs: out.References, ReferenceModel: cap.Model}
	if out.Brief != nil && out.Brief.Text != "" {
		briefText, err := briefTextForRun(run)
		if err != nil {
			out.Diagnostics = append(out.Diagnostics, promptIssue("BRIEF_PROJECTION_INVALID", err.Error(), "/brief", ""))
		} else {
			mi := len(out.Render.Messages)
			out.Render.Messages = append(out.Render.Messages, gateway.Message{Role: "user", Content: briefText})
			out.Render.Sources = append(out.Render.Sources, SourceMap{MessageIndex: mi, Source: "project-brief-frozen", Revision: out.Brief.Revision})
			out.Render.DetailedSources = append(out.Render.DetailedSources, PromptSource{Kind: "text", FieldPath: "/brief", Source: "project-brief-frozen", Revision: out.Brief.Revision, MessageIndex: mi, Start: 0, End: utf8.RuneCountInString(briefText)})
		}
	}
	if out.Brief != nil {
		run.ExpectedBriefDigest = ReferenceBriefDigest(*out.Brief)
	}
	if e = s.Repo.checkBrief(ctx, run); e != nil {
		out.Diagnostics = append(out.Diagnostics, promptIssue("BRIEF_INPUT_INVALID", e.Error(), "/brief", ""))
	}
	req, e := promptGatewayRequest(p, out.Render)
	if e != nil {
		out.Diagnostics = append(out.Diagnostics, promptIssue("CONTROL_UNSUPPORTED", e.Error(), "/parameters", ""))
	}
	if len(out.References) > 0 {
		a := Activities{Repo: s.Repo, Authorize: s.projectAccess, LoadAsset: s.loadAsset}
		prepared, err := a.PreparePinnedReferenceInputs(ctx, run, out.References, cap.Model)
		if err != nil {
			out.Diagnostics = append(out.Diagnostics, promptIssue("REFERENCE_INVALID", err.Error(), "/bindings", ""))
		} else {
			req.Reference = prepared.Input
		}
		for i, ref := range out.References {
			var variable string
			for _, v := range p.Variables {
				if v.Type == "asset-ref" {
					variable = v.Name
				}
			}
			out.Render.DetailedSources = append(out.Render.DetailedSources, PromptSource{Kind: "media", FieldPath: "/bindings/" + escapePointer(variable), Source: "reference:" + ref.BindingID, Revision: ref.BindingRevision, Variable: variable, MessageIndex: -1, Pointer: ref.ProviderPath, Reference: &out.References[i]})
		}
	}
	if e == nil {
		if err := s.Gateway.Validate(req); err != nil {
			out.Diagnostics = append(out.Diagnostics, promptIssue("CAPABILITY_INVALID", err.Error(), "/parameters", ""))
		}
	}
	for key := range p.Parameters {
		out.Render.DetailedSources = append(out.Render.DetailedSources, PromptSource{Kind: "control", FieldPath: "/parameters/" + escapePointer(key), Source: "input:parameter", MessageIndex: -1, Pointer: "/" + escapePointer(key)})
	}
	out.Render.EstimatedTokens = (utf8.RuneCount(marshal(out.Render.Messages)) + 2) / 3
	if out.Render.EstimatedTokens > 24000 {
		out.Diagnostics = append(out.Diagnostics, promptIssue("CONTEXT_TOO_LARGE", "完整材料超出编译上限，没有截断", "/brief", ""))
	}
	out.Checks = PromptCompilerChecks(p, in.Goal, out.Resolved, out.Memories)
	out.Ready = len(out.Diagnostics) == 0
	out.Render.BasePreviewID = out.ID
	RefreshRenderHash(&out.Render)
	return s.Repo.SavePromptPreview(ctx, out)
}
func (s *Service) checkPromptCapability(p PromptPreview) error {
	current, e := s.promptCapability(p.Prompt)
	if e != nil {
		return e
	}
	if capabilityPromptDigest(current) != p.CapabilityDigest {
		return &RuntimeError{"PROMPT_CAPABILITY_CONFLICT", "模型或支持参数已变化；保留旧预览并重新核对"}
	}
	return nil
}
func promptParameterSummary(p PromptDefinition) string {
	return fmt.Sprintf("%s %s", p.Modality, strings.TrimSpace(p.CapabilityID))
}
