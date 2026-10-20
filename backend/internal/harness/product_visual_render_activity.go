package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"image"
	_ "image/png"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"time"
)

func (s *ProductVisualLocal) gateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask) (productVisualRenderBinding, error) {
	var empty productVisualRenderBinding
	if s == nil {
		return empty, productVisualLocalError("固定本地渲染器未配置")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return empty, e
	}
	if e := validateBranch(ctx, tx, p.Scope, true); e != nil {
		return empty, e
	}
	b, _, e := readProductVisualRenderBinding(ctx, tx, p.Scope, p.ID)
	if e != nil {
		return empty, e
	}
	if b.TaskID != t.ID || b.RunID != t.RunID || b.Generation != t.Generation {
		return empty, productVisualLocalError("本地渲染不属于当前任务代次")
	}
	if e = s.validateBindingTx(ctx, tx, p.Scope, b); e != nil {
		return empty, e
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID))
	if e != nil {
		return empty, e
	}
	if p.Control == "pause" || t.Control == "pause" || run.Control == "pause" {
		return empty, invocationError("PRODUCT_VISUAL_RENDER_PAUSED", "本地渲染已暂停；原固定输入与已保存PNG保留")
	}
	if p.Control != "" || t.Control != "" || run.Control != "" || t.Spec.Recipe != productVisualRenderRecipe || run.ProductionTaskID != t.ID || run.ProductionGeneration != t.Generation || run.State.Terminal() || run.Scope.WorkspaceID != p.Scope.WorkspaceID || run.Scope.ProjectID != p.Scope.ProjectID || run.Scope.BranchID != p.Scope.BranchID || run.Scope.ActorID != p.Scope.ActorID || len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != t.Spec.TargetObjectID {
		return empty, productVisualLocalError("原渲染已结束、受控或被替换")
	}
	if s.Repo.Expired(run) || time.Since(p.CreatedAt) > time.Duration(p.Spec.Budget.MaxDurationSeconds)*time.Second {
		return empty, productVisualLocalError("本次渲染时限已到")
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&occupied); e != nil {
		return empty, e
	}
	if occupied {
		return empty, productVisualLocalError("本地渲染绑定不能消费或重发外部Attempt")
	}
	return b, nil
}
func (s *ProductVisualLocal) gate(ctx context.Context, expected ProductionTask) (productVisualRenderBinding, error) {
	var out productVisualRenderBinding
	if s == nil {
		return out, productVisualLocalError("固定本地渲染器未配置")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualRenderMethod(ctx, tx, expected.PlanID); e != nil {
		return out, e
	}
	p, e := lockProduction(ctx, tx, expected.PlanID)
	if e != nil {
		return out, e
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, expected.ID))
	if e != nil {
		return out, e
	}
	if t.RunID != expected.RunID || t.Generation != expected.Generation {
		return out, productVisualLocalError("原任务已换代")
	}
	out, e = s.gateTx(ctx, tx, p, t)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func productVisualOutputValid(out artboard.Result, in artboard.Request) bool {
	if out.SchemaVersion != 1 || out.RenderID != in.RenderID || out.ProfileDigest != in.ProfileDigest || out.InputDigest != imageHash(marshal(in)) || out.MIMEType != "image/png" || out.Width != in.Board.Width || out.Height != in.Board.Height || out.Bytes != len(out.PNG) || out.SHA256 != imageHash(out.PNG) || out.BlockedNetworkAttempts != 0 {
		return false
	}
	config, format, e := image.DecodeConfig(bytes.NewReader(out.PNG))
	if e != nil || format != "png" || config.Width != out.Width || config.Height != out.Height {
		return false
	}
	_, format, e = image.Decode(bytes.NewReader(out.PNG))
	return e == nil && format == "png"
}
func (a *Activities) productVisualSpool(runID string) string {
	return filepath.Join(a.SpoolRoot, "product-visual-"+runID+".json")
}
func (a *Activities) readProductVisualSpool(runID string, in artboard.Request) (artboard.Result, bool, error) {
	var out artboard.Result
	raw, e := os.ReadFile(a.productVisualSpool(runID))
	if errors.Is(e, os.ErrNotExist) {
		return out, false, nil
	}
	if e != nil {
		return out, false, e
	}
	if json.Unmarshal(raw, &out) != nil || !productVisualOutputValid(out, in) {
		return out, false, productVisualLocalError("已有本地渲染原件与冻结请求不一致")
	}
	return out, true, nil
}
func (a *Activities) saveProductVisualSpool(runID string, in artboard.Request, out artboard.Result) error {
	if a.SpoolRoot == "" || !productVisualOutputValid(out, in) {
		return productVisualLocalError("本地渲染输出不能安全保留")
	}
	if e := os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	file, e := os.CreateTemp(a.SpoolRoot, "product-visual-atomic-")
	if e != nil {
		return e
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if _, e = file.Write(marshal(out)); e != nil {
		file.Close()
		return e
	}
	if e = file.Sync(); e != nil {
		file.Close()
		return e
	}
	if e = file.Close(); e != nil {
		return e
	}
	if previous, found, err := a.readProductVisualSpool(runID, in); err != nil {
		return err
	} else if found {
		if !bytes.Equal(previous.PNG, out.PNG) {
			return productVisualLocalError("同一冻结输入产生不同PNG，未覆盖原件")
		}
		return nil
	}
	if e = os.Rename(tmp, a.productVisualSpool(runID)); e != nil {
		if previous, found, err := a.readProductVisualSpool(runID, in); err == nil && found && bytes.Equal(previous.PNG, out.PNG) {
			return nil
		}
		return e
	}
	return nil
}
func (a *Activities) executeProductVisualLocal(ctx context.Context, t ProductionTask, run Run) (ProductionTick, error) {
	artifact := ProductionArtifact{ID: uuid.NewString(), Kind: productVisualRenderRecipe, SourceRevision: t.Frozen.ObjectRevision, Disposition: "delivered", Report: map[string]any{"execution": "deterministic_local_canvas", "modelCalls": 0}}
	fail := func(e error) (ProductionTick, error) {
		if productVisualPaused(e) {
			return ProductionTick{}, nil
		}
		if !productVisualSemanticError(e) {
			return ProductionTick{}, e
		}
		artifact.Report["error"] = e.Error()
		return a.settleProduction(ctx, t, artifact, e.Error())
	}
	if a.ProductVisualLocal == nil || a.SpoolRoot == "" || a.Sink == nil {
		return fail(productVisualLocalError("本地渲染依赖或原产物存储未配置"))
	}
	b, e := a.ProductVisualLocal.gate(ctx, t)
	if e != nil {
		return fail(e)
	}
	profile, e := a.ProductVisualLocal.ready(ctx)
	if e != nil {
		return fail(e)
	}
	if profile.Digest != b.Admission.ProfileDigest {
		return fail(productVisualLocalError("固定渲染环境已变化"))
	}
	in, e := a.ProductVisualLocal.loadRequest(ctx, run.Scope, b)
	if e != nil {
		return fail(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		return ProductionTick{}, e
	}
	out, found, e := a.readProductVisualSpool(run.ID, in)
	if e != nil {
		return fail(e)
	}
	if !found {
		renderCtx, cancel := context.WithCancel(ctx)
		stopped := make(chan struct{})
		guardFailure := make(chan error, 1)
		go func() {
			defer close(stopped)
			timer := time.NewTicker(250 * time.Millisecond)
			defer timer.Stop()
			for {
				select {
				case <-renderCtx.Done():
					return
				case <-timer.C:
					if _, err := a.ProductVisualLocal.gate(renderCtx, t); err != nil {
						select {
						case guardFailure <- err:
						default:
						}
						cancel()
						return
					}
				}
			}
		}()
		out, e = a.ProductVisualLocal.Renderer.Render(renderCtx, in)
		cancel()
		<-stopped
		if e != nil {
			select {
			case reason := <-guardFailure:
				return fail(reason)
			default:
			}
			if ctx.Err() != nil {
				return ProductionTick{}, ctx.Err()
			}
			return fail(e)
		}
		if e = a.saveProductVisualSpool(run.ID, in, out); e != nil {
			return ProductionTick{}, e
		}
	}
	if _, e = a.ProductVisualLocal.gate(ctx, t); e != nil {
		return fail(e)
	}
	ref, e := a.Sink(ctx, run, run.ID+"-product-visual-render-v1", gateway.Artifact{Name: fmt.Sprintf("商品视觉-%s.png", b.Admission.OutputSize), MIME: "image/png", Data: out.PNG, Provenance: map[string]any{"execution": "deterministic_local_canvas", "bindingDigest": b.Digest, "profileDigest": out.ProfileDigest, "inputDigest": out.InputDigest, "sourceDigest": b.Source.Digest, "planDigest": b.Plan.Digest, "savedDesignSha256": b.SavedDesignSHA256, "taskId": t.ID, "generation": t.Generation, "sha256": out.SHA256}})
	// A storage outage is a retryable local Activity error. Existing spooled
	// bytes and the stable import operation ID recover it without regeneration.
	if e != nil {
		return ProductionTick{}, e
	}
	artifact.Refs = []string{ref}
	artifact.Checks, e = checkProductionRefs(ctx, a.Repo.Pool, run.Scope, t.Spec, artifact.Refs)
	if e != nil {
		return fail(e)
	}
	artifact.Report["bindingDigest"] = b.Digest
	artifact.Report["profileDigest"] = out.ProfileDigest
	artifact.Report["inputDigest"] = out.InputDigest
	artifact.Report["sha256"] = out.SHA256
	artifact.Report["bytes"] = out.Bytes
	artifact.Report["width"] = out.Width
	artifact.Report["height"] = out.Height
	artifact.Report["spoolRecovered"] = found
	artifact.ContractPassed = true
	return a.settleProduction(ctx, t, artifact, "")
}

func productVisualPaused(e error) bool {
	var typed *RuntimeError
	return errors.As(e, &typed) && typed.Code == "PRODUCT_VISUAL_RENDER_PAUSED"
}

func productVisualSemanticError(e error) bool {
	var domainError *domain.Error
	var runtimeError *RuntimeError
	return errors.As(e, &domainError) || errors.As(e, &runtimeError)
}

// Hidden binding remains fixed. The existing controls may pause/resume/cancel,
// but generic correction/return/accept cannot rewrite it or stand in for G04 QC.
func guardProductVisualInput(ctx context.Context, p ProductionPlan, in ProductionInput) error {
	if proof, ok := ctx.Value(productVisualReviewInputKey{}).(ProductionInput); ok && string(marshal(proof)) == string(marshal(in)) {
		return nil
	}
	for _, task := range p.Spec.Tasks {
		if task.Recipe == productVisualRenderRecipe && in.Kind != "pause" && in.Kind != "resume" && in.Kind != "cancel" {
			return productVisualLocalError("固定渲染仅允许原任务暂停、继续或结束；修改设计需另建明确绑定")
		}
	}
	return nil
}
