package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"sort"
	"time"
)

func (r *Repository) ExperimentPlan(ctx context.Context, workspace, project, id string) (ExperimentPlan, error) {
	var plan ExperimentPlan
	var raw []byte
	e := r.Pool.QueryRow(ctx, `SELECT payload FROM runtime_prompt_experiment_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, workspace, project).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &plan)
	}
	return plan, e
}
func experimentVariableSchema(p PromptDefinition) map[string]PromptValueSchema {
	out := map[string]PromptValueSchema{}
	for _, v := range p.Variables {
		out[v.Name] = promptSchema(v)
	}
	return out
}
func experimentCommonInput(p PromptPreview) any {
	return struct {
		Goal     string
		Bindings map[string]Binding
		Sources  []PromptInputPin
		Brief    any
		Memories []MemoryEntry
	}{p.Goal, p.Resolved, p.Sources, p.Brief, p.Memories}
}

// Compilation creates no Runs, reservations, or provider requests. The two
// renders can differ; their resolved input identity must not differ silently.
func (s *Service) PrepareExperiment(ctx context.Context, scope Scope, in ExperimentPrepare) (ExperimentPlan, error) {
	var out ExperimentPlan
	if e := in.validate(); e != nil {
		return out, e
	}
	digest := imageHash(marshal(in))
	if old, e := s.Repo.ExperimentPlan(ctx, scope.WorkspaceID, scope.ProjectID, in.ID); e == nil {
		if old.InputHash != digest || old.Scope.ActorID != scope.ActorID {
			return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原实验检查身份已用于另一份输入"}
		}
		return old, nil
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	branch, e := s.Repo.ResolveBranch(ctx, scope.WorkspaceID, scope.ProjectID, in.BranchID)
	if e != nil {
		return out, e
	}
	scope.BranchID = branch
	scope.ObjectIDs = []string{}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = true
	base, e := s.Repo.Prompt(ctx, scope.WorkspaceID, scope.ProjectID, in.DefinitionID, in.BaselineRevision)
	if e != nil {
		return out, e
	}
	candidate, e := s.Repo.Prompt(ctx, scope.WorkspaceID, scope.ProjectID, in.DefinitionID, in.CandidateRevision)
	if e != nil {
		return out, e
	}
	for _, p := range []PromptDefinition{base, candidate} {
		if p.Status != "published" || p.Modality != "text" || p.CapabilityID != "text.generate" {
			return out, &RuntimeError{"EXPERIMENT_VERSION_UNSUPPORTED", "本轮仅支持两个明确已发布的文字生成版本"}
		}
	}
	if !promptEqual(experimentVariableSchema(base), experimentVariableSchema(candidate)) || !promptEqual(base.Parameters, candidate.Parameters) {
		return out, &RuntimeError{"EXPERIMENT_SCHEMA_CONFLICT", "两版变量类型或模型参数不同；当前只比较表达版本，请先对齐输入合同"}
	}
	out = ExperimentPlan{ID: in.ID, Scope: scope, Request: in, InputHash: digest, Ready: true, Cases: []ExperimentCasePlan{}, Diagnostics: []PromptDiagnostic{}, RequestLimit: len(in.Cases) * 2 * in.Repetitions, CostStatus: "unavailable", ProviderCalls: 0, CreatedAt: time.Now().UTC()}
	out.OutputTokenLimit = out.RequestLimit * in.MaxOutputTokens
	for index, c := range in.Cases {
		cp := ExperimentCasePlan{Input: c}
		// Every declared variable is explicit for this bounded experiment form.
		// This prevents different version defaults becoming an undeclared factor.
		for _, v := range base.Variables {
			if _, ok := c.Bindings[v.Name]; !ok {
				out.Diagnostics = append(out.Diagnostics, promptIssue("EXPERIMENT_VARIABLE_REQUIRED", "两版比较需为此变量提供共同输入，不能静默使用不同默认", fmt.Sprintf("/cases/%d/bindings/%s", index, escapePointer(v.Name)), v.Name))
			}
		}
		for side, p := range []PromptDefinition{base, candidate} {
			p.Bindings = c.Bindings
			compile := PromptCompileRequest{ID: experimentID(in.ID, fmt.Sprintf("preview:%s:%d", c.ID, side)), ProjectID: scope.ProjectID, BranchID: scope.BranchID, Prompt: p, Goal: c.Goal, UseMemories: false}
			preview, e := s.Repo.PromptPreview(ctx, scope.WorkspaceID, scope.ProjectID, compile.ID)
			if errors.Is(e, pgx.ErrNoRows) {
				preview, e = s.CompilePromptPreview(ctx, scope, compile)
			} else if e == nil && preview.InputDigest != imageHash(marshal(compile)) {
				e = &RuntimeError{"IDEMPOTENCY_CONFLICT", "同一实验检查身份不能替换输入"}
			}
			if e != nil {
				return out, e
			}
			if side == 0 {
				cp.Baseline = preview
			} else {
				cp.Candidate = preview
			}
			for _, d := range preview.Diagnostics {
				d.FieldPath = fmt.Sprintf("/cases/%d/%s%s", index, []string{"baseline", "candidate"}[side], d.FieldPath)
				out.Diagnostics = append(out.Diagnostics, d)
			}
		}
		sort.Slice(cp.Baseline.Sources, func(i, j int) bool {
			return string(marshal(cp.Baseline.Sources[i])) < string(marshal(cp.Baseline.Sources[j]))
		})
		sort.Slice(cp.Candidate.Sources, func(i, j int) bool {
			return string(marshal(cp.Candidate.Sources[i])) < string(marshal(cp.Candidate.Sources[j]))
		})
		cp.CommonInputHash = imageHash(marshal(experimentCommonInput(cp.Baseline)))
		if !promptEqual(experimentCommonInput(cp.Baseline), experimentCommonInput(cp.Candidate)) {
			out.Diagnostics = append(out.Diagnostics, promptIssue("EXPERIMENT_INPUT_CONFLICT", "两版解析到不同的实际输入或来源，请保留此记录并重新检查", fmt.Sprintf("/cases/%d", index), ""))
		}
		if cp.Baseline.CapabilityDigest != cp.Candidate.CapabilityDigest {
			out.Diagnostics = append(out.Diagnostics, promptIssue("EXPERIMENT_CAPABILITY_CONFLICT", "两版必须使用同一实际模型与能力快照", fmt.Sprintf("/cases/%d", index), ""))
		}
		out.Cases = append(out.Cases, cp)
	}
	out.Ready = len(out.Diagnostics) == 0
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "experiment-plan:"+in.ID); e != nil {
		return out, e
	}
	if e = promptWriteAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	var raw []byte
	var storedHash, storedActor string
	e = tx.QueryRow(ctx, `SELECT payload,input_hash,actor_id FROM runtime_prompt_experiment_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, in.ID, scope.WorkspaceID, scope.ProjectID).Scan(&raw, &storedHash, &storedActor)
	if e == nil {
		if storedHash != digest || storedActor != scope.ActorID {
			return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "检查身份不能用于另一份输入"}
		}
		e = json.Unmarshal(raw, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if out.Ready {
		for _, c := range out.Cases {
			for _, p := range []PromptPreview{c.Baseline, c.Candidate} {
				if e = s.Repo.lockPromptSources(ctx, tx, scope, p.Sources); e != nil {
					return out, e
				}
				if e = s.Repo.checkBrief(ctx, Run{Scope: scope, Modality: "text", Brief: p.Brief}); e != nil {
					return out, e
				}
			}
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_plans(id,workspace_id,project_id,branch_id,actor_id,input_hash,payload) VALUES($1,$2,$3,$4,$5,$6,$7)`, out.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, digest, marshal(out))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
