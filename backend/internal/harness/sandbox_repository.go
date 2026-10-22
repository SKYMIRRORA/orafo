package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/sandbox"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

func validSandboxRequest(in SandboxInspectionRequest) error {
	if !personalID(in.ID) || !personalID(in.SessionID) || !personalID(in.ProjectID) || !personalID(in.BranchID) || in.Purpose != "technical-inspect" || len(in.AssetIDs) < 1 || len(in.AssetIDs) > 16 {
		return sandboxError("SANDBOX_INPUT_INVALID", "请选择1到16项当前项目素材进行技术检查")
	}
	seen := map[string]bool{}
	for _, id := range in.AssetIDs {
		if !personalID(id) || seen[id] {
			return sandboxError("SANDBOX_INPUT_INVALID", "素材身份无效或重复")
		}
		seen[id] = true
	}
	return nil
}
func (r *Repository) sandboxSourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, ids []string) ([]SandboxSource, error) {
	if err := projectAuthoringAuthority(ctx, tx, scope); err != nil {
		return nil, err
	}
	if err := validateBranch(ctx, tx, scope, true); err != nil {
		return nil, err
	}
	ordered := append([]string{}, ids...)
	sort.Strings(ordered)
	byID := map[string]SandboxSource{}
	var total int64
	for _, id := range ordered {
		var v SandboxSource
		err := tx.QueryRow(ctx, `SELECT a.id::text,a.name,a.mime_type,a.sha256,a.size,u.revision FROM assets a JOIN asset_use_records u ON u.asset_id=a.id WHERE a.id::text=$1 AND a.project_id::text=$2 AND a.workspace_id::text=$3 AND u.sha256=a.sha256 AND u.size=a.size FOR SHARE OF a,u`, id, scope.ProjectID, scope.WorkspaceID).Scan(&v.AssetID, &v.Name, &v.MediaType, &v.SHA256, &v.Size, &v.UseRevision)
		if err != nil {
			return nil, sandboxError("SANDBOX_SOURCE_UNAVAILABLE", "素材已变化或不属于当前项目")
		}
		var deleted bool
		if err = tx.QueryRow(ctx, `SELECT generation,deleted FROM sandbox_source_generations WHERE asset_id=$1 FOR SHARE`, id).Scan(&v.Generation, &deleted); err != nil {
			return nil, err
		}
		if deleted || v.Size < 1 || v.Size > 64<<20 || !domain.ValidSHA256(v.SHA256) {
			return nil, sandboxError("SANDBOX_SOURCE_UNAVAILABLE", "素材内容或大小不满足检查条件")
		}
		switch v.MediaType {
		case "video/mp4", "video/webm", "audio/wav", "audio/x-wav", "audio/mpeg", "audio/flac", "audio/ogg", "image/png", "image/jpeg":
		default:
			return nil, sandboxError("SANDBOX_MEDIA_UNSUPPORTED", "当前检查仅支持已登记的图片、视频和音频")
		}
		total += v.Size
		if total > int64(sandbox.MaxInputBytes) {
			return nil, sandboxError("SANDBOX_INPUT_TOO_LARGE", "所选素材总量超过256 MiB，请分批检查")
		}
		byID[id] = v
	}
	out := []SandboxSource{}
	for _, id := range ids {
		out = append(out, byID[id])
	}
	return out, nil
}
func (r *Repository) CreateSandboxInspection(ctx context.Context, scope Scope, in SandboxInspectionRequest, parent, call string) (Run, bool, error) {
	if e := validSandboxRequest(in); e != nil {
		return Run{}, false, e
	}
	scope.ProjectID = in.ProjectID
	scope.BranchID = in.BranchID
	scope.ObjectIDs = []string{}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = false
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return Run{}, false, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return Run{}, false, e
	}
	// Serialize caller identity before observing absence. No process/network runs
	// under this transaction; the start intent is committed with the Run.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "sandbox-admit:"+in.ID); e != nil {
		return Run{}, false, e
	}
	var raw []byte
	var owner, workspace string
	var originalParent, originalCall, parentSession *string
	var parentRaw []byte
	e = tx.QueryRow(ctx, `SELECT i.request,r.actor_id,r.workspace_id,i.parent_run_id,i.tool_call_id,p.session_id,p.data FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id LEFT JOIN runtime_runs p ON p.id=i.parent_run_id AND p.actor_id=r.actor_id AND p.workspace_id=r.workspace_id WHERE i.run_id=$1`, in.ID).Scan(&raw, &owner, &workspace, &originalParent, &originalCall, &parentSession, &parentRaw)
	if e == nil {
		var old SandboxInspectionRequest
		_ = json.Unmarshal(raw, &old)
		comparable := in
		if parent != "" || call != "" {
			// Only this exact persisted personal tool origin can bridge the old
			// conversation session to its stable public child identity. Read the
			// parent on this transaction/connection, and retain the original audit
			// request and hash byte-for-byte.
			var origin Run
			if parent == "" || call == "" || originalParent == nil || originalCall == nil || *originalParent != parent || *originalCall != call || parentSession == nil || json.Unmarshal(parentRaw, &origin) != nil || origin.ID != parent || origin.SessionID != *parentSession || origin.Scope.ActorID != scope.ActorID || origin.Scope.WorkspaceID != scope.WorkspaceID || origin.PersonalAgent == nil || origin.PersonalAgent.ConversationID != *parentSession || origin.PersonalAgent.ProjectID != in.ProjectID || origin.PersonalAgent.BranchID != in.BranchID || (old.SessionID != old.ID && old.SessionID != *parentSession) || (in.SessionID != in.ID && in.SessionID != *parentSession) {
				return Run{}, false, sandboxError("IDEMPOTENCY_CONFLICT", "原检查身份已用于另一请求")
			}
			old.SessionID = old.ID
			comparable.SessionID = comparable.ID
		}
		if owner != scope.ActorID || workspace != scope.WorkspaceID || !reflect.DeepEqual(old, comparable) {
			return Run{}, false, sandboxError("IDEMPOTENCY_CONFLICT", "原检查身份已用于另一请求")
		}
		v, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.ID))
		return v, false, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Run{}, false, e
	}
	sources, e := r.sandboxSourcesTx(ctx, tx, scope, in.AssetIDs)
	if e != nil {
		return Run{}, false, e
	}
	if parent != "" {
		var control string
		var state State
		if e = tx.QueryRow(ctx, `SELECT control,state FROM runtime_runs WHERE id=$1 AND actor_id=$2 AND workspace_id=$3 FOR SHARE`, parent, scope.ActorID, scope.WorkspaceID).Scan(&control, &state); e != nil {
			return Run{}, false, e
		}
		if control != "" || state != Running {
			return Run{}, false, sandboxError("CONTROL_PENDING", "原个人任务已停止新检查")
		}
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "membership-inspect:"+scope.WorkspaceID); e != nil {
		return Run{}, false, e
	}
	if e = data.AdmitInspection(ctx, tx, scope.WorkspaceID); e != nil {
		var de *domain.Error
		if errors.As(e, &de) {
			return Run{}, false, sandboxError("MEMBERSHIP_CAPACITY", de.Message)
		}
		return Run{}, false, e
	}
	binding := &SandboxBinding{SchemaVersion: 1, Purpose: in.Purpose, AssetIDs: append([]string{}, in.AssetIDs...), OperationID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-sandbox-operation-v1:"+in.ID)).String(), Sources: sources}
	run := Run{ID: in.ID, SessionID: in.SessionID, Scope: scope, Goal: "检查选中素材的实际格式、尺寸、时长，并生成镜头接触表和技术报告", Modality: "inspection", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxDurationSeconds: 900, MaxOutputTokens: 1}, SandboxInspection: binding}
	if e = r.insertRun(ctx, tx, run); e != nil {
		return Run{}, false, e
	}
	var parentValue, callValue any
	if parent != "" {
		parentValue = parent
		callValue = call
	}
	if _, e = tx.Exec(ctx, `INSERT INTO sandbox_inspections(run_id,operation_id,request_hash,request,manifest,parent_run_id,tool_call_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, run.ID, binding.OperationID, sandbox.Sum(marshal(in)), marshal(in), marshal(binding), parentValue, callValue); e != nil {
		return Run{}, false, e
	}
	for _, v := range sources {
		if _, e = tx.Exec(ctx, `INSERT INTO sandbox_source_pins(run_id,asset_id,source_generation,sha256,size,use_revision) VALUES($1,$2,$3,$4,$5,$6)`, run.ID, v.AssetID, v.Generation, v.SHA256, v.Size, v.UseRevision); e != nil {
			return Run{}, false, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return Run{}, false, e
	}
	saved, e := r.Get(ctx, run.ID)
	return saved, true, e
}

// Sources are locked before Run/inspection, matching asset mutation triggers.
// This fence is used for dispatch, result publication AND report reads.
func (r *Repository) sandboxFenceTx(ctx context.Context, tx pgx.Tx, run Run) (Run, error) {
	if run.SandboxInspection == nil {
		return run, sandboxError("SANDBOX_RUN_REQUIRED", "不是素材检查任务")
	}
	if run.SandboxInspection.Purpose == SandboxPythonPurpose {
		if !validSandboxPythonBinding(run.SandboxInspection) {
			return run, sandboxError("SANDBOX_RUN_REQUIRED", "原Python执行绑定无效")
		}
	} else if run.SandboxInspection.Purpose != "technical-inspect" || run.SandboxInspection.Python != nil {
		return run, sandboxError("SANDBOX_RUN_REQUIRED", "原固定检查合同无效")
	}
	now, e := r.sandboxSourcesTx(ctx, tx, run.Scope, run.SandboxInspection.AssetIDs)
	if e != nil {
		return run, e
	}
	if !reflect.DeepEqual(now, run.SandboxInspection.Sources) {
		return run, sandboxError("SANDBOX_SOURCE_REVOKED", "检查来源已改变，旧结果不再发布或读取")
	}
	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return run, e
	}
	if current.PlanRevision != run.PlanRevision || !reflect.DeepEqual(current.SandboxInspection, run.SandboxInspection) {
		return run, sandboxError("PLAN_SUPERSEDED", "检查材料不允许替换")
	}
	if e = r.workspaceReadFenceTx(ctx, tx, current); e != nil {
		return run, e
	}
	return current, nil
}
func (r *Repository) SandboxInspection(ctx context.Context, run Run) (SandboxInspection, error) {
	v := SandboxInspection{RunID: run.ID, Sources: []SandboxSource{}, Resources: []SandboxResource{}}
	if run.SandboxInspection == nil {
		return v, pgx.ErrNoRows
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return v, e
	}
	defer tx.Rollback(ctx)
	// Current project/actor access is still mandatory for status. A withdrawn
	// source blocks payloads, but must not hide an original stop proof forever.
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return v, e
	}
	sourceAvailable := true
	if _, e = r.sandboxFenceTx(ctx, tx, run); e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || (re.Code != "SANDBOX_SOURCE_REVOKED" && re.Code != "SANDBOX_SOURCE_UNAVAILABLE" && re.Code != "SANDBOX_MEDIA_UNSUPPORTED") {
			return v, e
		}
		sourceAvailable = false
	}
	if e = tx.QueryRow(ctx, `SELECT operation_id,state,error_code FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&v.OperationID, &v.State, &v.ErrorCode); e != nil {
		return v, e
	}
	v.Purpose = run.SandboxInspection.Purpose
	if !sourceAvailable {
		v.ErrorCode = "SANDBOX_SOURCE_REVOKED"
		return v, tx.Commit(ctx)
	}
	v.Sources = run.SandboxInspection.Sources
	rows, e := tx.Query(ctx, `SELECT output_slot,media_type,size,sha256 FROM sandbox_artifacts WHERE run_id=$1 ORDER BY output_slot`, run.ID)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var f SandboxResource
		if e = rows.Scan(&f.Slot, &f.MediaType, &f.Size, &f.SHA256); e != nil {
			rows.Close()
			return v, e
		}
		if !sandboxResourceAllowed(run, f.Slot) || f.MediaType != sandboxResourceMediaType(run, f.Slot) || f.Size < 1 || !domain.ValidSHA256(f.SHA256) {
			rows.Close()
			return v, sandboxError("SANDBOX_OUTPUT_INVALID", "原结果资源与固定合同不一致")
		}
		f.URL = fmt.Sprintf("/api/v1/runtime/runs/%s/sandbox/resources/%s", run.ID, f.Slot)
		if v.State == "succeeded" {
			v.Resources = append(v.Resources, f)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return v, e
	}
	return v, tx.Commit(ctx)
}
func (r *Repository) sandboxArtifact(ctx context.Context, run Run, slot string) ([]byte, string, error) {
	if !sandboxResourceAllowed(run, slot) {
		return nil, "", pgx.ErrNoRows
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, "", e
	}
	defer tx.Rollback(ctx)
	if _, e = r.sandboxFenceTx(ctx, tx, run); e != nil {
		return nil, "", e
	}
	var b []byte
	var mime string
	var size int64
	var digest string
	e = tx.QueryRow(ctx, `SELECT a.data,a.media_type,a.size,a.sha256 FROM sandbox_artifacts a JOIN sandbox_inspections i ON i.run_id=a.run_id WHERE a.run_id=$1 AND a.output_slot=$2 AND i.state='succeeded'`, run.ID, slot).Scan(&b, &mime, &size, &digest)
	if e != nil {
		return nil, "", e
	}
	if size != int64(len(b)) || sandbox.Sum(b) != digest || mime != sandboxResourceMediaType(run, slot) {
		return nil, "", sandboxError("SANDBOX_OUTPUT_INVALID", "原资源字节与已验证摘要不一致")
	}
	return b, mime, tx.Commit(ctx)
}

var sandboxInspectControlIntent = regexp.MustCompile(`(?i)(停止|暂停|继续|恢复|取消|结束)|\b(stop|pause|continue|resume|restore|restart|cancel)\b`)
var sandboxInspectNegativeIntent = regexp.MustCompile(`(?i)(不要|别|无需|不必|不用|不需要|禁止)[^。；;.!?！？]{0,32}(检查|检验|核验|inspect)|\b(don't|dont|do\s+not|never|no|without|not)\b[^。；;.!?！？]{0,80}\binspect(?:ion|ing)?\b`)
var sandboxInspectEnglishAction = regexp.MustCompile(`(?i)\binspect(?:ion|ing)?\b`)
var sandboxInspectEnglishMedia = regexp.MustCompile(`(?i)\bmedia\b`)

func sandboxInspectIntent(text string) bool {
	text = strings.ReplaceAll(text, "’", "'")
	// This gate grants a NEW independent Run. Controls or mixed/negative
	// requests retain read access to the original report, never replacement
	// execution authority. Existing Run controls remain a separate UI action.
	// English tokens are whole words: "media" must not match immediate/median.
	if sandboxInspectControlIntent.MatchString(text) || sandboxInspectNegativeIntent.MatchString(text) {
		return false
	}
	action := strings.Contains(text, "检查") || strings.Contains(text, "检验") || strings.Contains(text, "核验") || sandboxInspectEnglishAction.MatchString(text)
	subject := strings.Contains(text, "素材") || strings.Contains(text, "视频") || strings.Contains(text, "音频") || strings.Contains(text, "配音") || sandboxInspectEnglishMedia.MatchString(text)
	return action && subject
}
