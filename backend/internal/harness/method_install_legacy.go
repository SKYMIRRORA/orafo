package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

type MethodLegacyUsage struct {
	RecordedOperations int `json:"recordedOperations"`
	OccupiedOperations int `json:"occupiedOperations"`
	SettledOperations  int `json:"settledOperations"`
	PendingOperations  int `json:"pendingOperations"`
	ReservedImages     int `json:"reservedImages"`
	ActualInputTokens  int `json:"actualInputTokens"`
	ActualOutputTokens int `json:"actualOutputTokens"`
	LatestStep         int `json:"latestStep"`
	RemainingStepSlots int `json:"remainingStepSlots"`
	RemainingImages    int `json:"remainingImages"`
}
type MethodLegacyPreview struct {
	RunID            string                `json:"runId"`
	ProjectID        string                `json:"projectId"`
	ActorID          string                `json:"actorId"`
	Goal             string                `json:"goal"`
	SkillRef         string                `json:"skillRef"`
	Revision         int64                 `json:"revision"`
	PlanRevision     int64                 `json:"planRevision"`
	State            State                 `json:"state"`
	Budget           Budget                `json:"budget"`
	Usage            MethodLegacyUsage     `json:"usage"`
	CreatedAt        time.Time             `json:"createdAt"`
	Deadline         time.Time             `json:"deadline"`
	ServerNow        time.Time             `json:"serverNow"`
	RemainingSeconds int64                 `json:"remainingSeconds"`
	Install          *SkillInstall         `json:"install,omitempty"`
	Original         *Skill                `json:"original,omitempty"`
	Dependencies     []MethodDependency    `json:"dependencies"`
	DispatchEvidence string                `json:"dispatchEvidence"`
	AlreadyBound     bool                  `json:"alreadyBound"`
	Ready            bool                  `json:"ready"`
	Blockers         []string              `json:"blockers"`
	Digest           string                `json:"digest"`
	Lock             *MethodDependencyLock `json:"-"`
}
type MethodLegacyCommand struct {
	ID               string `json:"commandId"`
	ProjectID        string `json:"projectId"`
	RunID            string `json:"runId"`
	InstallID        string `json:"installId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	PreviewDigest    string `json:"previewDigest"`
}

// A saved intent alone cannot prove that no external request happened. Only an
// explicit not_dispatched result without provider evidence is safe to bind.
func methodDispatchEvidence(status string, result gateway.Result, failure *gateway.Error) string {
	if result.ProviderJob != nil || result.ProviderRequestID != "" || result.Text != "" || len(result.ArtifactRefs) > 0 || result.InputTokens > 0 || result.OutputTokens > 0 || len(result.ToolCalls) > 0 || result.Continuation != nil {
		return "dispatched"
	}
	if status == "failed" && failure != nil && failure.Certainty == "not_dispatched" && (result.Outcome == "" || result.Outcome == "not_dispatched") && (result.UsageCertainty == "" || result.UsageCertainty == "not_dispatched") {
		return "not_dispatched"
	}
	if status == "succeeded" || status == "accepted_pending" {
		return "dispatched"
	}
	return "unknown"
}
func (r *Repository) MethodLegacyPreview(ctx context.Context, scope Scope, runID string, g *gateway.Gateway) (MethodLegacyPreview, error) {
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return MethodLegacyPreview{}, e
	}
	defer tx.Rollback(ctx)
	return r.methodLegacyPreviewTx(ctx, tx, scope, runID, g, false)
}
func (r *Repository) methodLegacyPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, runID string, g *gateway.Gateway, locked bool) (MethodLegacyPreview, error) {
	p := MethodLegacyPreview{Dependencies: []MethodDependency{}, Blockers: []string{}, DispatchEvidence: "none"}
	query := `SELECT ` + runColumns + ` FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND NOT (data ? 'experiment')`
	if locked {
		query += " FOR UPDATE"
	}
	run, e := scanRun(tx.QueryRow(ctx, query, runID, scope.WorkspaceID, scope.ProjectID))
	if e != nil {
		return p, e
	}
	p.RunID, p.ProjectID, p.ActorID, p.Goal, p.SkillRef, p.Revision, p.PlanRevision, p.State, p.Budget, p.CreatedAt = run.ID, scope.ProjectID, scope.ActorID, run.Goal, run.SkillRef, run.Revision, run.PlanRevision, run.State, run.Budget, run.CreatedAt
	p.Deadline = run.CreatedAt.Add(time.Duration(run.Budget.MaxDurationSeconds) * time.Second)
	p.ServerNow = time.Now().UTC()
	p.RemainingSeconds = max(0, int64(p.Deadline.Sub(p.ServerNow)/time.Second))
	if run.Scope.ActorID != scope.ActorID {
		p.Blockers = append(p.Blockers, "只能由这次旧制作的原发起者核对；历史回执仍可查看。")
	}
	if run.SkillRef == "" {
		p.Blockers = append(p.Blockers, "这次制作没有固定方法来源。")
	}
	p.AlreadyBound = run.Method != nil
	if p.AlreadyBound {
		p.Blockers = append(p.Blockers, "原制作已经固定方法依赖，不能再次绑定或替换。")
	}
	var boundary time.Time
	if e = tx.QueryRow(ctx, `SELECT enforced_after FROM runtime_method_boundary WHERE singleton=true`).Scan(&boundary); e != nil {
		return p, e
	}
	if !run.CreatedAt.Before(boundary) {
		p.Blockers = append(p.Blockers, "此制作不属于迁移前的未绑定记录，不能补授方法启用。")
	}
	if !p.ServerNow.Before(p.Deadline) {
		p.Blockers = append(p.Blockers, "原制作时限已到期，核对不会延长原时限。")
	}
	if run.State.Terminal() || run.State == WaitingExternal || run.State == CancelRequested || (run.Control != "" && run.Control != "pause") {
		p.Blockers = append(p.Blockers, "原制作已结束、正在停止或结果待核验，只能查看原回执。")
	}
	if run.State != WaitingInput && run.State != Paused {
		p.Blockers = append(p.Blockers, "原制作尚未稳定停在等待输入或暂停状态；请先等到方法核对阻塞，绑定不会强停或继续制作。")
	}
	var pendingControls bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_outbox WHERE run_id=$1 AND delivered_at IS NULL) OR EXISTS(SELECT 1 FROM runtime_inputs WHERE run_id=$1 AND applied_at IS NULL)`, run.ID).Scan(&pendingControls); e != nil {
		return p, e
	}
	if pendingControls {
		p.Blockers = append(p.Blockers, "原制作仍有待处理启动或控制回执；先核验原操作，不能借绑定自动继续。")
	}
	if locked {
		if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
			return p, e
		}
	} else {
		var status, role string
		if e = tx.QueryRow(ctx, `SELECT p.status,m.role FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id::text=$1 AND p.workspace_id::text=$2 AND m.user_id::text=$3 AND m.disabled_at IS NULL`, scope.ProjectID, scope.WorkspaceID, scope.ActorID).Scan(&status, &role); e != nil {
			return p, e
		}
		if status != "active" {
			p.Blockers = append(p.Blockers, "项目已归档，原制作只能查看。")
		}
		if role != "owner" && role != "editor" {
			p.Blockers = append(p.Blockers, "当前权限只允许查看原制作。")
		}
	}
	parts := strings.Split(run.SkillRef, "@")
	if len(parts) == 2 {
		iquery := `SELECT ` + methodInstallColumns + ` FROM runtime_skill_installs WHERE workspace_id=$1 AND project_id=$2 AND source_namespace=$3 AND skill_id=$4`
		if locked {
			iquery += " FOR SHARE"
		}
		install, ie := scanMethodInstall(tx.QueryRow(ctx, iquery, scope.WorkspaceID, scope.ProjectID, methodNamespace(parts[0]), parts[0]))
		if errors.Is(ie, pgx.ErrNoRows) {
			p.Blockers = append(p.Blockers, "请先将原方法添加并启用到本项目。")
		} else if ie != nil {
			return p, ie
		} else {
			p.Install = &install
			if install.Status != "enabled" {
				p.Blockers = append(p.Blockers, "原方法在本项目未启用；核对不能代替启用。")
			}
		}
		original, se := methodSkillTx(ctx, tx, scope, run.SkillRef, locked)
		if se != nil {
			var re *RuntimeError
			if errors.As(se, &re) {
				p.Blockers = append(p.Blockers, re.Message)
			} else {
				return p, se
			}
		} else {
			p.Original = &original
			lock, issues := methodDependencies(original, g)
			p.Lock = &lock
			p.Dependencies = lock.Dependencies
			p.Blockers = append(p.Blockers, issues...)
			if len(original.Capabilities) != 1 || original.Capabilities[0] != run.Modality+".generate" {
				p.Blockers = append(p.Blockers, "原方法能力与这次制作类型不一致。")
			}
			for _, tool := range run.Scope.AllowedTools {
				found := false
				for _, declared := range original.Tools {
					found = found || tool == declared
				}
				if !found {
					p.Blockers = append(p.Blockers, "旧制作的读取范围超出原方法声明，不能通过绑定扩大权限。")
				}
			}
		}
	}
	rows, e := tx.Query(ctx, `SELECT status,result,error FROM runtime_attempts WHERE run_id=$1 ORDER BY operation_id`, run.ID)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		var status string
		var resultRaw, errorRaw []byte
		if e = rows.Scan(&status, &resultRaw, &errorRaw); e != nil {
			rows.Close()
			return p, e
		}
		var result gateway.Result
		var failure *gateway.Error
		if e = json.Unmarshal(resultRaw, &result); e != nil {
			rows.Close()
			return p, e
		}
		if len(errorRaw) > 0 {
			if e = json.Unmarshal(errorRaw, &failure); e != nil {
				rows.Close()
				return p, e
			}
		}
		evidence := methodDispatchEvidence(status, result, failure)
		if evidence == "dispatched" {
			p.DispatchEvidence = "dispatched"
		} else if evidence == "unknown" && p.DispatchEvidence != "dispatched" {
			p.DispatchEvidence = "unknown"
		} else if p.DispatchEvidence == "none" {
			p.DispatchEvidence = "not_dispatched"
		}
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return p, e
	}
	rows.Close()
	if p.DispatchEvidence == "dispatched" || p.DispatchEvidence == "unknown" {
		p.Blockers = append(p.Blockers, "已有派发证据或无法确定的请求；仅核验原操作，不绑定、不重新派发。")
	}
	u := &p.Usage
	u.LatestStep = run.Step
	if e = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE status<>'released'),count(*) FILTER(WHERE status='settled'),count(*) FILTER(WHERE status IN ('reserved','pending_reconciliation','pending_retrieval')),COALESCE(sum(images) FILTER(WHERE status<>'released'),0),COALESCE(sum(actual_input_tokens),0),COALESCE(sum(actual_output_tokens),0) FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&u.RecordedOperations, &u.OccupiedOperations, &u.SettledOperations, &u.PendingOperations, &u.ReservedImages, &u.ActualInputTokens, &u.ActualOutputTokens); e != nil {
		return p, e
	}
	u.RemainingStepSlots = max(0, run.Budget.MaxSteps-max(run.Step, u.OccupiedOperations))
	u.RemainingImages = max(0, run.Budget.MaxImages-u.ReservedImages)
	p.Ready = len(p.Blockers) == 0
	// Server time is informative, not a moving CAS field. Deadline, budget and
	// ledgers remain in the digest; expiry is checked again at command admission.
	stable := p
	stable.ServerNow = time.Time{}
	stable.RemainingSeconds = 0
	p.Digest = imageHash(marshal(stable))
	return p, nil
}
func (r *Repository) BindLegacyMethod(ctx context.Context, scope Scope, c MethodLegacyCommand, g *gateway.Gateway) (MethodInstallReceipt, error) {
	out := MethodInstallReceipt{}
	if c.ProjectID != scope.ProjectID || c.ExpectedRevision < 1 || c.PreviewDigest == "" {
		return out, &RuntimeError{"METHOD_LEGACY_COMMAND_INVALID", "旧制作核对缺少原身份或原修订记录"}
	}
	for _, id := range []string{c.ID, c.RunID, c.InstallID} {
		if _, e := uuid.Parse(id); e != nil {
			return out, &RuntimeError{"METHOD_COMMAND_ID_REQUIRED", "旧制作核对必须保留明确的原制作、安装和命令身份"}
		}
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "method-command:"+c.ID); e != nil {
		return out, e
	}
	hash := imageHash(marshal(c))
	var raw []byte
	var ws, project, actor, oldHash string
	e = tx.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,payload_hash,result FROM runtime_method_commands WHERE id=$1`, c.ID).Scan(&ws, &project, &actor, &oldHash, &raw)
	if e == nil {
		if ws != scope.WorkspaceID || project != scope.ProjectID || actor != scope.ActorID || oldHash != hash {
			return out, &RuntimeError{"METHOD_COMMAND_CONFLICT", "原核对命令身份不能改成其他制作或操作"}
		}
		e = json.Unmarshal(raw, &out)
		out.PayloadHash = hash
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	p, e := r.methodLegacyPreviewTx(ctx, tx, scope, c.RunID, g, true)
	if e != nil {
		return out, e
	}
	if !p.Ready {
		return out, &RuntimeError{"METHOD_LEGACY_BLOCKED", strings.Join(p.Blockers, "；")}
	}
	if p.Revision != c.ExpectedRevision || p.Digest != c.PreviewDigest || p.Install == nil || p.Install.ID != c.InstallID {
		return out, &RuntimeError{"METHOD_LEGACY_PREVIEW_CONFLICT", "原制作、预算或方法依赖已变化，请保留原身份重新核对"}
	}
	lock := *p.Lock
	lock.ID = uuid.NewString()
	lock.InstallID = p.Install.ID
	lock.CreatedAt = time.Now().UTC()
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_method_dependency_locks(id,install_id,workspace_id,project_id,digest,payload) VALUES($1,$2,$3,$4,$5,$6)`, lock.ID, lock.InstallID, scope.WorkspaceID, scope.ProjectID, lock.Digest, marshal(lock)); e != nil {
		return out, e
	}
	binding := MethodRunBinding{Schema: 1, RunID: c.RunID, InstallID: p.Install.ID, InstallRevision: p.Install.Revision, DependencyLockID: lock.ID, SkillRef: p.SkillRef, SkillHash: lock.SkillHash, Kind: "legacy_confirmation", CommandID: c.ID, CreatedAt: lock.CreatedAt, DependencyLock: lock}
	// Only add the dependency snapshot. Original state, control, budget, steps,
	// request identity, created_at and outbox are intentionally untouched.
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{method}',$2::jsonb),revision=revision+1,updated_at=now() WHERE id=$1`, c.RunID, marshal(binding)); e != nil {
		return out, e
	}
	if e = r.persistMethodBinding(ctx, tx, Run{ID: c.RunID, Scope: scope, Method: &binding}); e != nil {
		return out, e
	}
	if e = appendEvent(ctx, tx, c.RunID, "method.legacy_bound", map[string]any{"commandId": c.ID, "skillRef": p.SkillRef, "installId": p.Install.ID, "dependencyLockId": lock.ID, "budget": p.Budget, "deadline": p.Deadline, "automaticallyContinued": false}); e != nil {
		return out, e
	}
	out = MethodInstallReceipt{ID: c.ID, ActorID: scope.ActorID, ProjectID: scope.ProjectID, Kind: "run.bind_method", InstallID: p.Install.ID, Revision: p.Install.Revision, Status: p.Install.Status, SelectedVersion: p.Original.Version, DependencyLockID: lock.ID, PayloadHash: hash, CreatedAt: lock.CreatedAt, RunID: c.RunID, RunRevision: p.Revision + 1}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_method_commands(id,workspace_id,project_id,actor_id,install_id,kind,payload_hash,result) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, c.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, p.Install.ID, out.Kind, hash, marshal(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
