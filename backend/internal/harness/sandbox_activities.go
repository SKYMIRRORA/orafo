package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"image/png"
	"orafo/internal/sandbox"
	"reflect"
	"time"
)

const SandboxTaskQueue = "orafo-sandbox-v1"
const SandboxWorkflowName = "orafo.sandbox.v1"

type sandboxTechnicalReport struct {
	SchemaVersion int    `json:"schemaVersion"`
	Profile       string `json:"profile"`
	Files         []struct {
		AssetID      string `json:"assetId"`
		SHA256       string `json:"sha256"`
		MediaType    string `json:"mediaType"`
		Bytes        int64  `json:"bytes"`
		DurationMS   int64  `json:"durationMs"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		VideoStreams int    `json:"videoStreams"`
		AudioStreams int    `json:"audioStreams"`
	} `json:"files"`
	ContactSheet struct {
		Width   int `json:"width"`
		Height  int `json:"height"`
		Columns int `json:"columns"`
		Rows    int `json:"rows"`
		Frames  int `json:"frames"`
	} `json:"contactSheet"`
}

func verifySandboxResult(run Run, op sandbox.Operation, requestHash, profile string) error {
	if op.OperationID != run.SandboxInspection.OperationID || op.RequestHash != requestHash || op.ProfileDigest != profile || !op.Sealed || !op.TerminationProven || op.State != "succeeded" || len(op.Report) == 0 || len(op.Report) > 1<<20 || len(op.ContactSheet) == 0 || len(op.ContactSheet) > sandbox.MaxOutputBytes || sandbox.Sum(op.Report) != op.ReportSHA256 || sandbox.Sum(op.ContactSheet) != op.ContactSheetSHA256 {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "检查结果身份、固定环境或完整性核验失败")
	}
	var report sandboxTechnicalReport
	d := json.NewDecoder(bytes.NewReader(op.Report))
	d.DisallowUnknownFields()
	if e := d.Decode(&report); e != nil {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "技术报告结构无效")
	}
	if report.SchemaVersion != 1 || report.Profile != sandbox.Profile || len(report.Files) != len(run.SandboxInspection.Sources) {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "报告输入清单不一致")
	}
	frames := 0
	for i, f := range report.Files {
		s := run.SandboxInspection.Sources[i]
		if f.AssetID != s.AssetID || f.SHA256 != s.SHA256 || f.Bytes != s.Size || f.MediaType != s.MediaType || f.DurationMS < 0 || !sandbox.FrameSizeAllowed(f.Width, f.Height) || f.VideoStreams < 0 || f.AudioStreams < 0 {
			return sandboxError("SANDBOX_OUTPUT_INVALID", "报告来源与原素材不一致")
		}
		if s.MediaType[:5] == "video" || s.MediaType[:5] == "image" {
			frames++
		}
	}
	cols := frames
	if cols > 3 {
		cols = 3
	}
	rows := (frames + 2) / 3
	width, height := cols*240, rows*136
	if frames == 0 {
		width, height = 240, 136
		cols, rows = 1, 1
	}
	c := report.ContactSheet
	if c.Width != width || c.Height != height || c.Frames != frames || c.Columns != cols || c.Rows != rows {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "接触表布局不匹配")
	}
	conf, e := png.DecodeConfig(bytes.NewReader(op.ContactSheet))
	if e != nil || conf.Width != width || conf.Height != height {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "接触表无法解码或尺寸不匹配")
	}
	if _, e = png.Decode(bytes.NewReader(op.ContactSheet)); e != nil {
		return sandboxError("SANDBOX_OUTPUT_INVALID", "接触表图像不完整")
	}
	return nil
}
func (a *Activities) sandboxObservation(ctx context.Context, runID, state, code string) error {
	_, e := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET state=$2,error_code=$3,updated_at=now() WHERE run_id=$1 AND state<>'succeeded'`, runID, state, code)
	return e
}
func (a *Activities) SandboxStop(ctx context.Context, id string) error {
	run, e := a.Repo.Get(ctx, id)
	if e != nil {
		return e
	}
	if run.SandboxInspection == nil {
		return nil
	}
	var count int
	var requestHash, profile string
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count,exec_hash,profile_digest FROM sandbox_inspections WHERE run_id=$1`, id).Scan(&count, &requestHash, &profile); e != nil {
		return e
	}
	if count == 0 {
		return a.sandboxObservation(ctx, id, "cancelled", "")
	}
	client, _ := a.sandboxRuntime(run)
	if client != nil {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		op, err := client.Cancel(c, run.SandboxInspection.OperationID)
		cancel()
		if err == nil && sandboxTerminationProof(op, run.SandboxInspection.OperationID, requestHash, profile) {
			return a.sandboxObservation(ctx, id, "cancelled", "")
		}
	}
	return a.sandboxObservation(ctx, id, "stopping", "termination_unconfirmed")
}

func sandboxTerminationProof(op sandbox.Operation, id, hash, profile string) bool {
	return hash != "" && profile != "" && op.OperationID == id && op.RequestHash == hash && op.ProfileDigest == profile && op.TerminationProven && op.Terminal()
}

// Reconcile only operations with an already committed stop intent. This loop
// never starts/retries execution or imports results; it records original
// journal termination proofs after a dropped Cancel response.
func (a *Activities) SandboxStopRecoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if a.SandboxClient == nil && a.PythonSandboxClient == nil {
			continue
		}
		rows, e := a.Repo.Pool.Query(ctx, `SELECT run_id,operation_id,exec_hash,profile_digest FROM sandbox_inspections WHERE state='stopping' ORDER BY updated_at,run_id LIMIT 20`)
		if e != nil {
			continue
		}
		pairs := [][4]string{}
		for rows.Next() {
			var pair [4]string
			if rows.Scan(&pair[0], &pair[1], &pair[2], &pair[3]) == nil {
				pairs = append(pairs, pair)
			}
		}
		rows.Close()
		for _, p := range pairs {
			// Rotate every attempted lookup, including errors/nonterminal
			// observations. A permanently lost journal must not starve later
			// stop proofs; this changes scheduling time, not receipt facts.
			_, _ = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET updated_at=clock_timestamp() WHERE run_id=$1 AND state='stopping'`, p[0])
			run, readErr := a.Repo.Get(ctx, p[0])
			if readErr != nil {
				continue
			}
			client, _ := a.sandboxRuntime(run)
			if client == nil {
				continue
			}
			c, cancel := context.WithTimeout(ctx, 3*time.Second)
			op, err := client.Get(c, p[1])
			cancel()
			if err == nil && sandboxTerminationProof(op, p[1], p[2], p[3]) {
				_ = a.sandboxObservation(ctx, p[0], "cancelled", "")
			}
		}
	}
}
func (a *Activities) SandboxStep(ctx context.Context, id string) (StepResult, error) {
	out := StepResult{Step: 1}
	run, e := a.Repo.ApplyInputs(ctx, id)
	if e != nil {
		return out, e
	}
	if run.SandboxInspection == nil {
		return out, sandboxError("SANDBOX_RUN_REQUIRED", "检查任务不存在")
	}
	if run.Control != "" {
		out.Outcome = "controlled"
		return out, nil
	}
	client, configuredProfile := a.sandboxRuntime(run)
	if client == nil || a.SandboxLoadAsset == nil || configuredProfile == "" {
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_UNAVAILABLE: 素材检查环境尚未配置，原请求已保留"
		return out, nil
	}
	// Load and hash outside the DB transaction. No network effect is admitted
	// until the exact metadata generations are locked and checked again below.
	req := sandbox.Request{OperationID: run.SandboxInspection.OperationID, Manifest: sandbox.Manifest{SchemaVersion: 1, Files: []sandbox.InputFile{}}}
	if run.SandboxInspection.Purpose == SandboxPythonPurpose {
		program, err := a.Repo.sandboxPythonProgram(ctx, run)
		if err != nil {
			out.Outcome = "requires_input"
			out.Reason = "SANDBOX_PYTHON_INPUT_INVALID: 原程序绑定无法核对，未重新执行"
			return out, nil
		}
		req.Profile, req.Program, req.Outputs = sandbox.PythonProfile, program, append([]sandbox.PythonOutputSpec{}, run.SandboxInspection.Python.Outputs...)
		req.ContextFiles, err = a.Repo.WorkspaceContextForRun(ctx, run)
		if err != nil {
			out.Outcome = "requires_input"
			out.Reason = "SANDBOX_SOURCE_REVOKED: 原工作区文件无法核对，未执行"
			return out, nil
		}
	}
	for _, source := range run.SandboxInspection.Sources {
		b, err := a.SandboxLoadAsset(ctx, run.Scope, source.AssetID)
		if err != nil || int64(len(b)) != source.Size || sandbox.Sum(b) != source.SHA256 {
			out.Outcome = "requires_input"
			out.Reason = "SANDBOX_SOURCE_UNAVAILABLE: 原素材已变化或无法读取"
			return out, nil
		}
		req.Manifest.Files = append(req.Manifest.Files, sandbox.InputFile{AssetID: source.AssetID, SHA256: source.SHA256, MediaType: source.MediaType, Data: b})
	}
	hash, e := sandbox.Validate(req)
	if e != nil {
		return out, e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	current, e := a.Repo.sandboxFenceTx(ctx, tx, run)
	if e != nil {
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_SOURCE_REVOKED: 来源已改变，未发送新请求"
		return out, nil
	}
	if current.Control != "" || current.State != Running {
		out.Outcome = "controlled"
		return out, nil
	}
	var count int
	var oldHash, state, frozenProfile string
	if e = tx.QueryRow(ctx, `SELECT dispatch_count,exec_hash,state,profile_digest FROM sandbox_inspections WHERE run_id=$1 FOR UPDATE`, id).Scan(&count, &oldHash, &state, &frozenProfile); e != nil {
		return out, e
	}
	if count > 0 && oldHash != hash {
		return out, sandboxError("SANDBOX_REQUEST_CONFLICT", "原检查请求不能替换")
	}
	start := count == 0
	if start && a.Repo.Expired(current) {
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_DEADLINE_REACHED: 处理期限已到，不再启动新检查"
		return out, nil
	}
	if start {
		if e = a.Repo.workspaceWriteFenceTx(ctx, tx, current); e != nil {
			out.Outcome = "requires_input"
			out.Reason = "WORKSPACE_LEASE_STALE: 原租约或版本已失效，未发送"
			return out, nil
		}
		frozenProfile = configuredProfile
		if run.SandboxInspection.Purpose == SandboxPythonPurpose && configuredProfile != run.SandboxInspection.Python.ProfileDigest {
			out.Outcome = "requires_input"
			out.Reason = "SANDBOX_PROFILE_CHANGED: 原Python环境版本不匹配，未执行"
			return out, nil
		}
		if _, e = tx.Exec(ctx, `UPDATE sandbox_inspections SET dispatch_count=1,exec_hash=$2,state='committed',profile_digest=$3,updated_at=now() WHERE run_id=$1`, id, hash, frozenProfile); e != nil {
			return out, e
		}
		if e = appendEvent(ctx, tx, id, "sandbox.send_committed", map[string]any{"operationId": req.OperationID, "requestHash": hash, "sourceCount": len(req.Manifest.Files)}); e != nil {
			return out, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	var op sandbox.Operation
	if start {
		if e = a.guardMemberProvider(ctx, current); e != nil {
			if err := a.Repo.suppressMemberSandboxSendBeforeStart(ctx, current, hash, frozenProfile); err != nil {
				return out, err
			}
			out.Outcome = "requires_input"
			out.Reason = "MEMBER_ACCESS_REVOKED: 成员权限或配置已变化，原检查编号保留且未发送"
			return out, nil
		}
		if e = a.Repo.CheckCollaborationChildAdmission(ctx, current); e != nil {
			// This activity uniquely changed count 0 -> 1 and has not called
			// Start. Preserve that positive no-send fact, never infer it from
			// a daemon 404 or reset a request whose network outcome is unknown.
			if err := a.Repo.suppressSandboxSendBeforeStart(ctx, current, hash, frozenProfile); err != nil {
				return out, err
			}
			out.Outcome = "requires_input"
			out.Reason = "COLLABORATION_BARRIER: 原父任务已停止新执行，原操作编号保留"
			return out, nil
		}
		op, e = client.Start(ctx, req)
	} else {
		op, e = client.Get(ctx, req.OperationID)
	}
	until := time.Now().Add(140 * time.Second)
	for e == nil && !op.Terminal() && time.Now().Before(until) {
		latest, err := a.Repo.ApplyInputs(ctx, id)
		if err != nil {
			return out, err
		}
		if latest.Control != "" {
			if latest.Control == "cancel" {
				_ = a.SandboxStop(ctx, id)
			}
			out.Outcome = "controlled"
			return out, nil
		}
		if err = a.sandboxObservation(ctx, id, "running", ""); err != nil {
			return out, err
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return out, ctx.Err()
		case <-timer.C:
		}
		op, e = client.Get(ctx, req.OperationID)
	}
	if e != nil || !op.Terminal() || op.State == "unknown" {
		code := sandbox.ErrorCode(e)
		if e == nil {
			code = "operation_unknown"
		}
		_ = a.sandboxObservation(ctx, id, "unknown", code)
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_OPERATION_UNKNOWN: 请继续查询原检查，不会重新执行"
		return out, nil
	}
	if op.OperationID != req.OperationID || op.RequestHash != hash {
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_RECEIPT_INVALID: 原回执身份不一致"
		return out, nil
	}
	if op.State != "succeeded" {
		_ = a.sandboxObservation(ctx, id, op.State, op.ErrorCode)
		out.Outcome = "failed"
		out.Reason = "SANDBOX_INSPECTION_FAILED: 检查未完成，原素材与作品保持"
		return out, nil
	}
	if req.Profile == sandbox.PythonProfile {
		e = verifySandboxPythonResult(run, req, op, hash, frozenProfile)
	} else {
		e = verifySandboxResult(run, op, hash, frozenProfile)
	}
	if e != nil {
		_ = a.sandboxObservation(ctx, id, "quarantined", "output_invalid")
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_OUTPUT_INVALID: 结果未通过独立检查，未发布"
		return out, nil
	}
	if e = a.publishSandboxResult(ctx, run, op); e != nil {
		out.Outcome = "requires_input"
		out.Reason = "SANDBOX_RESULT_NOT_PUBLISHED: 来源、控制状态或结果登记需核对，未重新执行"
		return out, nil
	}
	out.Outcome = "completed"
	return out, nil
}

// Called only by the winning first-send activity, before invoking Client.Start.
// The parent barrier locks before the child; the exact committed binding and
// CAS prevent a different execution or a later observation from being reset.
func (r *Repository) suppressSandboxSendBeforeStart(ctx context.Context, original Run, hash, profile string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var parentID string
	if err = tx.QueryRow(ctx, `SELECT parent_run_id FROM collaboration_tool_admission_outbox WHERE child_run_id=$1`, original.ID).Scan(&parentID); err != nil {
		return err
	}
	parent, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, parentID))
	if err != nil {
		return err
	}
	if !isCollaborationRun(parent) || !collaborationSameScope(parent.Scope, original.Scope) {
		return sandboxError("COLLABORATION_CHILD_BINDING_INVALID", "原父子范围无法核对，保留发送承诺")
	}
	if _, err = lockProduction(ctx, tx, parent.ProductionDomain.InvocationID); err != nil {
		return err
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, original.ID))
	if err != nil {
		return err
	}
	if current.PlanRevision != original.PlanRevision || current.Modality != original.Modality || current.Mode != original.Mode || !collaborationSameScope(current.Scope, original.Scope) || !reflect.DeepEqual(current.SandboxInspection, original.SandboxInspection) || current.SandboxInspection == nil {
		return sandboxError("SANDBOX_REQUEST_CONFLICT", "原未发送检查绑定已变化")
	}
	changed, err := tx.Exec(ctx, `UPDATE sandbox_inspections SET dispatch_count=0,state='prepared',updated_at=now() WHERE run_id=$1 AND dispatch_count=1 AND state='committed' AND exec_hash=$2 AND profile_digest=$3`, original.ID, hash, profile)
	if err != nil {
		return err
	}
	if changed.RowsAffected() != 1 {
		return sandboxError("SANDBOX_REQUEST_CONFLICT", "原发送承诺已变化，不能推断未发送")
	}
	if err = appendEvent(ctx, tx, original.ID, "sandbox.send_suppressed", map[string]any{"operationId": original.SandboxInspection.OperationID, "requestHash": hash, "profileDigest": profile, "parentRunId": parentID, "beforeStart": true, "certainty": "not_dispatched"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (a *Activities) publishSandboxResult(ctx context.Context, run Run, op sandbox.Operation) error {
	if err := a.guardMemberProvider(ctx, run); err != nil {
		return err
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	current, e := a.Repo.sandboxFenceTx(ctx, tx, run)
	if e != nil {
		return e
	}
	if current.Control != "" || current.State != Running {
		return sandboxError("CONTROL_PENDING", "原检查已停止新结果发布")
	}
	if e = a.Repo.workspaceWriteFenceTx(ctx, tx, current); e != nil {
		return e
	}
	files := []struct {
		slot, mime string
		b          []byte
		sha        string
	}{{"report", "application/json", op.Report, op.ReportSHA256}}
	message := "技术报告与接触表已保存；未修改作品或采用素材"
	checker := "orafo-sandbox-report-v1"
	if run.SandboxInspection.Purpose == SandboxPythonPurpose {
		checker = "orafo-sandbox-python-v1"
		message = "Python执行报告与声明结果已保存；未修改作品或采用素材"
		for _, output := range op.Outputs {
			files = append(files, struct {
				slot, mime string
				b          []byte
				sha        string
			}{output.Slot, output.MediaType, output.Data, output.SHA256})
		}
	} else {
		files = append(files, struct {
			slot, mime string
			b          []byte
			sha        string
		}{"contact-sheet", "image/png", op.ContactSheet, op.ContactSheetSHA256})
	}
	slots, refs := []string{}, []string{}
	for _, f := range files {
		if !sandboxResourceAllowed(run, f.slot) || len(f.b) == 0 || sandbox.Sum(f.b) != f.sha {
			return sandboxError("SANDBOX_OUTPUT_INVALID", "结果槽与原合同不一致")
		}
		var existing string
		e = tx.QueryRow(ctx, `SELECT sha256 FROM sandbox_artifacts WHERE run_id=$1 AND output_slot=$2`, run.ID, f.slot).Scan(&existing)
		if e == nil && existing != f.sha {
			return sandboxError("SANDBOX_OUTPUT_CONFLICT", "同一结果槽不可替换")
		}
		if e != nil && e != pgx.ErrNoRows {
			return e
		}
		proof := map[string]any{"checker": checker, "operationId": op.OperationID, "requestHash": op.RequestHash, "profileDigest": op.ProfileDigest, "sealed": true, "terminationProven": true, "sha256": f.sha}
		if _, e = tx.Exec(ctx, `INSERT INTO sandbox_artifacts(run_id,output_slot,sha256,media_type,size,data,verification) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(run_id,output_slot) DO NOTHING`, run.ID, f.slot, f.sha, f.mime, len(f.b), f.b, marshal(proof)); e != nil {
			return e
		}
		for _, source := range run.SandboxInspection.Sources {
			if _, e = tx.Exec(ctx, `INSERT INTO sandbox_artifact_sources(run_id,output_slot,asset_id,source_generation) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, run.ID, f.slot, source.AssetID, source.Generation); e != nil {
				return e
			}
		}
		slots = append(slots, f.slot)
		refs = append(refs, fmt.Sprintf("sandbox:%s/%s", run.ID, f.slot))
	}
	if _, e = tx.Exec(ctx, `UPDATE sandbox_inspections SET state='succeeded',error_code='',updated_at=now() WHERE run_id=$1`, run.ID); e != nil {
		return e
	}
	if e = appendEvent(ctx, tx, run.ID, "sandbox.report_published", map[string]any{"operationId": op.OperationID, "slots": slots, "createdTakes": 0}); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2,step=1,revision=revision+1,updated_at=now() WHERE id=$1`, run.ID, marshal(map[string]any{"text": message, "artifactRefs": refs})); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
