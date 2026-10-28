package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// A proposal is an immutable tool receipt in the original runtime attempt.
// Preparing it never creates a child Run, freezes credits or registers media.
type CanvasActionProposalV1 struct {
	SchemaVersion        int                   `json:"schemaVersion"`
	ID                   string                `json:"id"`
	Kind                 string                `json:"kind"`
	ParentRunID          string                `json:"parentRunId"`
	ToolCallID           string                `json:"toolCallId"`
	ProjectID            string                `json:"projectId"`
	BranchID             string                `json:"branchId"`
	TargetObjectID       string                `json:"targetObjectId"`
	TargetRevision       int64                 `json:"targetRevision"`
	BriefRevision        int64                 `json:"briefRevision,omitempty"`
	State                string                `json:"state"`
	RequiresConfirmation bool                  `json:"requiresConfirmation"`
	Written              bool                  `json:"written"`
	GenerationStarted    bool                  `json:"generationStarted"`
	ReferencesConsumed   bool                  `json:"referencesConsumed"`
	Title                string                `json:"title,omitempty"`
	Prompt               string                `json:"prompt"`
	Model                string                `json:"model,omitempty"`
	Size                 string                `json:"size,omitempty"`
	Quote                *QuotePreviewResult   `json:"quote,omitempty"`
	QuoteToken           string                `json:"quoteToken,omitempty"`
	ChildRunID           string                `json:"childRunId,omitempty"`
	ModelConfigurationID string                `json:"modelConfigurationId,omitempty"`
	Request              *CanvasImageRequestV1 `json:"request,omitempty"`
}

// This is a narrow frozen ordinary image request, not a new execution API.
// Confirmation converts it into CreateRunRequest and uses the ordinary gates.
type CanvasImageRequestV1 struct {
	ID                string `json:"id"`
	SessionID         string `json:"sessionId"`
	ProjectID         string `json:"projectId"`
	BranchID          string `json:"branchId"`
	TargetObjectID    string `json:"targetObjectId"`
	Goal              string `json:"goal"`
	Modality          string `json:"modality"`
	Mode              string `json:"mode"`
	Budget            Budget `json:"budget"`
	Size              string `json:"size"`
	ImageCapabilityID string `json:"imageCapabilityId,omitempty"`
	ImageProvider     string `json:"imageProvider,omitempty"`
}

// An approved proposal is an additional ordinary image admission fence. It
// neither replaces the provider meter nor creates another billing workflow.
type CanvasGenerationBindingV1 struct {
	SchemaVersion        int    `json:"schemaVersion"`
	ParentRunID          string `json:"parentRunId"`
	ProposalID           string `json:"proposalId"`
	QuoteToken           string `json:"quoteToken"`
	TargetRevision       int64  `json:"targetRevision"`
	BriefRevision        int64  `json:"briefRevision"`
	ModelConfigurationID string `json:"modelConfigurationId"`
}

func canvasActionDefinitions() []ToolDefinition {
	text := func(max int) map[string]any {
		return map[string]any{"type": "string", "minLength": 1, "maxLength": max}
	}
	schema := func(properties map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
	}
	image := func() map[string]any {
		return schema(map[string]any{"prompt": text(4000), "model": text(200), "size": text(30)}, "prompt", "model", "size")
	}
	return []ToolDefinition{
		{Name: "canvas.object.propose", Version: "1", EffectClass: "proposal", Description: "Prepare a reviewable full title and description for the CURRENT target only, when the user explicitly requests text changes. Does not edit any object. Conflicting or discussion-only requests must not create a proposal. The author must review and apply it through the existing node review flow.", Parameters: schema(map[string]any{"title": text(120), "prompt": text(24000)}, "title", "prompt"), ResultContract: "immutable current-target text proposal; written=false"},
		{Name: "canvas.generation.quote", Version: "1", EffectClass: "read", Description: "Read an exact current price preview for ONE ordinary image on the current target, with explicit prompt, configured raw model and size. Uses the same platform price calculation as the existing billing preview and worker. No credits held, no child Run, no generation. This batch consumes NO reference image and cannot quote an image variation or inpainting as ordinary generation.", Parameters: image(), ResultContract: "one-call quote, version and token; no execution or reservation"},
		{Name: "canvas.generation.propose", Version: "1", EffectClass: "proposal", Description: "Only for an explicit request to generate ONE image: prepare an immutable current-target proposal with the real one-call quote, stable original child identity and exact ordinary image request. No reference images are consumed. Does not create a Run, generate, freeze credits or adopt media. Explicit author confirmation, re-quotation and all existing generation gates remain required. No video, speech, variation or inpainting proposals in this batch.", Parameters: image(), ResultContract: "image_generation proposal awaiting explicit confirmation; generationStarted=false; referencesConsumed=false"},
	}
}

func canvasActionName(wire string) string {
	for _, d := range canvasActionDefinitions() {
		if wire == d.Name || wire == strings.ReplaceAll(d.Name, ".", "_") {
			return d.Name
		}
	}
	return ""
}

func canvasActionDecode(raw string, out any, required ...string) error {
	if len(raw) > 100000 || !utf8.ValidString(raw) || domain.StrictFilmJSON([]byte(raw), out, required) != nil {
		return &RuntimeError{"TOOL_SCHEMA_INVALID", "提案参数必须为完整单一对象，不得重复、缺少或扩展字段"}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &fields) != nil {
		return canvasSchemaError()
	}
	for _, v := range fields {
		if strings.TrimSpace(string(v)) == "null" {
			return canvasSchemaError()
		}
	}
	return nil
}

func canvasActionText(value string, max int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max
}

func (r *Repository) canvasActionAuthority(ctx context.Context, run Run) error {
	if e := validateCanvasAgentRun(run); e != nil {
		return e
	}
	if run.CanvasAgent.SchemaVersion != 2 {
		return &RuntimeError{"TOOL_DENIED", "原画布运行未授权第二批提案工具"}
	}
	if e := readTextRevisionAuthority(ctx, r.Pool, run.Scope); e != nil {
		return e
	}
	if e := validateBranch(ctx, r.Pool, run.Scope, false); e != nil {
		return e
	}
	current, e := r.Get(ctx, run.ID)
	if e != nil {
		return e
	}
	if current.State != Running || current.Control != "" || current.PlanRevision != run.PlanRevision {
		return &RuntimeError{"CONTROL_PENDING", "原画布运行已停止准备提案"}
	}
	if !reflect.DeepEqual(current.CanvasAgent, run.CanvasAgent) || !reflect.DeepEqual(current.Scope, run.Scope) || !reflect.DeepEqual(current.TargetSnapshot, run.TargetSnapshot) {
		return &RuntimeError{"CANVAS_AGENT_SCOPE_CONFLICT", "提案必须沿原画布目标和作者范围"}
	}
	return nil
}

type canvasActionTarget struct {
	Revision, BriefRevision int64
	Kind                    string
}

func (r *Repository) canvasActionTarget(ctx context.Context, run Run) (canvasActionTarget, error) {
	var target canvasActionTarget
	e := r.Pool.QueryRow(ctx, `SELECT e.revision,b.revision,e.type FROM creative_entities e JOIN briefs b ON b.workspace_id=e.workspace_id AND b.project_id=e.project_id AND b.branch_id=e.branch_id WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4`, run.Scope.ObjectIDs[0], run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&target.Revision, &target.BriefRevision, &target.Kind)
	if e != nil {
		return target, e
	}
	if target.Revision != run.TargetSnapshot.Revision {
		return target, &RuntimeError{"CANVAS_ACTION_TARGET_CONFLICT", "当前节点已变化，请重新读取后准备提案"}
	}
	return target, nil
}

func canvasProposalIdentity(parent, call, kind string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-canvas-action-v1:"+parent+":"+call+":"+kind)).String()
}
func canvasImageChildID(proposal string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-canvas-image-child-v1:"+proposal)).String()
}

func canvasBaseProposal(run Run, call gateway.ToolCall, kind string, target canvasActionTarget) CanvasActionProposalV1 {
	return CanvasActionProposalV1{SchemaVersion: 1, ID: canvasProposalIdentity(run.ID, call.ID, kind), Kind: kind, ParentRunID: run.ID, ToolCallID: call.ID, ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID, TargetObjectID: run.Scope.ObjectIDs[0], TargetRevision: target.Revision, State: "awaiting_review", RequiresConfirmation: true}
}

var canvasTextEditIntent = regexp.MustCompile(`修改|改写|重写|润色|编辑|优化|完善|调整|替换|更名|命名|改名|(?i:\b(?:edit|rewrite|revise|rename|polish)\b)`)
var canvasImageEditIntent = regexp.MustCompile(`图生图|重绘|局部(?:修改|编辑|擦除|修复)|蒙版|换背景|变体|(?:用|根据|基于|参考).{0,12}(?:原图|现图|这张图|照片|参考图)|(?i:\b(?:reference|variation|inpaint|mask|image.to.image)\b)`)

func (a *Activities) executeCanvasActionTool(ctx context.Context, run Run, call gateway.ToolCall) (gateway.Message, error) {
	message := gateway.Message{Role: "tool", ToolCallID: call.ID}
	name := canvasActionName(call.Function.Name)
	if name == "" || !run.Scope.AllowsTool(name) || call.Type != "function" || strings.TrimSpace(call.ID) == "" || len(call.ID) > 200 {
		return message, &RuntimeError{"TOOL_DENIED", "工具不属于原画布提案范围"}
	}
	if e := a.Repo.canvasActionAuthority(ctx, run); e != nil {
		return message, e
	}
	target, e := a.Repo.canvasActionTarget(ctx, run)
	if e != nil {
		return message, e
	}
	var value any
	if name == "canvas.object.propose" {
		var in struct {
			Title  string `json:"title"`
			Prompt string `json:"prompt"`
		}
		if e = canvasActionDecode(call.Function.Arguments, &in, "title", "prompt"); e != nil {
			return message, e
		}
		if !canvasActionText(in.Title, 120) || !canvasActionText(in.Prompt, 24000) {
			return message, canvasSchemaError()
		}
		if decided, allow := canvasDecisionAllowPropose(ctx, a.Gateway, run.Goal, "object_text"); decided {
			if !allow {
				return message, &RuntimeError{"CANVAS_ACTION_INTENT_REQUIRED", "本轮仅讨论或没有明确文字修改要求，不能准备修改提案"}
			}
		} else if canvasQuestionPattern.MatchString(run.Goal) || !canvasTextEditIntent.MatchString(run.Goal) {
			return message, &RuntimeError{"CANVAS_ACTION_INTENT_REQUIRED", "本轮仅讨论或没有明确文字修改要求，不能准备修改提案"}
		}
		proposal := canvasBaseProposal(run, call, "object_text", target)
		proposal.Title, proposal.Prompt = in.Title, in.Prompt
		if e = a.Repo.checkCanvasProposalIdentity(ctx, run, proposal); e != nil {
			return message, e
		}
		value = proposal
	} else {
		var in struct {
			Prompt string `json:"prompt"`
			Model  string `json:"model"`
			Size   string `json:"size"`
		}
		if e = canvasActionDecode(call.Function.Arguments, &in, "prompt", "model", "size"); e != nil {
			return message, e
		}
		if !canvasActionText(in.Prompt, 4000) || !canvasActionText(in.Model, 200) || !canvasActionText(in.Size, 30) {
			return message, canvasSchemaError()
		}
		if name == "canvas.generation.propose" {
			if decided, allow := canvasDecisionAllowPropose(ctx, a.Gateway, run.Goal, "image_generation"); decided {
				if !allow {
					return message, &RuntimeError{"CANVAS_IMAGE_INTENT_REQUIRED", "只有本轮明确要求制作一张图片时才能准备生成提案"}
				}
			} else if !personalImageIntent(run.Goal) {
				return message, &RuntimeError{"CANVAS_IMAGE_INTENT_REQUIRED", "只有本轮明确要求制作一张图片时才能准备生成提案"}
			}
		}
		if canvasImageEditIntent.MatchString(run.Goal) || canvasImageEditIntent.MatchString(in.Prompt) {
			return message, &RuntimeError{"CANVAS_IMAGE_REFERENCE_UNSUPPORTED", "本批单图提案不消费参考图，请使用现有参考图或受保护编辑确认流程"}
		}
		proposal, e := a.Repo.buildCanvasImageProposal(ctx, a.Gateway, run, call, target, in.Prompt, in.Model, in.Size)
		if e != nil {
			return message, e
		}
		if name == "canvas.generation.quote" {
			value = map[string]any{"schemaVersion": 1, "kind": "image_quote", "projectId": proposal.ProjectID, "branchId": proposal.BranchID, "targetObjectId": proposal.TargetObjectID, "targetRevision": proposal.TargetRevision, "briefRevision": proposal.BriefRevision, "model": proposal.Model, "size": proposal.Size, "quote": proposal.Quote, "quoteToken": proposal.QuoteToken, "calls": 1, "referencesConsumed": false, "generationStarted": false, "creditsReserved": false, "requiresConfirmation": true}
		} else {
			if e = a.Repo.checkCanvasProposalIdentity(ctx, run, proposal); e != nil {
				return message, e
			}
			value = proposal
		}
	}
	if e = a.Repo.canvasActionAuthority(ctx, run); e != nil {
		return message, e
	}
	b, e := json.Marshal(value)
	if e != nil {
		return message, e
	}
	if len(b) > 128000 {
		return message, &RuntimeError{"TOOL_OUTPUT_TOO_LARGE", "完整提案超过本轮读取上限，未返回部分提案"}
	}
	message.Content = string(b)
	return message, nil
}

func canvasImageBudget() Budget {
	return Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 4000, MaxDurationSeconds: 900}
}

func (r *Repository) buildCanvasImageProposal(ctx context.Context, g *gateway.Gateway, run Run, call gateway.ToolCall, target canvasActionTarget, prompt, model, size string) (CanvasActionProposalV1, error) {
	var empty CanvasActionProposalV1
	if g == nil {
		return empty, &RuntimeError{"CAPABILITY_UNAVAILABLE", "图像通道尚未就绪"}
	}
	if target.Kind != "design" && target.Kind != "shot" && target.Kind != "image" && target.Kind != "character" && target.Kind != "location" {
		return empty, &RuntimeError{"CANVAS_IMAGE_TARGET_INVALID", "请先选中画面、图文、人物或场景节点"}
	}
	request := gateway.Request{Modality: "image", Count: 1, Size: size, MaxOutputTokens: canvasImageBudget().MaxOutputTokens, Messages: []gateway.Message{{Role: "user", Content: prompt}}}
	configuration, capability, provider := "", "", ""
	if model == g.Image.Model {
		_, config, e := g.MethodConfiguration(imageGenerateCapability)
		if e != nil {
			return empty, &RuntimeError{"CAPABILITY_UNAVAILABLE", "当前普通图像模型尚未就绪"}
		}
		configuration, capability = config, imageGenerateCapability
	} else {
		route, ok := g.OpenImageProvider(model)
		if !ok || route.MinRefs != 0 {
			return empty, &RuntimeError{"CANVAS_IMAGE_MODEL_UNSUPPORTED", "本批只准备已配置且不依赖参考图的普通单图模型"}
		}
		configuration, provider = route.ConfigurationID, route.ID
		request.ImageProvider = provider
	}
	if e := g.Validate(request); e != nil {
		return empty, &RuntimeError{"CANVAS_IMAGE_PARAMETERS_INVALID", "当前图像模型不支持这份提示词或尺寸，请按模型能力重新选择"}
	}
	quote, e := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 1, Size: size, Model: model}})
	if e != nil {
		return empty, e
	}
	hold, e := QuoteProvider(g, request)
	if e != nil || quote.Credits != hold.Credits || len(quote.Lines) != 1 || quote.Lines[0].Model != model {
		return empty, &RuntimeError{"CANVAS_QUOTE_CONFLICT", "报价与原生成通道不一致，没有准备可确认提案"}
	}
	proposal := canvasBaseProposal(run, call, "image_generation", target)
	proposal.State = "awaiting_confirmation"
	proposal.Prompt, proposal.Model, proposal.Size = prompt, model, size
	proposal.BriefRevision = target.BriefRevision
	proposal.Quote, proposal.ModelConfigurationID = &quote, configuration
	proposal.ChildRunID = canvasImageChildID(proposal.ID)
	proposal.Request = &CanvasImageRequestV1{ID: proposal.ChildRunID, SessionID: proposal.ChildRunID, ProjectID: proposal.ProjectID, BranchID: proposal.BranchID, TargetObjectID: proposal.TargetObjectID, Goal: prompt, Modality: "image", Mode: "delegate", Budget: canvasImageBudget(), Size: size, ImageCapabilityID: capability, ImageProvider: provider}
	proposal.QuoteToken = canvasGenerationQuoteToken(proposal)
	return proposal, nil
}

func canvasGenerationQuoteToken(proposal CanvasActionProposalV1) string {
	material := struct {
		Quote                         *QuotePreviewResult
		TargetRevision, BriefRevision int64
		Request                       *CanvasImageRequestV1
		Configuration                 string
	}{proposal.Quote, proposal.TargetRevision, proposal.BriefRevision, proposal.Request, proposal.ModelConfigurationID}
	b, _ := json.Marshal(material)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func canvasImageProposalComplete(parent Run, p CanvasActionProposalV1) bool {
	if p.SchemaVersion != 1 || p.Kind != "image_generation" || p.Title != "" || p.ParentRunID != parent.ID || p.TargetRevision < 1 || p.BriefRevision < 1 || p.State != "awaiting_confirmation" || p.Written || p.GenerationStarted || p.ReferencesConsumed || !p.RequiresConfirmation || !canvasActionText(p.Prompt, 4000) || !canvasActionText(p.Model, 200) || !canvasActionText(p.Size, 30) || !domain.ValidSHA256(p.ModelConfigurationID) || !domain.ValidSHA256(p.QuoteToken) || p.Request == nil || p.Quote == nil || p.Quote.Estimate || p.Quote.Credits < 1 || p.Quote.Version == "" || len(p.Quote.Lines) != 1 {
		return false
	}
	line := p.Quote.Lines[0]
	if line.Calls != 1 || line.Model != p.Model || line.PerCall != p.Quote.Credits || line.Credits != p.Quote.Credits {
		return false
	}
	r := p.Request
	if p.ID != canvasProposalIdentity(parent.ID, p.ToolCallID, p.Kind) || p.ChildRunID != canvasImageChildID(p.ID) || r.ID != p.ChildRunID || r.SessionID != p.ChildRunID || r.ProjectID != p.ProjectID || r.BranchID != p.BranchID || r.TargetObjectID != p.TargetObjectID || r.Goal != p.Prompt || r.Size != p.Size || r.Modality != "image" || r.Mode != "delegate" || r.Budget != canvasImageBudget() {
		return false
	}
	if !((r.ImageCapabilityID == imageGenerateCapability && r.ImageProvider == "") || (r.ImageCapabilityID == "" && r.ImageProvider == p.Model)) {
		return false
	}
	return p.QuoteToken == canvasGenerationQuoteToken(p)
}

type canvasProposalQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (r *Repository) canvasStoredProposals(ctx context.Context, parent Run) ([]CanvasActionProposalV1, error) {
	return canvasStoredProposalsQuery(ctx, r.Pool, parent)
}

func canvasStoredProposalsQuery(ctx context.Context, q canvasProposalQuerier, parent Run) ([]CanvasActionProposalV1, error) {
	rows, e := q.Query(ctx, `SELECT result FROM runtime_attempts WHERE run_id=$1 AND step BETWEEN 1 AND $2 AND status='succeeded' ORDER BY step`, parent.ID, parent.Budget.MaxSteps)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	values := []CanvasActionProposalV1{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		var result gateway.Result
		if json.Unmarshal(raw, &result) != nil {
			return nil, &RuntimeError{"CANVAS_PROPOSAL_UNAVAILABLE", "原提案回执无法核验"}
		}
		for _, message := range result.ToolMessages {
			if message.Role != "tool" {
				continue
			}
			var proposal CanvasActionProposalV1
			if json.Unmarshal([]byte(message.Content), &proposal) != nil || proposal.SchemaVersion != 1 || (proposal.Kind != "object_text" && proposal.Kind != "image_generation") {
				continue
			}
			if proposal.ParentRunID != parent.ID || proposal.ToolCallID != message.ToolCallID || proposal.ID != canvasProposalIdentity(parent.ID, message.ToolCallID, proposal.Kind) || proposal.ProjectID != parent.Scope.ProjectID || proposal.BranchID != parent.Scope.BranchID || proposal.TargetObjectID != parent.Scope.ObjectIDs[0] {
				return nil, &RuntimeError{"CANVAS_PROPOSAL_UNAVAILABLE", "原提案身份与原运行不一致"}
			}
			matched := false
			for _, call := range result.ToolCalls {
				if call.ID == message.ToolCallID && ((proposal.Kind == "object_text" && canvasActionName(call.Function.Name) == "canvas.object.propose") || (proposal.Kind == "image_generation" && canvasActionName(call.Function.Name) == "canvas.generation.propose")) {
					matched = true
					break
				}
			}
			if !matched {
				return nil, &RuntimeError{"CANVAS_PROPOSAL_UNAVAILABLE", "原提案缺少真实工具调用回执"}
			}
			values = append(values, proposal)
		}
	}
	return values, rows.Err()
}

func (r *Repository) checkCanvasProposalIdentity(ctx context.Context, parent Run, proposal CanvasActionProposalV1) error {
	old, e := r.canvasStoredProposals(ctx, parent)
	if e != nil {
		return e
	}
	for _, value := range old {
		if proposal.Kind == "image_generation" && value.Kind == "image_generation" && value.ID != proposal.ID {
			return &RuntimeError{"CANVAS_IMAGE_LIMIT", "本轮只准备一份单张图片提案，请核对原提案"}
		}
		if value.ID == proposal.ID && !reflect.DeepEqual(value, proposal) {
			return &RuntimeError{"IDEMPOTENCY_CONFLICT", "原工具身份已绑定另一份提案，不能替换"}
		}
	}
	return nil
}

// The HTTP layer must authenticate the requesting actor against parent.Scope
// before calling this method. No untrusted browser fields select the request.
func (r *Repository) GetCanvasGenerationProposal(ctx context.Context, parent Run, proposalID string) (CanvasActionProposalV1, error) {
	var empty CanvasActionProposalV1
	if e := validateCanvasAgentRun(parent); e != nil {
		return empty, e
	}
	if parent.CanvasAgent.SchemaVersion != 2 || !personalID(proposalID) {
		return empty, pgx.ErrNoRows
	}
	if e := readTextRevisionAuthority(ctx, r.Pool, parent.Scope); e != nil {
		return empty, e
	}
	values, e := r.canvasStoredProposals(ctx, parent)
	if e != nil {
		return empty, e
	}
	for _, value := range values {
		if value.ID == proposalID && value.Kind == "image_generation" {
			if !canvasImageProposalComplete(parent, value) {
				return empty, &RuntimeError{"CANVAS_PROPOSAL_UNAVAILABLE", "原图片提案的完整报价与请求无法核验"}
			}
			return value, nil
		}
	}
	return empty, pgx.ErrNoRows
}

// Reprice the persisted request before the ordinary Runtime admission. The
// caller must also fence TargetRevision in that admission transaction to close
// a concurrent target edit between this read and Run insertion.
func (r *Repository) CanvasGenerationCreateRequest(ctx context.Context, g *gateway.Gateway, parent Run, proposalID, quoteToken string) (CreateRunRequest, error) {
	var empty CreateRunRequest
	current, e := r.Get(ctx, parent.ID)
	if e != nil {
		return empty, e
	}
	if current.State != Succeeded || current.Control != "" || !reflect.DeepEqual(current.Scope, parent.Scope) {
		return empty, &RuntimeError{"CANVAS_PROPOSAL_NOT_READY", "请等待原画布答复完成，已停止的提案不能继续制作"}
	}
	proposal, e := r.GetCanvasGenerationProposal(ctx, current, proposalID)
	if e != nil {
		return empty, e
	}
	if quoteToken != proposal.QuoteToken {
		return empty, &RuntimeError{"CANVAS_QUOTE_CONFLICT", "请按原完整报价重新核对，不会启动生成"}
	}
	target, e := r.canvasActionTarget(ctx, current)
	if e != nil {
		return empty, e
	}
	if target.BriefRevision != proposal.BriefRevision || target.Revision != proposal.TargetRevision {
		return empty, &RuntimeError{"CANVAS_ACTION_TARGET_CONFLICT", "目标或项目简报已变化，请重新准备提案"}
	}
	call := gateway.ToolCall{ID: proposal.ToolCallID, Type: "function"}
	again, e := r.buildCanvasImageProposal(ctx, g, current, call, target, proposal.Prompt, proposal.Model, proposal.Size)
	if e != nil {
		return empty, e
	}
	if !reflect.DeepEqual(again, proposal) || again.QuoteToken != quoteToken {
		return empty, &RuntimeError{"CANVAS_QUOTE_CONFLICT", "图像通道、报价或固定请求已变化，请重新审阅，不会启动生成"}
	}
	request := proposal.Request
	return CreateRunRequest{ID: request.ID, SessionID: request.SessionID, ProjectID: request.ProjectID, BranchID: request.BranchID, TargetObjectID: request.TargetObjectID, Goal: request.Goal, Modality: "image", Mode: "delegate", Budget: request.Budget, Size: request.Size, ImageCapabilityID: ImageCapabilityID(request.ImageCapabilityID), ImageProvider: request.ImageProvider, CanvasGeneration: &CanvasGenerationBindingV1{SchemaVersion: 1, ParentRunID: parent.ID, ProposalID: proposal.ID, QuoteToken: proposal.QuoteToken, TargetRevision: proposal.TargetRevision, BriefRevision: proposal.BriefRevision, ModelConfigurationID: proposal.ModelConfigurationID}}, nil
}

// Compare the actual worker call with the reviewed receipt immediately before
// the existing provider meter. Compiled messages may contain project context;
// that does not change this single plain-image price or consume references.
func (a *Activities) checkCanvasGenerationQuote(ctx context.Context, run Run, req gateway.Request) error {
	b := run.CanvasGeneration
	if b == nil {
		return nil
	}
	conflict := func() error {
		return &RuntimeError{"CANVAS_QUOTE_CONFLICT", "实际图片通道、请求或价目已与原确认报价不同，不会发给供应商"}
	}
	if a.Repo == nil || a.Gateway == nil || b.SchemaVersion != 1 || run.CanvasAgent != nil || run.Modality != "image" || run.Mode != "delegate" || !run.Scope.AllowGeneration || run.Budget != canvasImageBudget() || len(run.Scope.ObjectIDs) != 1 || req.Modality != "image" || req.Count != 1 || req.Size != run.Size || req.MaxOutputTokens != run.Budget.MaxOutputTokens || req.ImageProvider != run.ImageProvider || req.ImageEdit != nil || req.ImageReferencePlan != nil || req.ImageReferences != nil || req.Reference != nil || len(req.ReferenceAssetIDs) != 0 || req.Speech != nil || req.Video != nil || req.Text != nil || len(req.Tools) != 0 {
		return conflict()
	}
	parent, err := a.Repo.Get(ctx, b.ParentRunID)
	if err != nil {
		return err
	}
	if parent.State != Succeeded || parent.Control != "" || parent.Scope.ActorID != run.Scope.ActorID || parent.Scope.WorkspaceID != run.Scope.WorkspaceID || parent.Scope.ProjectID != run.Scope.ProjectID || parent.Scope.BranchID != run.Scope.BranchID || !reflect.DeepEqual(parent.Scope.ObjectIDs, run.Scope.ObjectIDs) {
		return conflict()
	}
	p, err := a.Repo.GetCanvasGenerationProposal(ctx, parent, b.ProposalID)
	if err != nil {
		return err
	}
	r := p.Request
	if p.QuoteToken != b.QuoteToken || p.TargetRevision != b.TargetRevision || p.BriefRevision != b.BriefRevision || p.ModelConfigurationID != b.ModelConfigurationID || r.ID != run.ID || r.SessionID != run.SessionID || r.ProjectID != run.Scope.ProjectID || r.BranchID != run.Scope.BranchID || r.TargetObjectID != run.Scope.ObjectIDs[0] || r.Goal != run.Goal || r.Size != run.Size || r.Modality != run.Modality || r.Mode != run.Mode || r.Budget != run.Budget || r.ImageCapabilityID != run.ImageCapabilityID || r.ImageProvider != run.ImageProvider {
		return conflict()
	}
	if run.ImageProvider != "" {
		route, ok := a.Gateway.OpenImageProvider(run.ImageProvider)
		if !ok || route.MinRefs != 0 || route.Model != p.Model || route.ConfigurationID != b.ModelConfigurationID {
			return conflict()
		}
	} else {
		capability, config, e := a.Gateway.MethodConfiguration(imageGenerateCapability)
		if e != nil || run.ImageCapabilityID != imageGenerateCapability || capability.Model != p.Model || config != b.ModelConfigurationID {
			return conflict()
		}
	}
	actual, err := QuoteProvider(a.Gateway, req)
	if err != nil {
		return conflict()
	}
	line := p.Quote.Lines[0]
	if actual.Version != p.Quote.Version || actual.SKU != line.SKU || actual.Model != p.Model || actual.Model != line.Model || actual.Credits != p.Quote.Credits || actual.Credits != line.PerCall || actual.Credits != line.Credits {
		return conflict()
	}
	return nil
}

func lockCanvasGenerationAdmission(ctx context.Context, tx pgx.Tx, run Run) error {
	b := run.CanvasGeneration
	if b == nil {
		return nil
	}
	invalid := func() error {
		return &RuntimeError{"CANVAS_GENERATION_SCOPE_CONFLICT", "图片运行必须与原审阅提案、作者、目标和报价一致"}
	}
	if b.SchemaVersion != 1 || !personalID(b.ParentRunID) || !personalID(b.ProposalID) || !domain.ValidSHA256(b.QuoteToken) || !domain.ValidSHA256(b.ModelConfigurationID) || b.TargetRevision < 1 || b.BriefRevision < 1 || run.CanvasAgent != nil || run.Modality != "image" || run.Mode != "delegate" || !run.Scope.AllowGeneration || run.Budget != canvasImageBudget() || len(run.Scope.ObjectIDs) != 1 || run.TargetSnapshot == nil || run.TargetSnapshot.Revision != b.TargetRevision || run.TargetSnapshot.EntityID != run.Scope.ObjectIDs[0] || run.ImageEdit != nil || run.ImageReferencePlan != nil || len(run.ReferenceAssetIDs) != 0 || len(run.ReferenceInputs) != 0 || run.Speech != nil || run.Video != nil || run.Text != nil || run.Method != nil || run.SkillRef != "" || run.PersonalAgent != nil || run.PersonalImageProposalID != "" {
		return invalid()
	}
	if e := projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return e
	}
	// Serialize approvals on the original parent, so two different proposals
	// cannot consume a request for one image concurrently.
	parent, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, b.ParentRunID))
	if e != nil {
		return e
	}
	if e = validateCanvasAgentRun(parent); e != nil {
		return e
	}
	if parent.CanvasAgent.SchemaVersion != 2 || parent.State != Succeeded || parent.Control != "" || parent.Scope.ActorID != run.Scope.ActorID || parent.Scope.WorkspaceID != run.Scope.WorkspaceID || parent.Scope.ProjectID != run.Scope.ProjectID || parent.Scope.BranchID != run.Scope.BranchID || !reflect.DeepEqual(parent.Scope.ObjectIDs, run.Scope.ObjectIDs) {
		return invalid()
	}
	var otherChild bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE data #>> '{canvasGeneration,parentRunId}'=$1 AND id<>$2)`, parent.ID, run.ID).Scan(&otherChild); e != nil {
		return e
	}
	if otherChild {
		return &RuntimeError{"CANVAS_IMAGE_LIMIT", "原画布请求已经有已确认图片运行，请核对同一个原任务"}
	}
	proposals, e := canvasStoredProposalsQuery(ctx, tx, parent)
	if e != nil {
		return e
	}
	var found *CanvasActionProposalV1
	for i := range proposals {
		if proposals[i].ID == b.ProposalID && proposals[i].Kind == "image_generation" {
			if found != nil && !reflect.DeepEqual(*found, proposals[i]) {
				return invalid()
			}
			found = &proposals[i]
		}
	}
	if found == nil || !canvasImageProposalComplete(parent, *found) || found.QuoteToken != b.QuoteToken || found.TargetRevision != b.TargetRevision || found.BriefRevision != b.BriefRevision || found.ModelConfigurationID != b.ModelConfigurationID {
		return invalid()
	}
	r := found.Request
	if r.ID != run.ID || r.SessionID != run.SessionID || r.ProjectID != run.Scope.ProjectID || r.BranchID != run.Scope.BranchID || r.TargetObjectID != run.Scope.ObjectIDs[0] || r.Goal != run.Goal || r.Size != run.Size || r.Modality != run.Modality || r.Mode != run.Mode || r.Budget != run.Budget || r.ImageCapabilityID != run.ImageCapabilityID || r.ImageProvider != run.ImageProvider {
		return invalid()
	}
	if (run.ImageCapabilityID == imageGenerateCapability && (run.ImageCapabilityModel != found.Model || run.ImageCapabilityConfigurationID != b.ModelConfigurationID)) || (run.ImageProvider != "" && (run.ImageProviderModel != found.Model || run.ImageProviderConfigurationID != b.ModelConfigurationID)) || (run.ImageCapabilityID == "" && run.ImageProvider == "") {
		return invalid()
	}
	var revision, brief int64
	if e = tx.QueryRow(ctx, `SELECT e.revision,b.revision FROM creative_entities e JOIN briefs b ON b.workspace_id=e.workspace_id AND b.project_id=e.project_id AND b.branch_id=e.branch_id WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4 FOR SHARE OF e,b`, run.Scope.ObjectIDs[0], run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&revision, &brief); e != nil {
		return e
	}
	if revision != b.TargetRevision || brief != b.BriefRevision {
		return &RuntimeError{"CANVAS_ACTION_TARGET_CONFLICT", "目标或简报在确认时变化，未提交图片运行"}
	}
	return nil
}

// canvasDecisionAllowPropose asks System One whether to prepare a proposal.
// decided=false keeps the historical regex / intent path unchanged.
func canvasDecisionAllowPropose(ctx context.Context, g *gateway.Gateway, goal, kind string) (decided, allow bool) {
	noul, ok := DecideNoul(ctx, g, map[string]any{"goal": goal, "kind": kind}, "propose", "Should the assistant prepare an immutable reviewable proposal for the current target now? Answer no for discussion-only or unclear requests.")
	if !ok {
		return false, false
	}
	return true, noul >= 0.55
}
