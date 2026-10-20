package harness

import (
	"context"
	"errors"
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
	err := repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM council_reports r JOIN council_configs c ON c.workspace_id=r.workspace_id WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND r.document->>'state'='running' AND r.document->>'projectId'=$4 AND r.document->>'branchId'=$5 AND c.document->>'aiEnabled'='true')`, reportID, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&allowed)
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
