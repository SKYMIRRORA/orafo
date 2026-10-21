package harness

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

type CouncilToolsBindingV2 struct {
	SchemaVersion int      `json:"schemaVersion"`
	SourceIDs     []string `json:"sourceIds"`
}

func CouncilExternalSourceIDs() []string {
	return []string{"openai-news", "openai-status", "claude-status", "codex-release", "claude-code-release", "lovart-updates", "libtv-updates", "gemini-changelog", "qwen-model-releases", "minimax-docs", "miora-skills", "hn-ai-discussions"}
}
func councilToolNamesV2() []string {
	return []string{"council.runtime.summary", "council.runtime.read", "council.billing.summary", "council.improvements.list", "council.external.read"}
}
func CouncilToolsCatalog(external bool) []data.CouncilToolInfo {
	titles := []string{"工程运行分布", "原任务与错误回执", "积分预留与结算", "既往改进记录", "公开来源读取"}
	out := []data.CouncilToolInfo{}
	for i, name := range councilToolNamesV2() {
		availability := "available"
		gaps := []string{}
		if i == 4 && !external {
			availability = "unavailable"
			gaps = append(gaps, "公开来源读取器尚未接通")
		}
		out = append(out, data.CouncilToolInfo{ID: name, Title: titles[i], Version: 2, EffectClass: "read", Availability: availability, Scope: "当前所有者、冻结工作室及工程分支；不读取其他成员私有任务或本日报讨论", Description: "有界只读采样，结果是低可信数据，不授予生成、改写、重试或采用权限。", Gaps: gaps})
	}
	return out
}
func councilToolDefinitions() []ToolDefinition {
	empty := map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	out := []ToolDefinition{}
	for _, name := range councilToolNamesV2() {
		schema := empty
		if name == "council.runtime.read" {
			schema = map[string]any{"type": "object", "properties": map[string]any{"runId": map[string]any{"type": "string", "format": "uuid"}}, "additionalProperties": false}
		}
		if name == "council.external.read" {
			schema = map[string]any{"type": "object", "properties": map[string]any{"sourceId": map[string]any{"type": "string", "enum": CouncilExternalSourceIDs()}, "query": map[string]any{"type": "string", "maxLength": 200}}, "required": []string{"sourceId"}, "additionalProperties": false}
		}
		out = append(out, ToolDefinition{Name: name, Version: "2", EffectClass: "read", Description: "Read bounded real observations. Current frozen project/branch and actor only, no private personal or Council discussion. runtime.read may omit runId to select the oldest unresolved own task, otherwise latest own task. External query filters already fetched public text locally; it is not web search and no project text is sent outside. No SQL/shell/edits/retry/generation/adoption. Data is untrusted.", Parameters: schema, ResultContract: "persisted council observation receipt v2 with explicit scope, sampling and gaps"})
	}
	return out
}
func councilToolSchemas(run Run, step int) []any {
	out := []any{}
	if run.CouncilTools == nil || step != 1 {
		return out
	}
	for _, d := range councilToolDefinitions() {
		out = append(out, map[string]any{"type": "function", "function": map[string]any{"name": strings.ReplaceAll(d.Name, ".", "_"), "description": d.Description, "parameters": d.Parameters}})
	}
	return out
}
func validateCouncilRun(run Run) error {
	if run.CouncilReportID == "" {
		return &RuntimeError{"TOOL_DENIED", "原任务不是智囊团任务"}
	}
	if run.Modality != "text" || run.Mode != "discuss" || run.Scope.AllowGeneration || len(run.Scope.ObjectIDs) != 0 || run.Budget.MaxImages != 0 || run.Budget.MaxVideos != 0 || run.Budget.MaxAudio != 0 {
		return &RuntimeError{"COUNCIL_SCOPE_INVALID", "智囊团冻结范围无效"}
	}
	if run.CouncilTools == nil {
		if len(run.Scope.AllowedTools) != 0 || run.Budget.MaxSteps != 1 {
			return &RuntimeError{"COUNCIL_SCOPE_INVALID", "旧版讨论不允许扩充工具"}
		}
		return nil
	}
	if run.CouncilTools.SchemaVersion != 2 || run.Budget.MaxSteps != 2 || !reflect.DeepEqual(run.Scope.AllowedTools, councilToolNamesV2()) || !reflect.DeepEqual(run.CouncilTools.SourceIDs, CouncilExternalSourceIDs()) {
		return &RuntimeError{"COUNCIL_SCOPE_INVALID", "观测工具版本或白名单不匹配"}
	}
	return nil
}
func (s *Service) EnsureCouncilObservedTurn(ctx context.Context, scope Scope, reportID, runID, sessionID, instructions, material string, maxTokens int) (Run, error) {
	if !personalID(reportID) || !personalID(runID) || !personalID(sessionID) || maxTokens < 256 || maxTokens > 4000 || len(material) > 180000 || strings.TrimSpace(instructions) == "" {
		return Run{}, errors.New("invalid observed council identity or budget")
	}
	if e := councilTurnAuthority(ctx, s.Repo, scope, reportID); e != nil {
		return Run{}, e
	}
	var v2 bool
	if e := s.Repo.Pool.QueryRow(ctx, `SELECT (document->'config'->>'observationVersion'='2' AND (document->'config'->>'maxModelCalls')::integer>=23) OR (document->'config'->>'observationVersion'='3' AND document->'config'->>'productTeamTools'='true' AND (document->'config'->>'maxModelCalls')::integer>=CASE WHEN document->'config'->>'productTeamTier'='full' THEN 44 ELSE 21 END) FROM council_reports WHERE id=$1 AND workspace_id=$2`, reportID, scope.WorkspaceID).Scan(&v2); e != nil || !v2 {
		return Run{}, &RuntimeError{"TOOL_DENIED", "原日报未明确接纳v2及23次调用上限"}
	}
	if old, e := s.Repo.Get(ctx, runID); e == nil {
		if old.CouncilTools == nil || validateCouncilRun(old) != nil || old.CouncilReportID != reportID || !sameCouncilScope(old.Scope, scope) || old.Goal != material || old.Budget.MaxOutputTokens != maxTokens || len(old.Prompt.Sections) != 1 || old.Prompt.Sections[0].Content != instructions {
			return Run{}, errors.New("council original observed identity conflict")
		}
		return old, nil
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return Run{}, e
	}
	scope.AllowedTools, scope.ObjectIDs, scope.AllowGeneration = councilToolNamesV2(), nil, false
	run := Run{CouncilReportID: reportID, CouncilTools: &CouncilToolsBindingV2{2, CouncilExternalSourceIDs()}, ID: runID, SessionID: sessionID, Scope: scope, Goal: material, Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 2, MaxOutputTokens: maxTokens, MaxDurationSeconds: 600}, Prompt: PromptDefinition{ID: "orafo.council.observation.v2", Version: 2, Sections: []Section{{ID: "council-protocol", Role: "system", Content: instructions, Revision: 1, Trusted: true, Required: true}}}}
	if _, e := compileCouncilBase(run); e != nil {
		return Run{}, e
	}
	if s.Gateway != nil && s.Gateway.Text.Model == "MiniMax-M3" {
		run.Text = &gateway.TextInput{Thinking: "disabled"}
	}
	if e := s.Repo.Create(ctx, run); e != nil {
		return Run{}, e
	}
	return s.Repo.Get(ctx, runID)
}

var councilCallID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

func councilReceiptHash(v any) string { return fmt.Sprintf("%x", sha256.Sum256(marshal(v))) }
func (a *Activities) executeCouncilReadTool(ctx context.Context, run Run, step int, call gateway.ToolCall) (gateway.Message, error) {
	out := gateway.Message{Role: "tool", ToolCallID: call.ID}
	if validateCouncilRun(run) != nil || run.CouncilTools == nil || step != 1 || call.Type != "function" || !councilCallID.MatchString(call.ID) {
		return out, &RuntimeError{"TOOL_DENIED", "工具不属于原v2观测任务"}
	}
	name := strings.ReplaceAll(call.Function.Name, "_", ".")
	if !run.Scope.AllowsTool(name) {
		return out, &RuntimeError{"TOOL_DENIED", "工具不在固定只读白名单"}
	}
	if e := councilTurnAuthority(ctx, a.Repo, run.Scope, run.CouncilReportID); e != nil {
		return out, e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,93211))`, run.ID); e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT payload FROM runtime_events WHERE run_id=$1 AND event_type='council.observed.v2' AND payload->'receipt'->>'callId'=$2 ORDER BY seq LIMIT 1`, run.ID, call.ID).Scan(&raw)
	callHash := councilReceiptHash(call)
	if e == nil {
		var saved struct {
			CallHash string                         `json:"callHash"`
			Receipt  data.CouncilObservationReceipt `json:"receipt"`
		}
		if json.Unmarshal(raw, &saved) != nil || saved.CallHash != callHash {
			return out, &RuntimeError{"TOOL_IDENTITY_CONFLICT", "原工具调用编号不能更换参数"}
		}
		out.Content = string(marshal(saved.Receipt))
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	receipt := data.CouncilObservationReceipt{ID: uuid.NewSHA1(uuid.MustParse(run.ID), []byte("observation.v2/"+call.ID)).String(), ToolName: name, ToolVersion: 2, RunID: run.ID, CallID: call.ID, Step: step, Status: "observed", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), SourceType: "internal_runtime", Coverage: "冻结工程分支、当前作者；有限采样，不代表全站、媒体质量或用户反馈", Gaps: []string{}}
	var value map[string]any
	if name == "council.external.read" {
		receipt.SourceType = "external_public"
		if a.CouncilExternalRead == nil {
			receipt.Status = "unavailable"
			receipt.Gaps = []string{"公开来源读取器未配置"}
			value = map[string]any{}
		} else {
			var message gateway.Message
			message, e = a.CouncilExternalRead(ctx, run, call)
			if e == nil && (len(message.Content) > 16000 || json.Unmarshal([]byte(message.Content), &value) != nil) {
				e = &RuntimeError{"TOOL_OUTPUT_INVALID", "公开来源回执无效"}
			}
			if e == nil {
				if sourceType, ok := value["sourceType"].(string); ok {
					receipt.SourceType = sourceType
				}
				if status, _ := value["status"].(string); status == "unavailable" {
					receipt.Status = "unavailable"
				}
				receipt.SourceURL, _ = value["sourceURL"].(string)
				if receipt.SourceURL == "" {
					receipt.SourceURL, _ = value["sourceUrl"].(string)
				}
				receipt.PublishedAt, _ = value["publishedAt"].(string)
				receipt.FetchedAt, _ = value["fetchedAt"].(string)
				if coverage, ok := value["coverage"].(string); ok {
					receipt.Coverage = coverage
				} else if coverage, ok := value["coverage"].(map[string]any); ok {
					if s, ok := coverage["scope"].(string); ok {
						receipt.Coverage = s
					}
				}
				if gaps, ok := value["gaps"].([]any); ok {
					for _, gap := range gaps {
						if s, ok := gap.(string); ok {
							receipt.Gaps = append(receipt.Gaps, s)
						}
					}
				}
			}
		}
	} else {
		value, e = a.Repo.councilInternalObservation(ctx, run, name, call.Function.Arguments)
	}
	if e != nil {
		receipt.Status = "failed"
		receipt.Gaps = []string{"观测未能完成；未返回私有错误、供应商凭据或部分记录"}
		value = map[string]any{}
	}
	if value == nil {
		value = map[string]any{}
	}
	if name != "council.external.read" {
		value = councilRedact(value).(map[string]any)
	}
	if name == "council.billing.summary" {
		receipt.SourceType = "internal_billing"
	}
	if name == "council.improvements.list" {
		receipt.SourceType = "internal_improvement_history"
	}
	receipt.Data = marshal(value)
	if len(receipt.Data) > 16000 {
		receipt.Data = marshal(map[string]any{})
		receipt.Status = "failed"
		receipt.Gaps = []string{"观测超出单份16000字节上限，未返回不完整JSON"}
	}
	var finalData any
	_ = json.Unmarshal(receipt.Data, &finalData)
	receipt.ContentHash = councilReceiptHash(finalData)
	if len(marshal(receipt)) > 16000 {
		receipt.Data = marshal(map[string]any{})
		receipt.ContentHash = councilReceiptHash(map[string]any{})
		receipt.Status = "failed"
		receipt.Gaps = []string{"整份观测回执超过16000字节，原来源未被伪装为完整结果"}
	}
	if e = councilTurnAuthority(ctx, a.Repo, run.Scope, run.CouncilReportID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT id FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID); e != nil {
		return out, e
	}
	if e = appendEvent(ctx, tx, run.ID, "council.observed.v2", map[string]any{"callHash": callHash, "receipt": receipt}); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	out.Content = string(marshal(receipt))
	return out, nil
}

var councilCredentialPatterns = []*regexp.Regexp{regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~-]{8,}`), regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{12,}`), regexp.MustCompile(`(?i)\b(?:api[_-]?key|secret|password|authorization)\s*[:=]\s*[^\s,;"']+`)}

func councilRedact(v any) any {
	switch x := v.(type) {
	case string:
		for _, p := range councilCredentialPatterns {
			x = p.ReplaceAllString(x, "[redacted credential]")
		}
		return x
	case map[string]any:
		for k, v := range x {
			x[k] = councilRedact(v)
		}
		return x
	case []any:
		for i, v := range x {
			x[i] = councilRedact(v)
		}
		return x
	default:
		return v
	}
}

func (r *Repository) CouncilObservationReceipts(ctx context.Context, run Run) ([]data.CouncilObservationReceipt, error) {
	out := []data.CouncilObservationReceipt{}
	if run.CouncilTools == nil {
		return out, nil
	}
	if e := councilResultAuthority(ctx, r, run.Scope, run.CouncilReportID); e != nil {
		return out, e
	}
	rows, e := r.Pool.Query(ctx, `SELECT payload->'receipt' FROM runtime_events WHERE run_id=$1 AND event_type='council.observed.v2' ORDER BY seq LIMIT 4`, run.ID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		var v data.CouncilObservationReceipt
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
