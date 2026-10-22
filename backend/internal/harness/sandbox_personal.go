package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
	"sort"
)

func sandboxSupportedMeasurements() []string {
	return []string{"assetId", "sha256", "mediaType", "bytes", "durationMs", "width", "height", "videoStreams", "audioStreams", "contactSheet.width", "contactSheet.height", "contactSheet.columns", "contactSheet.rows", "contactSheet.frames"}
}

func sandboxUnsupportedAnalyses() []string {
	return []string{"codec", "codecProfile", "bitrate", "frameRate", "keyframeStructure", "sampleRate", "bitDepth", "audioPeak", "audioLoudness", "clippingDetection", "transcription", "storyOrChapterInference", "shotVoiceAssignment", "visualOrAudioQualityApproval"}
}

func sandboxPersonalTool() ToolDefinition {
	return ToolDefinition{Name: "sandbox_inspect", Version: "1", EffectClass: "local-inspection", Description: "Only when the user's CURRENT request explicitly asks to inspect media in the selected project: run a fixed network-free technical inspection of 1–16 real media asset IDs in that project. current_project_read pages newest-first, 16 at a time; when assetsTruncated is true, read the next page with assetOffset and do not treat one page as the whole library. Never invent IDs. No generation, Shell, editing or adoption. Returns original child Run identity; queued/running is only acceptance, never a completed report. Supported facts ONLY: file identity/hash/mediaType/bytes, durationMs, width/height, videoStreams/audioStreams and contactSheet layout. No codec/bitrate/frameRate/sampleRate/bitDepth/peak/loudness/clipping, transcription, story/chapter inference or shot-voice matching. Never promise these analyses. Use sandbox_report_read with the SAME original runId; current_runs_read can find its status and identity; only ready=true report values support technical conclusions. Pending: give short status and original identity; do not wait, poll repeatedly or start a replacement.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"assetIds": map[string]any{"type": "array", "minItems": 1, "maxItems": 16, "uniqueItems": true, "items": map[string]any{"type": "string", "format": "uuid"}}}, "required": []string{"assetIds"}, "additionalProperties": false}, ResultContract: "persisted original inspection Run, supportedMeasurements and next sandbox_report_read; no measurements yet"}
}

func sandboxPersonalReportTool() ToolDefinition {
	return ToolDefinition{Name: "sandbox_report_read", Version: "1", EffectClass: "read", Description: "Read the already persisted verified technical report for one original sandbox Run in the explicitly selected project/branch, owned by this actor. Read-only: does not start, resume, wait or retry anything; no URL/file input. If its identity is unknown, current_runs_read can find the original runId. ready=false means no measurements are available: report a short pending status without inventing a table or promising unsupported analyses. Only ready=true report contains measured identity/hash/mediaType/bytes, durationMs, width/height, stream counts and contactSheet layout. No codec/bitrate/frameRate/sampleRate/bitDepth/peak/loudness/clipping or story/chapter/shot-voice inference. Do not assign voice files to shots from names, order or durations.", Parameters: map[string]any{"type": "object", "properties": map[string]any{"runId": map[string]any{"type": "string", "format": "uuid"}}, "required": []string{"runId"}, "additionalProperties": false}, ResultContract: "ready=false without report, or ready=true with the actual structured media-inspect-v1 report and its verified resource SHA256"}
}

const sandboxAssetPageSize = 16
const sandboxVisibleMediaList = "'video/mp4','video/webm','audio/wav','audio/x-wav','audio/mpeg','audio/flac','audio/ogg','image/png','image/jpeg'"

func (r *Repository) sandboxVisibleAssets(ctx context.Context, scope Scope, project string, offset int) ([]map[string]any, int, error) {
	if offset < 0 || offset > 10000 {
		return nil, 0, personalError("TOOL_SCHEMA_INVALID", "素材页起点超出范围")
	}
	var total int
	countSQL := `SELECT count(*) FROM assets WHERE project_id::text=$1 AND workspace_id::text=$2 AND mime_type IN(` + sandboxVisibleMediaList + `)`
	if e := r.Pool.QueryRow(ctx, countSQL, project, scope.WorkspaceID).Scan(&total); e != nil {
		return nil, 0, e
	}
	pageSQL := `SELECT id::text,left(name,120),mime_type,size FROM assets WHERE project_id::text=$1 AND workspace_id::text=$2 AND mime_type IN(` + sandboxVisibleMediaList + `) ORDER BY created_at DESC, id LIMIT $3 OFFSET $4`
	rows, e := r.Pool.Query(ctx, pageSQL, project, scope.WorkspaceID, sandboxAssetPageSize, offset)
	if e != nil {
		return nil, 0, e
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, mime string
		var size int64
		if e = rows.Scan(&id, &name, &mime, &size); e != nil {
			return nil, 0, e
		}
		out = append(out, map[string]any{"assetId": id, "name": name, "mediaType": mime, "size": size})
	}
	return out, total, rows.Err()
}

func (r *Repository) sandboxAssetsInProject(ctx context.Context, scope Scope, project string, ids []string) error {
	if len(ids) < 1 || len(ids) > sandboxAssetPageSize {
		return personalError("TOOL_DENIED", "工具只能检查当前项目中的1到16项图片、视频或音频")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !personalID(id) || seen[id] {
			return personalError("TOOL_DENIED", "工具只能检查当前项目中的图片、视频或音频")
		}
		seen[id] = true
	}
	rows, e := r.Pool.Query(ctx, `SELECT id::text FROM assets WHERE project_id::text=$1 AND workspace_id::text=$2 AND id = ANY($3::uuid[]) AND mime_type IN(`+sandboxVisibleMediaList+`)`, project, scope.WorkspaceID, ids)
	if e != nil {
		return e
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return e
		}
		if seen[id] {
			found++
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if found != len(ids) {
		return personalError("TOOL_DENIED", "工具只能检查当前项目中的图片、视频或音频")
	}
	return nil
}
func (a *Activities) personalSandboxInspect(ctx context.Context, run Run, call gateway.ToolCall) (any, error) {
	b := run.PersonalAgent
	if b == nil || b.ProjectID == "" || !sandboxInspectIntent(run.Goal) {
		return nil, personalError("TOOL_DENIED", "只有当前明确要求检查所选项目素材时才能启动技术检查")
	}
	if a.SandboxClient == nil || a.SandboxProfileDigest == "" {
		return nil, sandboxError("SANDBOX_UNAVAILABLE", "素材检查环境尚未配置")
	}
	var in struct {
		AssetIDs []string `json:"assetIds"`
	}
	if e := domain.StrictFilmJSON([]byte(call.Function.Arguments), &in, []string{"assetIds"}); e != nil {
		return nil, e
	}
	if e := a.Repo.sandboxAssetsInProject(ctx, run.Scope, b.ProjectID, in.AssetIDs); e != nil {
		return nil, e
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-sandbox-personal-v1:"+run.ID+":"+call.ID)).String()
	child, _, e := a.Repo.CreateSandboxInspection(ctx, run.Scope, SandboxInspectionRequest{ID: id, SessionID: id, ProjectID: b.ProjectID, BranchID: b.BranchID, AssetIDs: in.AssetIDs, Purpose: "technical-inspect"}, run.ID, call.ID)
	if e != nil {
		return nil, e
	}
	// No authoring text is copied to the child or report. Replaying a toolCall
	// resolves the original child identity, never another operation.
	v, e := a.Repo.SandboxInspection(ctx, child)
	if e != nil {
		return nil, e
	}
	return map[string]any{"runId": child.ID, "operationId": child.SandboxInspection.OperationID, "state": child.State, "inspection": v, "reportURL": "/api/v1/runtime/runs/" + child.ID + "/sandbox", "createdTakes": 0, "generationCalls": 0, "supportedMeasurements": sandboxSupportedMeasurements(), "unsupportedAnalyses": sandboxUnsupportedAnalyses(), "reportReadRequired": true, "nextTool": map[string]any{"name": "sandbox_report_read", "arguments": map[string]any{"runId": child.ID}}}, nil
}

func (a *Activities) personalSandboxReportRead(ctx context.Context, parent Run, call gateway.ToolCall) (any, error) {
	var in struct {
		RunID string `json:"runId"`
	}
	if e := domain.StrictFilmJSON([]byte(call.Function.Arguments), &in, []string{"runId"}); e != nil || !personalID(in.RunID) {
		return nil, personalError("TOOL_SCHEMA_INVALID", "技术报告工具只接受原检查runId UUID")
	}
	return a.Repo.personalSandboxReport(ctx, parent, in.RunID)
}

func (r *Repository) personalSandboxReport(ctx context.Context, parent Run, id string) (map[string]any, error) {
	b := parent.PersonalAgent
	if b == nil || b.ProjectID == "" || b.BranchID == "" {
		return nil, personalError("PERSONAL_PROJECT_REQUIRED", "请先明确打开检查所在的项目与方案")
	}
	child, e := r.Get(ctx, id)
	if e != nil {
		return nil, e
	}
	if child.SandboxInspection == nil || child.SandboxInspection.Purpose != "technical-inspect" || child.SandboxInspection.Python != nil || child.Modality != "inspection" || child.Scope.WorkspaceID != parent.Scope.WorkspaceID || child.Scope.ActorID != parent.Scope.ActorID || child.Scope.ProjectID != b.ProjectID || child.Scope.BranchID != b.BranchID {
		return nil, personalError("TOOL_DENIED", "只能读取当前项目与方案中当前用户原检查的技术报告")
	}
	v, e := r.SandboxInspection(ctx, child)
	if e != nil {
		return nil, e
	}
	if v.ErrorCode == "SANDBOX_SOURCE_REVOKED" {
		return nil, sandboxError("SANDBOX_SOURCE_REVOKED", "检查来源已撤回或变化，不能把旧报告继续作为检查事实")
	}
	out := map[string]any{"runId": child.ID, "operationId": v.OperationID, "state": child.State, "inspectionState": v.State, "ready": false, "supportedMeasurements": sandboxSupportedMeasurements(), "unsupportedAnalyses": sandboxUnsupportedAnalyses()}
	if child.State != Succeeded || v.State != "succeeded" {
		return out, nil
	}
	var resource *SandboxResource
	for i := range v.Resources {
		if v.Resources[i].Slot == "report" {
			resource = &v.Resources[i]
			break
		}
	}
	if resource == nil || resource.MediaType != "application/json" {
		return nil, sandboxError("SANDBOX_OUTPUT_INVALID", "原检查的技术报告资源尚未通过核验")
	}
	// Use the same current-source fence as the authenticated resource endpoint;
	// no supplied URL or path ever reaches storage or an HTTP client.
	raw, mime, e := r.sandboxArtifact(ctx, child, "report")
	if e != nil {
		return nil, e
	}
	if mime != resource.MediaType || int64(len(raw)) != resource.Size || sandbox.Sum(raw) != resource.SHA256 {
		return nil, sandboxError("SANDBOX_OUTPUT_INVALID", "原技术报告字节与资源摘要不一致")
	}
	var report sandboxTechnicalReport
	if e = domain.StrictFilmJSON(raw, &report, []string{"schemaVersion", "profile", "files", "contactSheet"}); e != nil || report.SchemaVersion != 1 || report.Profile != sandbox.Profile || len(report.Files) != len(child.SandboxInspection.Sources) {
		return nil, sandboxError("SANDBOX_OUTPUT_INVALID", "原技术报告结构与固定检查协议不一致")
	}
	for i, file := range report.Files {
		source := child.SandboxInspection.Sources[i]
		if file.AssetID != source.AssetID || file.SHA256 != source.SHA256 || file.MediaType != source.MediaType || file.Bytes != source.Size {
			return nil, sandboxError("SANDBOX_OUTPUT_INVALID", "原技术报告与冻结来源不一致")
		}
	}
	out["ready"], out["report"], out["resource"] = true, report, *resource
	return out, nil
}

// Recheck persisted report tool replies before they are included in another
// model request. A source withdrawn between two model steps must not replay
// the old report merely because its tool exchange was already settled.
func (r *Repository) personalSandboxReportSources(ctx context.Context, parent Run) (map[string]string, bool, error) {
	rows, e := r.Pool.Query(ctx, `SELECT render,result FROM runtime_attempts WHERE run_id=$1 AND status='succeeded' ORDER BY step`, parent.ID)
	if e != nil {
		return nil, false, e
	}
	resources := map[string]string{}
	for rows.Next() {
		var raw, rendered []byte
		var render PromptRender
		var result gateway.Result
		if e = rows.Scan(&rendered, &raw); e != nil {
			rows.Close()
			return nil, false, e
		}
		if e = json.Unmarshal(rendered, &render); e != nil {
			rows.Close()
			return nil, false, e
		}
		for id, digest := range render.PersonalSandboxReports {
			resources[id] = digest
		}
		if e = json.Unmarshal(raw, &result); e != nil {
			rows.Close()
			return nil, false, e
		}
		calls := map[string]bool{}
		for _, call := range result.ToolCalls {
			if call.Function.Name == "sandbox_report_read" {
				calls[call.ID] = true
			}
		}
		for _, message := range result.ToolMessages {
			if !calls[message.ToolCallID] || message.Role != "tool" {
				continue
			}
			var reply struct {
				RunID    string          `json:"runId"`
				Ready    bool            `json:"ready"`
				Resource SandboxResource `json:"resource"`
			}
			if e = json.Unmarshal([]byte(message.Content), &reply); e != nil {
				rows.Close()
				return nil, false, e
			}
			if reply.Ready {
				resources[reply.RunID] = reply.Resource.SHA256
			}
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, false, e
	}
	for id, digest := range resources {
		value, err := r.personalSandboxReport(ctx, parent, id)
		if err != nil {
			var re *RuntimeError
			if errors.As(err, &re) && (re.Code == "SANDBOX_SOURCE_REVOKED" || re.Code == "TOOL_DENIED") {
				return nil, false, nil
			}
			return nil, false, err
		}
		resource, ok := value["resource"].(SandboxResource)
		if value["ready"] != true || !ok || digest == "" || resource.SHA256 != digest {
			return nil, false, nil
		}
	}
	return resources, true, nil
}

// Report sources are held through the provider dispatch commit. Compilation
// alone cannot fence a source revocation racing the saved model request.
func (r *Repository) lockPersonalSandboxReportsTx(ctx context.Context, tx pgx.Tx, parent Run, reports map[string]string) error {
	ids := make([]string, 0, len(reports))
	for id := range reports {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !personalID(id) || !domain.ValidSHA256(reports[id]) || parent.PersonalAgent == nil {
			return sandboxError("SANDBOX_OUTPUT_INVALID", "模型上下文中的报告身份或摘要无效")
		}
		child, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, id))
		if e != nil {
			return e
		}
		b := parent.PersonalAgent
		if child.SandboxInspection == nil || child.SandboxInspection.Purpose != "technical-inspect" || child.SandboxInspection.Python != nil || child.Modality != "inspection" || child.Scope.WorkspaceID != parent.Scope.WorkspaceID || child.Scope.ActorID != parent.Scope.ActorID || child.Scope.ProjectID != b.ProjectID || child.Scope.BranchID != b.BranchID {
			return personalError("TOOL_DENIED", "模型上下文报告不属于当前明确项目、方案和用户")
		}
		// The source/project/asset locks precede child and parent Run locks,
		// matching inspection publication and source mutation transactions.
		child, e = r.sandboxFenceTx(ctx, tx, child)
		if e != nil {
			return e
		}
		var digest, mime, state string
		var size int64
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT a.sha256,a.media_type,a.size,a.data,i.state FROM sandbox_artifacts a JOIN sandbox_inspections i ON i.run_id=a.run_id WHERE a.run_id=$1 AND a.output_slot='report' FOR SHARE OF a,i`, id).Scan(&digest, &mime, &size, &raw, &state); e != nil {
			return e
		}
		if child.State != Succeeded || state != "succeeded" || mime != "application/json" || size != int64(len(raw)) || digest != reports[id] || sandbox.Sum(raw) != digest {
			return sandboxError("SANDBOX_OUTPUT_INVALID", "模型上下文中的原报告已失效或摘要不一致")
		}
	}
	return nil
}
