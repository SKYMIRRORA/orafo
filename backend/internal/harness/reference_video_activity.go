package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"path/filepath"
	"time"
)

func (s *ReferenceVideoLocal) gateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask) (referenceVideoBinding, error) {
	var out referenceVideoBinding
	if e := s.ready(); e != nil {
		return out, e
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	if e := validateBranch(ctx, tx, p.Scope, true); e != nil {
		return out, e
	}
	b, e := readReferenceVideoBinding(ctx, tx, p.Scope, p.ID)
	if e != nil {
		return out, e
	}
	if b.TaskID != t.ID || b.RunID != t.RunID || b.Generation != t.Generation {
		return out, referenceVideoError("REFERENCE_VIDEO_SOURCE_CHANGED", "原本地分析任务已经换代")
	}
	if e = data.ValidateReferenceVideoSourceTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, b.Admission.Request.Source, true); e != nil {
		return out, e
	}
	if b.Admission.Method != nil {
		if _, e = validateReferenceMethodSelectionTx(ctx, tx, p.Scope, b.Admission); e != nil {
			return out, e
		}
		if e = data.ValidateReferenceVideoMethodPinTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, p.Scope.ProjectID, p.Scope.BranchID, p.ID); e != nil {
			return out, e
		}
	}
	expectedRecipe := referenceVideoRecipe
	if b.Admission.Boundary != nil {
		expectedRecipe = referenceVideoBoundaryRecipe
		if _, e = validateReferenceBoundaryVersionTx(ctx, tx, p.Scope, b.Admission); e != nil {
			return out, e
		}
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID))
	if e != nil {
		return out, e
	}
	if p.Control == "pause" || t.Control == "pause" || run.Control == "pause" {
		return out, referenceVideoError("REFERENCE_VIDEO_PAUSED", "原本地分析已暂停，固定输入和已有记录保留")
	}
	if p.Control != "" || t.Control != "" || run.Control != "" || run.State.Terminal() || t.Spec.Recipe != expectedRecipe || run.ProductionTaskID != t.ID || run.ProductionGeneration != t.Generation || referenceVideoScope(run.Scope) != b.Scope || run.Scope.AllowGeneration || len(run.Scope.AllowedTools) != 0 || len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != b.Admission.Request.Source.EntityID {
		return out, referenceVideoError("REFERENCE_VIDEO_BLOCKED", "原分析已结束、受控或绑定不一致")
	}
	if s.Repo.Expired(run) || time.Since(p.CreatedAt) > time.Duration(p.Spec.Budget.MaxDurationSeconds)*time.Second {
		return out, referenceVideoError("DEADLINE_REACHED", "本次本地分析时限已到")
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, referenceVideoError("REFERENCE_VIDEO_BLOCKED", "本地分析不能消费外部Attempt")
	}
	return b, nil
}
func (s *ReferenceVideoLocal) gate(ctx context.Context, t ProductionTask) (referenceVideoBinding, error) {
	var out referenceVideoBinding
	if e := s.ready(); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT binding FROM reference_video_bindings WHERE plan_id=$1`, t.PlanID).Scan(&raw); e != nil {
		return out, e
	}
	var peek referenceVideoBinding
	if json.Unmarshal(raw, &peek) != nil {
		return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "原分析绑定不可解析")
	}
	if e = lockReferenceBoundaryParent(ctx, tx, Scope{WorkspaceID: peek.Scope.WorkspaceID, ProjectID: peek.Scope.ProjectID, BranchID: peek.Scope.BranchID, ActorID: peek.Scope.ActorID}, peek.Admission); e != nil {
		return out, e
	}
	p, e := lockProduction(ctx, tx, t.PlanID)
	if e != nil {
		return out, e
	}
	current, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, t.ID))
	if e != nil {
		return out, e
	}
	if current.RunID != t.RunID || current.Generation != t.Generation {
		return out, referenceVideoError("REFERENCE_VIDEO_BLOCKED", "原任务已换代")
	}
	out, e = s.gateTx(ctx, tx, p, current)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

type referenceVideoSpool struct {
	RequestHash   string                         `json:"requestHash"`
	ProfileDigest string                         `json:"profileDigest"`
	Analysis      media.ReferenceVideoAnalysisV1 `json:"analysis"`
	PNGs          [][]byte                       `json:"pngs"`
}

func referenceVideoOutput(out media.ReferenceVideoAnalysisV1, b referenceVideoBinding) error {
	if string(marshal(out.Request)) != string(marshal(b.Admission.Request)) || out.Profile.Digest != b.Admission.ExpectedProfileDigest {
		return referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "分析原件与固定请求不一致")
	}
	return media.ValidateReferenceVideoEvidence(out)
}
func (a *Activities) readReferenceVideoSpool(b referenceVideoBinding) (media.ReferenceVideoAnalysisV1, bool, error) {
	var out media.ReferenceVideoAnalysisV1
	file := filepath.Join(a.SpoolRoot, "reference-video-"+b.RunID+".json")
	stat, e := os.Stat(file)
	if errors.Is(e, os.ErrNotExist) {
		return out, false, nil
	}
	if e != nil {
		return out, false, e
	}
	if stat.Size() > 96<<20 {
		return out, false, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析缓存超出上限")
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		return out, false, e
	}
	var v referenceVideoSpool
	if json.Unmarshal(raw, &v) != nil || len(v.PNGs) != len(v.Analysis.Segments) || v.RequestHash != imageHash(marshal(b.Admission.Request)) || v.ProfileDigest != b.Admission.ExpectedProfileDigest {
		return out, false, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析缓存身份不可核验")
	}
	for i := range v.PNGs {
		v.Analysis.Segments[i].Evidence.PNG = v.PNGs[i]
	}
	if e = referenceVideoOutput(v.Analysis, b); e != nil {
		return out, false, e
	}
	return v.Analysis, true, nil
}
func (a *Activities) saveReferenceVideoSpool(b referenceVideoBinding, out media.ReferenceVideoAnalysisV1) error {
	if a.SpoolRoot == "" {
		return referenceVideoError("DEPENDENCY_UNAVAILABLE", "本地分析缓存未配置")
	}
	if e := referenceVideoOutput(out, b); e != nil {
		return e
	}
	old, found, e := a.readReferenceVideoSpool(b)
	if e != nil {
		return e
	}
	if found {
		if old.Digest != out.Digest {
			return referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析输出不同，未覆盖原件")
		}
		return nil
	}
	v := referenceVideoSpool{RequestHash: imageHash(marshal(b.Admission.Request)), ProfileDigest: b.Admission.ExpectedProfileDigest, Analysis: out}
	for _, seg := range out.Segments {
		v.PNGs = append(v.PNGs, seg.Evidence.PNG)
	}
	if e = os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(a.SpoolRoot, "reference-atomic-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(marshal(v)); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	// Link is an atomic create-if-absent. Concurrent Activity retries cannot
	// replace a different original spool even when both observed absence.
	if e = os.Link(f.Name(), filepath.Join(a.SpoolRoot, "reference-video-"+b.RunID+".json")); e != nil {
		old, found, readErr := a.readReferenceVideoSpool(b)
		if readErr == nil && found && old.Digest == out.Digest {
			return nil
		}
		return e
	}
	return nil
}
func referenceVideoPaused(e error) bool {
	var re *RuntimeError
	return errors.As(e, &re) && re.Code == "REFERENCE_VIDEO_PAUSED"
}
func (a *Activities) executeReferenceVideoLocal(ctx context.Context, t ProductionTask, run Run) (ProductionTick, error) {
	if a.ReferenceVideoLocal == nil || a.SpoolRoot == "" {
		return ProductionTick{}, referenceVideoError("DEPENDENCY_UNAVAILABLE", "本地视频分析依赖未配置")
	}
	fail := func(e error) (ProductionTick, error) {
		if referenceVideoPaused(e) {
			return ProductionTick{}, nil
		}
		if !productVisualSemanticError(e) {
			return ProductionTick{}, e
		}
		return a.settleReferenceVideo(ctx, t, nil, e)
	}
	b, e := a.ReferenceVideoLocal.gate(ctx, t)
	if e != nil {
		return fail(e)
	}
	profile, e := media.ReferenceVideoExecutionProfile(ctx)
	if e != nil {
		return fail(e)
	}
	if profile.Digest != b.Admission.ExpectedProfileDigest {
		return fail(referenceVideoError("REFERENCE_VIDEO_PROFILE_CHANGED", "原本地工具环境已经变化"))
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		return ProductionTick{}, e
	}
	out, found, e := a.readReferenceVideoSpool(b)
	if e != nil {
		return fail(e)
	}
	if !found {
		work, cancel := context.WithCancel(ctx)
		stopped := make(chan struct{})
		blocked := make(chan error, 1)
		go func() {
			defer close(stopped)
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-work.Done():
					return
				case <-ticker.C:
					if _, err := a.ReferenceVideoLocal.gate(work, t); err != nil {
						if work.Err() != nil {
							return
						} // Normal Activity cleanup is not a revoked authority.
						blocked <- err
						cancel()
						return
					}
				}
			}
		}()
		out, e = media.AnalyzeReferenceVideoAsset(work, a.ReferenceVideoLocal.Store, a.ReferenceVideoLocal.Assets, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, b.Admission.Request)
		cancel()
		<-stopped
		select {
		case reason := <-blocked:
			return fail(reason)
		default:
		}
		if e != nil {
			if ctx.Err() != nil {
				return ProductionTick{}, ctx.Err()
			}
			return fail(e)
		}
		if e = a.saveReferenceVideoSpool(b, out); e != nil {
			return ProductionTick{}, e
		}
	}
	return a.settleReferenceVideo(ctx, t, &out, nil)
}
func (a *Activities) settleReferenceVideo(ctx context.Context, t ProductionTask, result *media.ReferenceVideoAnalysisV1, failure error) (ProductionTick, error) {
	out := ProductionTick{Done: true}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, t.PlanID)
	if e != nil {
		return out, e
	}
	var recorded string
	e = tx.QueryRow(ctx, `SELECT run_id FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&recorded)
	if e == nil {
		if recorded != t.RunID {
			return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析产物Run不一致")
		}
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	current, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 FOR UPDATE`, t.ID))
	if e != nil {
		return out, e
	}
	if current.RunID != t.RunID || current.Generation != t.Generation {
		return out, referenceVideoError("REFERENCE_VIDEO_BLOCKED", "原本地分析任务已换代")
	}
	b, gateErr := a.ReferenceVideoLocal.gateTx(ctx, tx, p, current)
	if referenceVideoPaused(gateErr) {
		return ProductionTick{}, nil
	}
	if gateErr != nil {
		if !productVisualSemanticError(gateErr) {
			return out, gateErr
		}
		failure = gateErr
		result = nil
	}
	artifact := ProductionArtifact{ID: uuid.NewString(), Kind: referenceVideoRecipe, SourceRevision: t.Frozen.ObjectRevision, Disposition: "delivered", Refs: []string{}, Report: map[string]any{"execution": "deterministic_local_video_analysis", "modelCalls": 0, "humanContentConfirmed": false}}
	state := Failed
	taskState := "failed"
	reason := ""
	if failure != nil {
		reason = failure.Error()
		var de *domain.Error
		if errors.As(failure, &de) {
			reason = de.Code + ": " + de.Message
		}
		artifact.Report["error"] = reason
	} else if result == nil {
		return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "本地结果缺失")
	}
	if result != nil {
		if e = referenceVideoOutput(*result, b); e != nil {
			return out, e
		}
		canonical := string(marshal(result))
		total := int64(len(canonical))
		for _, seg := range result.Segments {
			total += seg.Evidence.PNGBytes
		}
		if total > b.Admission.Request.Budget.MaxOutputBytes {
			return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "本地结果超出冻结输出预算")
		}
		if _, e = tx.Exec(ctx, `INSERT INTO reference_video_results(plan_id,run_id,canonical_result,result_hash,total_bytes) VALUES($1,$2,$3,$4,$5)`, p.ID, t.RunID, canonical, imageHash([]byte(canonical)), total); e != nil {
			return out, e
		}
		for i, seg := range result.Segments {
			if _, e = tx.Exec(ctx, `INSERT INTO reference_video_frames(plan_id,frame_index,sha256,size,png) VALUES($1,$2,$3,$4,$5)`, p.ID, i, seg.Evidence.PNGSHA256, seg.Evidence.PNGBytes, seg.Evidence.PNG); e != nil {
				return out, e
			}
		}
		artifact.Report["analysisDigest"] = result.Digest
		artifact.Report["frameManifestDigest"] = result.FrameManifestDigest
		artifact.Report["resultHash"] = imageHash([]byte(canonical))
		artifact.Report["frameCount"] = len(result.Segments)
		artifact.Checks = []string{"authorized_fixed_source", "real_pts_three_pass_rgb", "png_bytes_sha", "algorithm_candidates_not_human_confirmed"}
		artifact.ContractPassed = true
		artifact.Disposition = "accepted"
		state = Succeeded
		taskState = "accepted"
	}
	if p.Control == "cancel" || current.Control == "cancel" {
		state = Cancelled
		taskState = "cancelled"
	}
	if e = insertProductionArtifact(ctx, tx, t, artifact); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state=$2,reason=$3,revision=revision+1,updated_at=now() WHERE id=$1`, t.ID, taskState, reason); e != nil {
		return out, e
	}
	if e = productionRunState(ctx, tx, t.RunID, state, reason); e != nil {
		return out, e
	}
	localResult := productionResult([]string{})
	if !artifact.ContractPassed {
		localResult.Outcome = "confirmed_failed"
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, t.RunID, marshal(localResult)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func guardReferenceVideoInput(p ProductionPlan, in ProductionInput) error {
	for _, t := range p.Spec.Tasks {
		if (t.Recipe == referenceVideoRecipe || t.Recipe == referenceVideoBoundaryRecipe) && in.Kind != "pause" && in.Kind != "resume" && in.Kind != "cancel" {
			return referenceVideoError("REFERENCE_VIDEO_INPUT_REQUIRED", "固定视频分析仅接受暂停、继续或结束；新范围需明确建立新请求")
		}
	}
	return nil
}
