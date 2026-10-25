package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/webread"
	"reflect"
)

func (r *Repository) CreateWebReadRun(ctx context.Context, scope Scope, in WebReadRequestV1, profile string) (Run, bool, error) {
	if e := ValidateWebReadRequestV1(in); e != nil {
		return Run{}, false, e
	}
	if !domain.ValidSHA256(profile) {
		return Run{}, false, sandboxError("WEB_READ_UNAVAILABLE", "固定浏览环境尚未配置")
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
	if e = r.CheckCollaborationChildAdmissionTx(ctx, tx, scope, in.ID); e != nil {
		return Run{}, false, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return Run{}, false, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "web-read-admit:"+in.ID); e != nil {
		return Run{}, false, e
	}
	var raw []byte
	var owner, workspace string
	e = tx.QueryRow(ctx, `SELECT w.request,r.actor_id,r.workspace_id FROM sandbox_web_reads w JOIN runtime_runs r ON r.id=w.run_id WHERE w.run_id=$1`, in.ID).Scan(&raw, &owner, &workspace)
	if e == nil {
		var old WebReadRequestV1
		_ = json.Unmarshal(raw, &old)
		if owner != scope.ActorID || workspace != scope.WorkspaceID || !reflect.DeepEqual(old, in) {
			return Run{}, false, sandboxError("IDEMPOTENCY_CONFLICT", "原浏览身份已用于另一请求")
		}
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.ID))
		return run, false, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "membership-inspect:"+scope.WorkspaceID); e != nil {
		return Run{}, false, e
	}
	if e = data.AdmitInspection(ctx, tx, scope.WorkspaceID); e != nil {
		var capacity *domain.Error
		if errors.As(e, &capacity) {
			return Run{}, false, sandboxError("MEMBERSHIP_CAPACITY", capacity.Message)
		}
		return Run{}, false, e
	}
	b := &WebReadBindingV1{SchemaVersion: 1, OperationID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-web-read-v1:"+in.ID)).String(), Profile: webread.Profile, PolicyVersion: webread.PolicyVersion, ProfileDigest: profile, URLs: append([]string{}, in.URLs...)}
	run := Run{ID: in.ID, SessionID: in.SessionID, Scope: scope, Goal: "读取明确公开网页，保存来源、正文与断网浏览器截图", Modality: "inspection", Mode: "web-read", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxDurationSeconds: 180, MaxOutputTokens: 1}, WebRead: b}
	if e = r.insertRun(ctx, tx, run); e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO sandbox_web_reads(run_id,operation_id,request_hash,request,profile_digest) VALUES($1,$2,$3,$4,$5)`, in.ID, b.OperationID, webread.Sum(marshal(in)), marshal(in), profile); e != nil {
		return Run{}, false, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Run{}, false, e
	}
	saved, e := r.Get(ctx, in.ID)
	return saved, true, e
}
func validWebReadBinding(b *WebReadBindingV1) bool {
	if b == nil || b.SchemaVersion != 1 || b.Profile != webread.Profile || b.PolicyVersion != webread.PolicyVersion || !domain.ValidSHA256(b.ProfileDigest) {
		return false
	}
	_, e := webread.Validate(webread.Request{OperationID: b.OperationID, URLs: b.URLs})
	return e == nil
}

// Called only by the current start=true activity before its first Start call.
// Hold the parent's durable barrier before changing the child's exact original
// commitment. Cleanup remains possible when source authority has been revoked.
func (r *Repository) suppressWebReadBeforeStart(ctx context.Context, run Run, hash, profile string) error {
	if !validWebReadBinding(run.WebRead) {
		return sandboxError("WEB_READ_BINDING_CONFLICT", "原浏览绑定无效")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var parentID string
	e = tx.QueryRow(ctx, `SELECT parent_run_id FROM collaboration_tool_admission_outbox WHERE child_run_id=$1`, run.ID).Scan(&parentID)
	if e == nil {
		parent, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, parentID))
		if err != nil {
			return err
		}
		if parent.ProductionDomain == nil || !collaborationSameScope(parent.Scope, run.Scope) {
			return sandboxError("WEB_READ_BINDING_CONFLICT", "原浏览父任务范围不符")
		}
		if _, err = lockProduction(ctx, tx, parent.ProductionDomain.InvocationID); err != nil {
			return err
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(current.Scope, run.Scope) || current.PlanRevision != run.PlanRevision || !reflect.DeepEqual(current.WebRead, run.WebRead) {
		return sandboxError("WEB_READ_BINDING_CONFLICT", "原浏览身份已变化")
	}
	changed, e := tx.Exec(ctx, `UPDATE sandbox_web_reads SET dispatch_count=0,state='prepared',error_code='start_suppressed_before_call',termination_proven=true,updated_at=now() WHERE run_id=$1 AND operation_id=$2 AND dispatch_count=1 AND state='committed' AND exec_hash=$3 AND profile_digest=$4`, run.ID, run.WebRead.OperationID, hash, profile)
	if e != nil {
		return e
	}
	if changed.RowsAffected() != 1 {
		return sandboxError("WEB_READ_BINDING_CONFLICT", "原浏览外发意图已变化，不能重置")
	}
	if e = appendEvent(ctx, tx, run.ID, "web_read.send_suppressed", map[string]any{"operationId": run.WebRead.OperationID, "requestHash": hash, "profileDigest": profile, "beforeStart": true, "dispatchCount": 0}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (r *Repository) webReadFenceTx(ctx context.Context, tx pgx.Tx, run Run) (Run, error) {
	if !validWebReadBinding(run.WebRead) {
		return run, sandboxError("WEB_READ_RUN_REQUIRED", "不是固定浏览任务")
	}
	if e := projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return run, e
	}
	if e := validateBranch(ctx, tx, run.Scope, true); e != nil {
		return run, e
	}
	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return run, e
	}
	if current.Scope.ActorID != run.Scope.ActorID || current.Scope.WorkspaceID != run.Scope.WorkspaceID || current.Scope.ProjectID != run.Scope.ProjectID || current.Scope.BranchID != run.Scope.BranchID || !reflect.DeepEqual(current.WebRead, run.WebRead) || current.PlanRevision != run.PlanRevision {
		return run, sandboxError("WEB_READ_BINDING_CONFLICT", "原浏览身份或范围已变化")
	}
	return current, nil
}
func (r *Repository) WebReadDetail(ctx context.Context, run Run) (WebReadDetailV1, error) {
	out := WebReadDetailV1{RunID: run.ID, Profile: webread.Profile, PolicyVersion: webread.PolicyVersion, Trust: "untrusted-public-content", Pages: []WebReadPageV1{}, Resources: []WebReadResourceV1{}}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	run, e = r.webReadFenceTx(ctx, tx, run)
	if e != nil {
		return out, e
	}
	out.OperationID = run.WebRead.OperationID
	out.ProfileDigest = run.WebRead.ProfileDigest
	out.URLs = append([]string{}, run.WebRead.URLs...)
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT state,error_code,dispatch_count,termination_proven,pages FROM sandbox_web_reads WHERE run_id=$1`, run.ID).Scan(&out.State, &out.ErrorCode, &out.DispatchCount, &out.TerminationProven, &raw); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out.Pages) != nil {
		return out, sandboxError("WEB_READ_OUTPUT_INVALID", "来源结果结构无效")
	}
	rows, e := tx.Query(ctx, `SELECT output_slot,media_type,sha256,size FROM sandbox_web_read_artifacts WHERE run_id=$1 ORDER BY output_slot`, run.ID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var f WebReadResourceV1
		if e = rows.Scan(&f.Slot, &f.MediaType, &f.SHA256, &f.Size); e != nil {
			return out, e
		}
		f.URL = fmt.Sprintf("/api/v1/runtime/runs/%s/web-read/resources/%s", run.ID, f.Slot)
		out.Resources = append(out.Resources, f)
	}
	return out, rows.Err()
}
func webReadSlotMIME(run Run, slot string) string {
	if !validWebReadBinding(run.WebRead) {
		return ""
	}
	if slot == "report" {
		return "application/json"
	}
	for i := range run.WebRead.URLs {
		for _, v := range []struct{ kind, mime string }{{"html", "text/html; charset=utf-8"}, {"dom", "text/html; charset=utf-8"}, {"text", "text/plain; charset=utf-8"}, {"png", "image/png"}} {
			if slot == webread.Slot(i, v.kind) {
				return v.mime
			}
		}
	}
	return ""
}
func (r *Repository) WebReadArtifact(ctx context.Context, run Run, slot string) ([]byte, string, error) {
	mime := webReadSlotMIME(run, slot)
	if mime == "" {
		return nil, "", pgx.ErrNoRows
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, "", e
	}
	defer tx.Rollback(ctx)
	if _, e = r.webReadFenceTx(ctx, tx, run); e != nil {
		return nil, "", e
	}
	var state string
	if e = tx.QueryRow(ctx, `SELECT state FROM sandbox_web_reads WHERE run_id=$1`, run.ID).Scan(&state); e != nil || state != "succeeded" {
		return nil, "", pgx.ErrNoRows
	}
	var b []byte
	var sha, actual string
	var size int
	if e = tx.QueryRow(ctx, `SELECT data,sha256,media_type,size FROM sandbox_web_read_artifacts WHERE run_id=$1 AND output_slot=$2`, run.ID, slot).Scan(&b, &sha, &actual, &size); e != nil {
		return nil, "", e
	}
	if actual != mime || size != len(b) || size > webread.MaxPNGBytes || webread.Sum(b) != sha {
		return nil, "", sandboxError("WEB_READ_OUTPUT_INVALID", "资源字节或类型核验失败")
	}
	return b, mime, nil
}
func (r *Repository) publishWebRead(ctx context.Context, run Run, op webread.Operation) error {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	current, e := r.webReadFenceTx(ctx, tx, run)
	if e != nil {
		return e
	}
	if current.Control != "" || current.State != Running {
		return sandboxError("CONTROL_PENDING", "原浏览已停止结果发布")
	}
	files := []struct {
		slot, mime, sha string
		b               []byte
	}{{"report", "application/json", op.ReportSHA256, op.Report}}
	pages := []WebReadPageV1{}
	for _, p := range op.Pages {
		var meta webread.PageMetadata
		raw, _ := json.Marshal(p)
		_ = json.Unmarshal(raw, &meta)
		pages = append(pages, WebReadPageV1{PageMetadata: meta, Text: p.Text})
		files = append(files, struct {
			slot, mime, sha string
			b               []byte
		}{webread.Slot(p.Index, "html"), "text/html; charset=utf-8", p.HTMLSHA256, p.HTML}, struct {
			slot, mime, sha string
			b               []byte
		}{webread.Slot(p.Index, "dom"), "text/html; charset=utf-8", p.DOMSHA256, []byte(p.DOM)}, struct {
			slot, mime, sha string
			b               []byte
		}{webread.Slot(p.Index, "text"), "text/plain; charset=utf-8", p.TextSHA256, []byte(p.Text)}, struct {
			slot, mime, sha string
			b               []byte
		}{webread.Slot(p.Index, "png"), "image/png", p.ScreenshotSHA256, p.Screenshot})
	}
	refs := []string{}
	for _, f := range files {
		if f.mime != webReadSlotMIME(run, f.slot) || webread.Sum(f.b) != f.sha {
			return sandboxError("WEB_READ_OUTPUT_INVALID", "结果槽不符")
		}
		var old []byte
		e = tx.QueryRow(ctx, `SELECT data FROM sandbox_web_read_artifacts WHERE run_id=$1 AND output_slot=$2`, run.ID, f.slot).Scan(&old)
		if e == nil && !bytes.Equal(old, f.b) {
			return sandboxError("WEB_READ_OUTPUT_CONFLICT", "原结果不能替换")
		}
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO sandbox_web_read_artifacts(run_id,output_slot,media_type,sha256,size,data) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, run.ID, f.slot, f.mime, f.sha, len(f.b), f.b); e != nil {
			return e
		}
		refs = append(refs, "web-read:"+run.ID+"/"+f.slot)
	}
	if _, e = tx.Exec(ctx, `UPDATE sandbox_web_reads SET state='succeeded',error_code='',termination_proven=true,pages=$2,updated_at=now() WHERE run_id=$1`, run.ID, marshal(pages)); e != nil {
		return e
	}
	if e = appendEvent(ctx, tx, run.ID, "web_read.snapshot_published", map[string]any{"operationId": op.OperationID, "requestHash": op.RequestHash, "resources": refs, "trust": "untrusted-public-content", "createdTakes": 0}); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2,step=1,revision=revision+1,updated_at=now() WHERE id=$1`, run.ID, marshal(map[string]any{"text": "公开网页来源、正文及断网Chromium截图已保存；网页内容仅作低信任资料", "artifactRefs": refs})); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
