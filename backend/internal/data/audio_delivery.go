package data

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type AudioDeliveryTargets struct {
	IntegratedLUFS  *float64 `json:"integratedLufs"`
	ToleranceLU     *float64 `json:"toleranceLu"`
	MaxTruePeakDBTP *float64 `json:"maxTruePeakDbtp"`
}
type AudioDeliveryRequest struct {
	ID                    string                            `json:"id"`
	ActorID               string                            `json:"actorId"`
	WorkspaceID           string                            `json:"workspaceId"`
	BranchID              string                            `json:"branchId"`
	ExpectedPlanDigest    string                            `json:"expectedPlanDigest"`
	ExpectedProfileDigest string                            `json:"expectedProfileDigest"`
	ProjectRevision       int64                             `json:"projectRevision"`
	BranchHeadRevision    int64                             `json:"branchHeadRevision"`
	TimelineRevision      int64                             `json:"timelineRevision"`
	Targets               AudioDeliveryTargets              `json:"targets"`
	TargetSource          *domain.AudioDeliveryTargetSource `json:"targetSource,omitempty"`
}
type AudioDeliveryCancelRequest struct {
	ActorID            string `json:"actorId"`
	WorkspaceID        string `json:"workspaceId"`
	ExpectedPlanDigest string `json:"expectedPlanDigest"`
}
type StoredAudioRenderOptionsV1 struct {
	Kind            string                   `json:"kind"`
	SchemaVersion   int                      `json:"schemaVersion"`
	Mode            string                   `json:"mode"`
	RequestIdentity AudioDeliveryRequest     `json:"requestIdentity"`
	RenderPlan      domain.AudioRenderPlanV1 `json:"renderPlan"`
}
type AudioDeliveryReceipt struct {
	Kind               string                     `json:"kind"`
	SchemaVersion      int                        `json:"schemaVersion"`
	ID                 string                     `json:"id"`
	Status             string                     `json:"status"`
	ActorID            string                     `json:"actorId"`
	WorkspaceID        string                     `json:"workspaceId"`
	ProjectID          string                     `json:"projectId"`
	BranchID           string                     `json:"branchId"`
	SnapshotRevision   int64                      `json:"snapshotRevision"`
	BranchHeadRevision int64                      `json:"branchHeadRevision"`
	TimelineRevision   int64                      `json:"timelineRevision"`
	SnapshotDigest     string                     `json:"snapshotDigest"`
	PlanDigest         string                     `json:"planDigest"`
	ProfileDigest      string                     `json:"profileDigest"`
	Request            AudioDeliveryRequest       `json:"request"`
	Output             domain.AudioRenderOutputV1 `json:"output"`
	StatusURL          string                     `json:"statusUrl"`
	Error              string                     `json:"error"`
	CreatedAt          string                     `json:"createdAt"`
	UpdatedAt          string                     `json:"updatedAt"`
	Report             json.RawMessage            `json:"report"`
	TargetCheck        AudioDeliveryTargetCheck   `json:"targetCheck"`
	AssetID            string                     `json:"assetId,omitempty"`
	URL                string                     `json:"url,omitempty"`
}

// UUID spelling is part of the durable request contract. PostgreSQL normalizes
// UUID inputs, so aliases must never acquire independent admission locks.
func ValidAudioDeliveryID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}
func audioDeliveryLockKey(id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", domain.E("invalid_argument", "音频请求身份无效")
	}
	return "orafo:audio-render:" + parsed.String(), nil
}
func ValidateAudioDeliveryTargets(t AudioDeliveryTargets) error {
	if (t.IntegratedLUFS == nil) != (t.ToleranceLU == nil) {
		return domain.E("invalid_argument", "目标响度与容差须同时配置或同时留空")
	}
	for _, v := range []struct {
		p      *float64
		lo, hi float64
	}{{t.IntegratedLUFS, -70, 0}, {t.ToleranceLU, 0, 10}, {t.MaxTruePeakDBTP, -20, 0}} {
		if v.p != nil && (math.IsNaN(*v.p) || math.IsInf(*v.p, 0) || *v.p < v.lo || *v.p > v.hi) {
			return domain.E("invalid_argument", "音频检查目标超出支持范围或不是有限数值")
		}
	}
	return nil
}
func ValidateAudioDeliveryRequest(p Principal, r AudioDeliveryRequest) error {
	for _, id := range []string{r.ID, r.ActorID, r.WorkspaceID, r.BranchID} {
		if !ValidAudioDeliveryID(id) {
			return domain.E("invalid_argument", "音频导出必须使用完整固定 UUID 身份")
		}
	}
	if r.ActorID != p.UserID || r.WorkspaceID != p.WorkspaceID {
		return domain.E("scope_mismatch", "音频导出账户或工作区已变化")
	}
	if !domain.ValidSHA256(r.ExpectedPlanDigest) || !domain.ValidSHA256(r.ExpectedProfileDigest) {
		return domain.E("invalid_argument", "音频计划和执行环境摘要必须完整")
	}
	for _, rev := range []int64{r.ProjectRevision, r.BranchHeadRevision, r.TimelineRevision} {
		if rev < 1 || rev > 9007199254740991 {
			return domain.E("invalid_argument", "音频导出修订无效")
		}
	}
	if r.TargetSource != nil && (!ValidAudioDeliveryID(r.TargetSource.BriefID) || !ValidAudioDeliveryID(r.TargetSource.RequirementID)) {
		return domain.E("invalid_argument", "音频简报来源必须使用规范UUID")
	}
	if e := ValidateAudioDeliveryTargetSource(r.TargetSource); e != nil {
		return e
	}
	return ValidateAudioDeliveryTargets(r.Targets)
}
func audioDeliveryPrincipal(p Principal, write bool) error {
	if !ValidAudioDeliveryID(p.UserID) || !ValidAudioDeliveryID(p.WorkspaceID) || (p.TokenScope != "" && p.TokenScope != "read" && p.TokenScope != "write") || write && !CanEdit(p) {
		return domain.E("forbidden", "当前凭据没有音频成品权限")
	}
	return nil
}
func audioDeliveryRequestHash(r AudioDeliveryRequest) string {
	// PostgreSQL JSONB and JavaScript both canonicalize negative zero to zero.
	// Keep semantic retries stable without modifying the caller's target values.
	for _, dst := range []**float64{&r.Targets.IntegratedLUFS, &r.Targets.ToleranceLU, &r.Targets.MaxTruePeakDBTP} {
		if *dst != nil {
			v := **dst
			if v == 0 {
				v = 0
			}
			*dst = &v
		}
	}
	return domain.RenderDigest(r)
}
func validateStoredAudioDelivery(snap domain.Snapshot, opt StoredAudioRenderOptionsV1) error {
	r, plan := opt.RequestIdentity, opt.RenderPlan
	digest, e := domain.RenderSnapshotDigest(snap)
	if !ValidAudioDeliveryID(plan.Scope.ProjectID) || !ValidAudioDeliveryID(plan.Scope.WorkspaceID) || !ValidAudioDeliveryID(plan.Scope.BranchID) || !ValidAudioDeliveryID(plan.Scope.TimelineID) || opt.Kind != domain.AudioRenderKindV1 || opt.SchemaVersion != 1 || opt.Mode != "final" || e != nil || domain.ValidateAudioRenderPlanV1(plan) != nil || plan.Scope.SnapshotDigest != digest || ValidateAudioDeliveryRequest(Principal{UserID: r.ActorID, WorkspaceID: r.WorkspaceID}, r) != nil || r.BranchID != plan.Scope.BranchID || r.WorkspaceID != plan.Scope.WorkspaceID || r.ExpectedPlanDigest != plan.PlanDigest || r.ExpectedProfileDigest != plan.ExecutionProfile.Digest || r.ProjectRevision != plan.Scope.ProjectRevision || r.BranchHeadRevision != plan.Scope.BranchHeadRevision || r.TimelineRevision != plan.Scope.TimelineRevision || snap.Project.ID != plan.Scope.ProjectID || snap.Project.BranchID != plan.Scope.BranchID || snap.Project.WorkspaceID != plan.Scope.WorkspaceID || snap.Project.Revision != plan.Scope.ProjectRevision {
		return domain.E("audio_render_unavailable", "原音频导出固定身份无法完整核验")
	}
	return nil
}

// Queries by global id so that an existing foreign/legacy export can never be
// rebound. Public reads mask identity mismatches; admission reports a conflict.
func readAudioDelivery(ctx context.Context, q ProjectProductionQuery, p Principal, project, id string, conflict bool) (*AudioDeliveryReceipt, error) {
	var actor, workspace, storedProject, state, requestHash, assetID, errorText string
	var options, snapshotBytes, report []byte
	var created, updated time.Time
	e := q.QueryRow(ctx, `SELECT actor_id::text,workspace_id::text,project_id::text,state,request_hash,options,snapshot,COALESCE(asset_id::text,''),error,COALESCE(report,'{}'::jsonb),created_at,updated_at FROM media_exports WHERE id=$1`, id).Scan(&actor, &workspace, &storedProject, &state, &requestHash, &options, &snapshotBytes, &assetID, &errorText, &report, &created, &updated)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	mismatch := func() (*AudioDeliveryReceipt, error) {
		if conflict {
			return nil, domain.E("idempotency_conflict", "导出身份已属于其他账户、项目或输出类型")
		}
		return nil, domain.E("not_found", "未找到此账户的音频成品记录")
	}
	if actor != p.UserID || workspace != p.WorkspaceID || storedProject != project {
		return mismatch()
	}
	var opt StoredAudioRenderOptionsV1
	var snap domain.Snapshot
	if json.Unmarshal(options, &opt) != nil || opt.Kind != domain.AudioRenderKindV1 || opt.SchemaVersion != 1 {
		return mismatch()
	}
	if json.Unmarshal(snapshotBytes, &snap) != nil || validateStoredAudioDelivery(snap, opt) != nil || opt.RequestIdentity.ID != id || opt.RequestIdentity.ActorID != actor || opt.RequestIdentity.WorkspaceID != workspace || opt.RenderPlan.Scope.ProjectID != project || requestHash != audioDeliveryRequestHash(opt.RequestIdentity) {
		return nil, domain.E("audio_render_unavailable", "原音频导出记录无法完整核验")
	}
	switch state {
	case "queued", "running", "succeeded", "failed", "cancelled":
	default:
		return nil, domain.E("audio_render_unavailable", "音频成品状态无效")
	}
	plan := opt.RenderPlan
	out := &AudioDeliveryReceipt{Kind: domain.AudioRenderKindV1, SchemaVersion: 1, ID: id, Status: state, ActorID: actor, WorkspaceID: workspace, ProjectID: project, BranchID: plan.Scope.BranchID, SnapshotRevision: plan.Scope.ProjectRevision, BranchHeadRevision: plan.Scope.BranchHeadRevision, TimelineRevision: plan.Scope.TimelineRevision, SnapshotDigest: plan.Scope.SnapshotDigest, PlanDigest: plan.PlanDigest, ProfileDigest: plan.ExecutionProfile.Digest, Request: opt.RequestIdentity, Output: plan.Output, StatusURL: "/api/v1/projects/" + project + "/audio-renders/" + id, Error: errorText, CreatedAt: created.UTC().Format(time.RFC3339Nano), UpdatedAt: updated.UTC().Format(time.RFC3339Nano), Report: nil}
	if state == "succeeded" {
		if !ValidAudioDeliveryID(assetID) || !json.Valid(report) || string(report) == "{}" || string(report) == "null" {
			return nil, domain.E("audio_render_unavailable", "成功音频尚无完整输出证明")
		}
		var assetSHA, mime string
		var assetSize, duration int64
		var width, height int
		e = q.QueryRow(ctx, `SELECT sha256,size,mime_type,duration_ms,COALESCE(width,0),COALESCE(height,0) FROM assets WHERE id=$1 AND project_id=$2 AND workspace_id=$3`, assetID, project, workspace).Scan(&assetSHA, &assetSize, &mime, &duration, &width, &height)
		if e != nil || mime != "audio/wav" || duration != plan.Output.ProgramDurationTick || width != 0 || height != 0 || ValidateAudioDeliveryReportV1(plan, report, assetSHA, assetSize) != nil {
			return nil, domain.E("audio_render_unavailable", "成功音频的资产与测量证明无法完整核验")
		}
		out.AssetID = assetID
		out.URL = "/api/v1/assets/" + assetID + "/file"
		out.Report = json.RawMessage(report)
	}
	out.TargetCheck = CheckAudioDeliveryTargets(out.Request.Targets, state, out.Report)
	return out, nil
}
func (s *Store) AudioDelivery(ctx context.Context, p Principal, project, id string) (AudioDeliveryReceipt, error) {
	var zero AudioDeliveryReceipt
	if !ValidAudioDeliveryID(project) || !ValidAudioDeliveryID(id) {
		return zero, domain.E("invalid_argument", "音频成品身份无效")
	}
	if e := audioDeliveryPrincipal(p, false); e != nil {
		return zero, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return zero, e
	}
	out, e := readAudioDelivery(ctx, s.Pool, p, project, id, false)
	if e != nil {
		return zero, e
	}
	if out == nil {
		if e = readAudioDeliveryRejection(ctx, s.Pool, p, project, id, nil, false); e != nil {
			return zero, e
		}
		return zero, domain.E("not_found", "暂未找到原音频导出记录，请保留请求身份")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return zero, e
	}
	return *out, nil
}
func (s *Store) FindAudioDeliveryRequest(ctx context.Context, p Principal, project string, r AudioDeliveryRequest) (*AudioDeliveryReceipt, error) {
	if !ValidAudioDeliveryID(project) {
		return nil, domain.E("invalid_argument", "音频项目身份必须使用规范UUID")
	}
	if e := ValidateAudioDeliveryRequest(p, r); e != nil {
		return nil, e
	}
	if e := audioDeliveryPrincipal(p, true); e != nil {
		return nil, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	out, e := readAudioDelivery(ctx, s.Pool, p, project, r.ID, true)
	if e != nil {
		return nil, e
	}
	if out != nil && audioDeliveryRequestHash(out.Request) != audioDeliveryRequestHash(r) {
		return nil, domain.E("idempotency_conflict", "同一音频导出身份的原请求不同")
	}
	if out == nil {
		if e = readAudioDeliveryRejection(ctx, s.Pool, p, project, r.ID, &r, true); e != nil {
			return nil, e
		}
	}
	return out, s.CheckProject(ctx, p, project)
}

// The caller compiles with authorized source facts and checks snapshot intent.
// This transaction independently fences identity, full snapshot and revisions.
func (s *Store) AcceptAudioDelivery(ctx context.Context, p Principal, snap domain.Snapshot, plan domain.AudioRenderPlanV1, r AudioDeliveryRequest) (AudioDeliveryReceipt, error) {
	return s.acceptAudioDelivery(ctx, p, snap, plan, r, nil)
}

func (s *Store) acceptAudioDelivery(ctx context.Context, p Principal, snap domain.Snapshot, plan domain.AudioRenderPlanV1, r AudioDeliveryRequest, interview *interviewAudioBridge) (AudioDeliveryReceipt, error) {
	var zero AudioDeliveryReceipt
	if e := audioDeliveryPrincipal(p, true); e != nil {
		return zero, e
	}
	if e := ValidateAudioDeliveryRequest(p, r); e != nil {
		return zero, e
	}
	opt := StoredAudioRenderOptionsV1{Kind: domain.AudioRenderKindV1, SchemaVersion: 1, Mode: "final", RequestIdentity: r, RenderPlan: plan}
	if e := validateStoredAudioDelivery(snap, opt); e != nil {
		return zero, domain.E("audio_render_changed", "计划、环境或固定修订与原请求不一致")
	}
	ctx, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	if interview != nil {
		if e = interview.lock(ctx, tx, p, plan.Scope.ProjectID); e != nil {
			return zero, e
		}
	}
	lockKey, e := audioDeliveryLockKey(r.ID)
	if e != nil {
		return zero, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lockKey); e != nil {
		return zero, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return zero, domain.E("forbidden", "音频导出接纳前编辑权限已失效")
	}
	prior, e := readAudioDelivery(ctx, tx, p, plan.Scope.ProjectID, r.ID, true)
	if e != nil {
		return zero, e
	}
	if prior != nil {
		if interview != nil {
			if e = interview.verifyReplay(ctx, tx, *prior); e != nil {
				return zero, e
			}
		}
		if audioDeliveryRequestHash(prior.Request) != audioDeliveryRequestHash(r) {
			return zero, domain.E("idempotency_conflict", "同一音频导出身份的原请求不同")
		}
		return *prior, nil
	}
	if e = readAudioDeliveryRejection(ctx, tx, p, plan.Scope.ProjectID, r.ID, &r, true); e != nil {
		return zero, e
	}
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, plan.Scope.ProjectID); e != nil {
		return zero, e
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT revision FROM branches WHERE id=$1 AND project_id=$2 FOR SHARE`, plan.Scope.BranchID, plan.Scope.ProjectID).Scan(&revision); e != nil {
		return zero, e
	}
	if revision != plan.Scope.BranchHeadRevision {
		return zero, domain.E("audio_render_changed", "方案已变化，未创建音频成品任务")
	}
	fresh, e := snapshot(ctx, tx, plan.Scope.ProjectID, plan.Scope.BranchID)
	if e != nil {
		return zero, e
	}
	digest, e := domain.RenderSnapshotDigest(fresh)
	if e != nil || digest != plan.Scope.SnapshotDigest {
		return zero, domain.E("audio_render_changed", "作品已变化，未创建音频成品任务")
	}
	if e = ValidateAudioDeliveryBriefTargetsTx(ctx, tx, plan.Scope.ProjectID, plan.Scope.BranchID, r.Targets, r.TargetSource); e != nil {
		return zero, e
	}
	if interview != nil {
		if e = interview.bind(ctx, tx, p, plan.Scope.ProjectID); e != nil {
			return zero, e
		}
	}
	sb, e := json.Marshal(snap)
	if e != nil {
		return zero, e
	}
	ob, e := json.Marshal(opt)
	if e != nil {
		return zero, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) VALUES($1,$2,$3,$4,$5,$6,$7,'queued') ON CONFLICT(id) DO NOTHING`, r.ID, p.WorkspaceID, plan.Scope.ProjectID, p.UserID, audioDeliveryRequestHash(r), sb, ob)
	if e != nil {
		return zero, e
	}
	accepted, e := readAudioDelivery(ctx, tx, p, plan.Scope.ProjectID, r.ID, true)
	if e != nil {
		return zero, e
	}
	if accepted == nil || audioDeliveryRequestHash(accepted.Request) != audioDeliveryRequestHash(r) {
		return zero, domain.E("idempotency_conflict", "导出身份已用于另一份固定请求")
	}
	if e = tx.Commit(ctx); e != nil {
		return zero, e
	}
	return *accepted, nil
}
func (s *Store) CancelAudioDelivery(ctx context.Context, p Principal, project, id string, r AudioDeliveryCancelRequest) (AudioDeliveryReceipt, error) {
	var zero AudioDeliveryReceipt
	if e := audioDeliveryPrincipal(p, true); e != nil {
		return zero, e
	}
	if !ValidAudioDeliveryID(project) || !ValidAudioDeliveryID(id) || !domain.ValidSHA256(r.ExpectedPlanDigest) {
		return zero, domain.E("invalid_argument", "取消需要完整原音频身份")
	}
	if !ValidAudioDeliveryID(r.ActorID) || !ValidAudioDeliveryID(r.WorkspaceID) {
		return zero, domain.E("invalid_argument", "取消主体必须使用规范UUID")
	}
	if r.ActorID != p.UserID || r.WorkspaceID != p.WorkspaceID {
		return zero, domain.E("scope_mismatch", "取消账户或工作区已变化")
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	var role string
	e = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF m`, project, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return zero, domain.E("forbidden", "取消前当前项目编辑权限已失效")
	}
	var locked string
	e = tx.QueryRow(ctx, `SELECT id::text FROM media_exports WHERE id=$1 FOR UPDATE`, id).Scan(&locked)
	if errors.Is(e, pgx.ErrNoRows) {
		if e = readAudioDeliveryRejection(ctx, tx, p, project, id, nil, false); e != nil {
			return zero, e
		}
		return zero, domain.E("not_found", "暂未找到原音频导出记录")
	}
	if e != nil {
		return zero, e
	}
	prior, e := readAudioDelivery(ctx, tx, p, project, id, false)
	if e != nil {
		return zero, e
	}
	if prior == nil {
		return zero, domain.E("not_found", "暂未找到原音频导出记录")
	}
	if prior.PlanDigest != r.ExpectedPlanDigest {
		return zero, domain.E("idempotency_conflict", "取消请求与原音频计划不一致")
	}
	if prior.Status == "queued" || prior.Status == "running" {
		_, e = tx.Exec(ctx, `UPDATE media_exports SET state='cancelled',error='',report=COALESCE(report,'{}'::jsonb)||jsonb_build_object('cancelRequested',true,'cancelledBy',$2::text),updated_at=now() WHERE id=$1 AND state IN ('queued','running')`, id, p.UserID)
		if e != nil {
			return zero, e
		}
	}
	out, e := readAudioDelivery(ctx, tx, p, project, id, false)
	if e != nil {
		return zero, e
	}
	if e = tx.Commit(ctx); e != nil {
		return zero, e
	}
	return *out, nil
}
