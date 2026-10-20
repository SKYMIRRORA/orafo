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

type referenceBoundarySpool struct {
	RequestHash string                          `json:"requestHash"`
	Selection   media.ReferenceVideoSelectionV1 `json:"selection"`
	PNGs        [][]byte                        `json:"pngs"`
}

func (a *Activities) boundaryOriginal(ctx context.Context, b referenceVideoBinding) (*media.ReferenceVideoAnalysisV1, error) {
	in := b.Admission.Boundary
	if in == nil {
		return nil, referenceVideoError("REFERENCE_VIDEO_INVALID", "人工边界绑定缺失")
	}
	scope := Scope{WorkspaceID: b.Scope.WorkspaceID, ProjectID: b.Scope.ProjectID, BranchID: b.Scope.BranchID, ActorID: b.Scope.ActorID}
	parent, e := readReferenceVideoBinding(ctx, a.Repo.Pool, scope, in.AnalysisID)
	if e != nil {
		return nil, e
	}
	prior, _, e := readReferenceVideoResult(ctx, a.Repo.Pool, in.AnalysisID, parent.RunID, true)
	if e != nil {
		return nil, e
	}
	if prior == nil {
		return nil, referenceVideoError("REFERENCE_VIDEO_NOT_READY", "原分析结果不可读取")
	}
	return prior, nil
}
func (a *Activities) readBoundarySpool(b referenceVideoBinding, prior media.ReferenceVideoAnalysisV1) (media.ReferenceVideoSelectionV1, bool, error) {
	var out media.ReferenceVideoSelectionV1
	file := filepath.Join(a.SpoolRoot, "reference-boundary-"+b.RunID+".json")
	st, e := os.Stat(file)
	if errors.Is(e, os.ErrNotExist) {
		return out, false, nil
	}
	if e != nil {
		return out, false, e
	}
	if st.Size() > 96<<20 {
		return out, false, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原边界缓存超限")
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		return out, false, e
	}
	var v referenceBoundarySpool
	if json.Unmarshal(raw, &v) != nil || v.RequestHash != imageHash(marshal(b.Admission)) || len(v.PNGs) != len(v.Selection.Segments) || string(marshal(v.Selection.Request)) != string(marshal(b.Admission.Boundary.Selection)) {
		return out, false, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原人工边界缓存身份不一致")
	}
	for i := range v.PNGs {
		v.Selection.Segments[i].Evidence.PNG = v.PNGs[i]
	}
	if e = media.ValidateReferenceVideoSelectionEvidence(prior, v.Selection); e != nil {
		return out, false, e
	}
	return v.Selection, true, nil
}
func (a *Activities) saveBoundarySpool(b referenceVideoBinding, prior media.ReferenceVideoAnalysisV1, v media.ReferenceVideoSelectionV1) error {
	if a.SpoolRoot == "" {
		return referenceVideoError("DEPENDENCY_UNAVAILABLE", "原边界缓存未配置")
	}
	if e := media.ValidateReferenceVideoSelectionEvidence(prior, v); e != nil {
		return e
	}
	if old, ok, e := a.readBoundarySpool(b, prior); e != nil {
		return e
	} else if ok {
		if old.Digest != v.Digest {
			return referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原输出不同，未覆盖")
		}
		return nil
	}
	spool := referenceBoundarySpool{RequestHash: imageHash(marshal(b.Admission)), Selection: v, PNGs: [][]byte{}}
	for _, s := range v.Segments {
		spool.PNGs = append(spool.PNGs, s.Evidence.PNG)
	}
	if e := os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(a.SpoolRoot, "reference-boundary-atomic-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(marshal(spool)); e != nil {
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
	if e = os.Link(f.Name(), filepath.Join(a.SpoolRoot, "reference-boundary-"+b.RunID+".json")); e != nil {
		old, ok, readErr := a.readBoundarySpool(b, prior)
		if readErr == nil && ok && old.Digest == v.Digest {
			return nil
		}
		return e
	}
	return nil
}
func (a *Activities) executeReferenceBoundaryLocal(ctx context.Context, t ProductionTask, run Run) (ProductionTick, error) {
	if a.ReferenceVideoLocal == nil || a.SpoolRoot == "" {
		return ProductionTick{}, referenceVideoError("DEPENDENCY_UNAVAILABLE", "原视频本地处理未配置")
	}
	fail := func(e error) (ProductionTick, error) {
		if referenceVideoPaused(e) {
			return ProductionTick{}, nil
		}
		if !productVisualSemanticError(e) {
			return ProductionTick{}, e
		}
		return a.settleReferenceBoundary(ctx, t, nil, e)
	}
	b, e := a.ReferenceVideoLocal.gate(ctx, t)
	if e != nil {
		return fail(e)
	}
	prior, e := a.boundaryOriginal(ctx, b)
	if e != nil {
		return fail(e)
	}
	profile, e := media.ReferenceVideoExecutionProfile(ctx)
	if e != nil {
		return fail(e)
	}
	if profile.Digest != b.Admission.ExpectedProfileDigest {
		return fail(referenceVideoError("REFERENCE_VIDEO_PROFILE_CHANGED", "原本地环境已经改变"))
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		return ProductionTick{}, e
	}
	out, found, e := a.readBoundarySpool(b, *prior)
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
						}
						blocked <- err
						cancel()
						return
					}
				}
			}
		}()
		out, e = media.ReextractReferenceVideoAsset(work, a.ReferenceVideoLocal.Store, a.ReferenceVideoLocal.Assets, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, *prior, b.Admission.Boundary.Selection)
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
		if e = a.saveBoundarySpool(b, *prior, out); e != nil {
			return ProductionTick{}, e
		}
	}
	return a.settleReferenceBoundary(ctx, t, &out, nil)
}
func boundaryReviewSegments(op string, v media.ReferenceVideoSelectionV1) []domain.ReferenceVideoReviewSegmentV1 {
	out := make([]domain.ReferenceVideoReviewSegmentV1, len(v.Segments))
	for i, s := range v.Segments {
		e := s.Evidence
		out[i] = domain.ReferenceVideoReviewSegmentV1{StartPTS: s.StartPTS, EndPTS: s.EndPTS, Origin: s.Origin, Evidence: domain.ReferenceVideoFramePinV1{OperationID: op, SegmentIndex: i, RequestedBoundaryPTS: e.RequestedBoundaryPTS, FrameIndex: e.FrameIndex, ActualFramePTS: e.ActualFramePTS, RGBSHA256: e.RGBSHA256, PNGSHA256: e.PNGSHA256, PNGBytes: e.PNGBytes}}
	}
	return out
}
func (a *Activities) settleReferenceBoundary(ctx context.Context, t ProductionTask, result *media.ReferenceVideoSelectionV1, failure error) (ProductionTick, error) {
	out := ProductionTick{Done: true}
	tx, e := a.Repo.Pool.Begin(ctx)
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
		return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "原绑定不可读取")
	}
	scope := Scope{WorkspaceID: peek.Scope.WorkspaceID, ProjectID: peek.Scope.ProjectID, BranchID: peek.Scope.BranchID, ActorID: peek.Scope.ActorID}
	if e = lockReferenceBoundaryParent(ctx, tx, scope, peek.Admission); e != nil {
		return out, e
	}
	p, e := lockProduction(ctx, tx, t.PlanID)
	if e != nil {
		return out, e
	}
	b, e := readReferenceVideoBinding(ctx, tx, p.Scope, t.PlanID)
	if e != nil {
		return out, e
	}
	if b.Admission.Boundary == nil {
		return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "人工边界绑定缺失")
	}
	var done string
	e = tx.QueryRow(ctx, `SELECT run_id FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&done)
	if e == nil {
		if done != t.RunID {
			return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原完成记录属于其他Run")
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
		return out, referenceVideoError("REFERENCE_VIDEO_BLOCKED", "原边界任务已经换代")
	}
	_, gateErr := a.ReferenceVideoLocal.gateTx(ctx, tx, p, current)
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
	artifact := ProductionArtifact{ID: uuid.NewString(), Kind: referenceVideoBoundaryRecipe, SourceRevision: t.Frozen.ObjectRevision, Disposition: "delivered", Refs: []string{}, Report: map[string]any{"execution": "deterministic_local_boundary_reextract", "modelCalls": 0, "humanContentConfirmed": false}}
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
		return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "边界实际结果缺失")
	}
	if result != nil {
		review, prior, e := validateReferenceBoundaryTx(ctx, tx, p.Scope, b.Admission)
		if e != nil {
			return out, e
		}
		if string(marshal(result.Request)) != string(marshal(b.Admission.Boundary.Selection)) {
			return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "人工边界结果与原请求不一致")
		}
		if e = media.ValidateReferenceVideoSelectionEvidence(*prior, *result); e != nil {
			return out, e
		}
		next, e := domain.AdvanceReferenceVideoBoundaries(review, p.ID, boundaryReviewSegments(p.ID, *result))
		if e != nil {
			return out, e
		}
		canonical := string(marshal(result))
		total := int64(len(canonical))
		for _, seg := range result.Segments {
			total += seg.Evidence.PNGBytes
		}
		if total > b.Admission.Request.Budget.MaxOutputBytes {
			return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "人工边界产物超出原输出量")
		}
		if _, e = tx.Exec(ctx, `INSERT INTO reference_video_boundary_results(plan_id,parent_plan_id,run_id,canonical_result,result_hash,total_bytes,review_revision,review_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, p.ID, b.Admission.Boundary.AnalysisID, t.RunID, canonical, imageHash([]byte(canonical)), total, next.Revision, next.Digest); e != nil {
			return out, e
		}
		for i, seg := range result.Segments {
			ev := seg.Evidence
			if _, e = tx.Exec(ctx, `INSERT INTO reference_video_boundary_frames(plan_id,frame_index,sha256,size,png) VALUES($1,$2,$3,$4,$5)`, p.ID, i, ev.PNGSHA256, ev.PNGBytes, ev.PNG); e != nil {
				return out, e
			}
		}
		if e = data.CommitReferenceVideoReviewTx(ctx, tx, b.Admission.Boundary.AnalysisID, p.ID, review, next); e != nil {
			return out, e
		}
		artifact.ContractPassed = true
		artifact.Disposition = "accepted"
		artifact.Checks = []string{"fixed_source_three_pass_real_pixels", "author_boundaries_not_content_review", "review_revision_cas", "original_analysis_preserved"}
		artifact.Report["selectionDigest"] = result.Digest
		artifact.Report["reviewRevision"] = next.Revision
		artifact.Report["reviewDigest"] = next.Digest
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
	local := productionResult([]string{})
	if !artifact.ContractPassed {
		local.Outcome = "confirmed_failed"
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, t.RunID, marshal(local)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
