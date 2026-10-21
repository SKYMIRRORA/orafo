package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

// Council turns use the ordinary durable, metered text worker. Their private
// owner evidence is deliberately excluded from ordinary project Run surfaces.
func (s *Service) EnsureCouncilTurn(ctx context.Context, scope Scope, reportID, runID, sessionID, instructions, material string, maxTokens int) (Run, error) {
	if _, err := uuid.Parse(reportID); err != nil {
		return Run{}, errors.New("invalid council report identity")
	}
	if _, err := uuid.Parse(runID); err != nil {
		return Run{}, errors.New("invalid council turn identity")
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return Run{}, errors.New("invalid council session identity")
	}
	if maxTokens < 256 || maxTokens > 4000 || len(material) > 180000 || strings.TrimSpace(instructions) == "" {
		return Run{}, errors.New("invalid council turn budget or material")
	}
	if err := councilTurnAuthority(ctx, s.Repo, scope, reportID); err != nil {
		return Run{}, err
	}
	if old, err := s.Repo.Get(ctx, runID); err == nil {
		if old.CouncilTools != nil || validateCouncilRun(old) != nil || old.CouncilReportID != reportID || !sameCouncilScope(old.Scope, scope) || old.Goal != material || old.Budget.MaxOutputTokens != maxTokens || len(old.Prompt.Sections) != 1 || old.Prompt.Sections[0].Content != instructions {
			return Run{}, errors.New("council original turn identity conflict")
		}
		return old, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	// No memory retrieval, tools, creative mutation or media budget is granted.
	scope.AllowedTools, scope.ObjectIDs, scope.AllowGeneration = nil, nil, false
	run := Run{CouncilReportID: reportID, ID: runID, SessionID: sessionID, Scope: scope, Goal: material, Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1,
		Budget: Budget{MaxSteps: 1, MaxOutputTokens: maxTokens, MaxDurationSeconds: 300},
		Prompt: PromptDefinition{ID: "orafo.council.v1", Version: 1, Sections: []Section{{ID: "council-protocol", Role: "system", Content: instructions, Revision: 1, Trusted: true, Required: true}}}}
	// A bounded advisory turn needs a complete final answer. Keep this control
	// on the new Run only; other models and pre-existing Runs retain their plan.
	if s.Gateway != nil && s.Gateway.Text.Model == "MiniMax-M3" {
		run.Text = &gateway.TextInput{Thinking: "disabled"}
	}
	if err := s.Repo.Create(ctx, run); err != nil {
		return Run{}, err
	}
	return s.Repo.Get(ctx, runID)
}

// Read the original Run without regenerating its prompt from current software.
// Deployments may improve future prompts but cannot rewrite an admitted turn.
// Result authority permits an existing reply to be observed after AI is off;
// this method never creates a Run, an outbox item or a provider request.
func (s *Service) ReadCouncilTurn(ctx context.Context, scope Scope, reportID, runID string) (Run, bool, error) {
	if _, e := uuid.Parse(runID); e != nil {
		return Run{}, false, errors.New("invalid council turn identity")
	}
	if e := councilResultAuthority(ctx, s.Repo, scope, reportID); e != nil {
		return Run{}, false, e
	}
	run, e := s.Repo.Get(ctx, runID)
	if errors.Is(e, pgx.ErrNoRows) {
		return Run{}, false, nil
	}
	if e != nil {
		return Run{}, false, e
	}
	if run.CouncilReportID != reportID || !sameCouncilScope(run.Scope, scope) {
		return Run{}, false, errors.New("council original turn scope conflict")
	}
	if validateCouncilRun(run) != nil {
		return Run{}, false, errors.New("council original protocol conflict")
	}
	if run.CouncilTools != nil {
		run.CouncilObservations, e = s.Repo.CouncilObservationReceipts(ctx, run)
		if e != nil {
			return Run{}, false, e
		}
	}
	return run, true, nil
}

// ResumeCouncilDevelopmentTurn only resumes an authorization-gated developer
// step that has never had a persisted attempt. Unknown or previously dispatched
// operations and explicit user controls always require their original recovery.
// The ordinary input/outbox path wakes the same workflow and original Run.
func (s *Service) ResumeCouncilDevelopmentTurn(ctx context.Context, scope Scope, reportID, runID string) (Run, error) {
	if !personalID(reportID) || !personalID(runID) {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "原开发运行身份无效"}
	}
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback(ctx)
	// Match PrepareAttempt's Run-before-report/config/membership lock order.
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, runID))
	if err != nil {
		return Run{}, err
	}
	if run.CouncilReportID != reportID || !sameCouncilScope(run.Scope, scope) || run.CouncilTools != nil || validateCouncilRun(run) != nil {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "只允许原所有者恢复同一私有开发步骤"}
	}
	var aiEnabled, executionEnabled, actionBound, actionAllowed, reportRunning bool
	bound := `SELECT 1 FROM council_reports original CROSS JOIN LATERAL jsonb_array_elements(COALESCE(original.document->'actions','[]'::jsonb)) selected(action) WHERE original.workspace_id=r.workspace_id AND original.actor_id=r.actor_id AND original.id::text=r.document->'developmentAction'->>'reportId' AND selected.action->>'id'=r.document->'developmentAction'->>'actionId' AND selected.action->'execution'->>'id'=r.document->'developmentAction'->>'executionId' AND selected.action->'execution'->>'schedulerReportId'=r.id::text AND selected.action->'execution'->'runIds' ? $6`
	active := bound + ` AND selected.action->>'status' IN ('proposed','accepted','in_progress') AND selected.action->'execution'->>'state' IN ('queued','running') AND selected.action->'execution'->'runIds'->>COALESCE((selected.action->'execution'->>'step')::integer,0)=$6`
	err = tx.QueryRow(ctx, `SELECT c.document->>'aiEnabled'='true',c.document->>'executionEnabled'='true',EXISTS(`+bound+` FOR SHARE OF original),EXISTS(`+active+` FOR SHARE OF original),r.document->>'state'='running' FROM council_reports r JOIN council_configs c ON c.workspace_id=r.workspace_id JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.actor_id WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND m.role='owner' AND m.disabled_at IS NULL AND r.document->>'state' IN ('running','succeeded') AND r.document->>'projectId'=$4 AND r.document->>'branchId'=$5 AND r.document->'config'->>'observationVersion'='3' AND r.document->'config'->>'executionEnabled'='true' AND COALESCE(r.document->'developmentAction','null'::jsonb)<>'null'::jsonb FOR SHARE OF r,c,m`, reportID, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, runID).Scan(&aiEnabled, &executionEnabled, &actionBound, &actionAllowed, &reportRunning)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "原开发所有者、日报或冻结范围已改变"}
	}
	if err != nil {
		return Run{}, err
	}
	if !actionBound {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "原行动不再绑定此运行"}
	}
	if run.State == Queued || run.State == Running || run.State == Succeeded {
		// Another collector or the worker may have consumed the one resume
		// signal already. This is only an authorized original-result read.
		if err = tx.Commit(ctx); err != nil {
			return Run{}, err
		}
		return run, nil
	}
	var attempted bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, runID).Scan(&attempted); err != nil {
		return Run{}, err
	}
	if attempted || run.Step != 0 || run.State == WaitingExternal {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_UNSAFE", "原运行已有派发或结果未明，只能核对原请求"}
	}
	if run.State != Paused || run.Control != "" || (run.Reason != "AUTH_REVOKED: current project access no longer permits this action" && run.Reason != "AUTH_REVOKED: 智囊团执行授权已改变，未创建新派发") {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "原运行不属于可恢复的未派发授权暂停"}
	}
	if !aiEnabled || !executionEnabled {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_WAIT", "开发执行仍暂停，保留原运行等待开启"}
	}
	if !actionAllowed || !reportRunning {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "原行动已暂停、结束或不再指向此开发步骤"}
	}
	if s.Repo.Expired(run) {
		return Run{}, &RuntimeError{"COUNCIL_RESUME_EXPIRED", "原暂停运行已超过原预算期限，未恢复；后续任务按现行授权重新评估"}
	}
	messageID := uuid.NewSHA1(uuid.MustParse(runID), []byte(fmt.Sprintf("council.development.resume-unsubmitted.v1/%d", run.Revision))).String()
	input := Input{MessageID: messageID, RunID: runID, Kind: "resume", ExpectedPlanRevision: run.PlanRevision}
	tag, err := tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,'resume','',$3) ON CONFLICT(message_id) DO NOTHING`, messageID, runID, run.PlanRevision)
	if err != nil {
		return Run{}, err
	}
	if tag.RowsAffected() == 1 {
		if err = appendEvent(ctx, tx, runID, "input.received", input); err != nil {
			return Run{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, runID, messageID); err != nil {
			return Run{}, err
		}
	} else {
		var existingRun, kind string
		var revision int64
		if err = tx.QueryRow(ctx, `SELECT run_id,kind,expected_plan_revision FROM runtime_inputs WHERE message_id=$1`, messageID).Scan(&existingRun, &kind, &revision); err != nil {
			return Run{}, err
		}
		if existingRun != runID || kind != "resume" || revision != run.PlanRevision {
			return Run{}, &RuntimeError{"COUNCIL_RESUME_DENIED", "原恢复信号身份冲突"}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Run{}, err
	}
	return s.Repo.Get(ctx, runID)
}

func councilOwnerAuthority(ctx context.Context, repo *Repository, scope Scope) error {
	var allowed bool
	err := repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND role='owner' AND disabled_at IS NULL)`, scope.WorkspaceID, scope.ActorID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return &RuntimeError{"AUTH_REVOKED", "智囊团仅限当前工作室所有者"}
	}
	return nil
}

func councilTurnAuthority(ctx context.Context, repo *Repository, scope Scope, reportID string) error {
	if err := councilOwnerAuthority(ctx, repo, scope); err != nil {
		return err
	}
	var allowed bool
	err := repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM council_reports r JOIN council_configs c ON c.workspace_id=r.workspace_id WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND r.document->>'state'='running' AND r.document->>'projectId'=$4 AND r.document->>'branchId'=$5 AND c.document->>'aiEnabled'='true' AND (COALESCE(r.document->'developmentAction','null'::jsonb)='null'::jsonb OR (c.document->>'executionEnabled'='true' AND EXISTS(SELECT 1 FROM council_reports original CROSS JOIN LATERAL jsonb_array_elements(COALESCE(original.document->'actions','[]'::jsonb)) selected(action) WHERE original.workspace_id=r.workspace_id AND original.actor_id=r.actor_id AND original.id::text=r.document->'developmentAction'->>'reportId' AND selected.action->>'id'=r.document->'developmentAction'->>'actionId' AND selected.action->>'status' IN ('proposed','accepted','in_progress') AND selected.action->'execution'->>'id'=r.document->'developmentAction'->>'executionId' AND selected.action->'execution'->>'state' IN ('queued','running') FOR SHARE OF original))))`, reportID, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return &RuntimeError{"AUTH_REVOKED", "模型讨论已停用或原报告执行权限已改变"}
	}
	return nil
}

func sameCouncilScope(a, b Scope) bool {
	return a.WorkspaceID == b.WorkspaceID && a.ActorID == b.ActorID && a.ProjectID == b.ProjectID && a.BranchID == b.BranchID && len(a.ObjectIDs) == 0 && !a.AllowGeneration && len(b.ObjectIDs) == 0 && !b.AllowGeneration
}

// An already dispatched reply may settle its original metered operation after
// AI is switched off or another member fails. This cannot authorize a new call.
func councilResultAuthority(ctx context.Context, repo *Repository, scope Scope, reportID string) error {
	if err := councilOwnerAuthority(ctx, repo, scope); err != nil {
		return err
	}
	var allowed bool
	err := repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM council_reports WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND document->>'projectId'=$4 AND document->>'branchId'=$5)`, reportID, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return &RuntimeError{"AUTH_REVOKED", "原报告结果归属无法核对"}
	}
	return nil
}
