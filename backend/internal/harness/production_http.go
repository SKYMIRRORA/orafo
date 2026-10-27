package harness

import (
	"context"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"net/http"
	"time"
)

func (s *Service) productionRoutes(r chi.Router) {
	r.Get("/production/roles", func(w http.ResponseWriter, r *http.Request) {
		if _, _, e := s.identity(r); e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"roles": ProductionRoles()})
	})
	r.Get("/plans", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		branch, e := s.Repo.ResolveBranch(r.Context(), ws, project, r.URL.Query().Get("branchId"))
		if e != nil {
			writeError(w, e)
			return
		}
		if e = productionAuthority(r.Context(), s.Repo.Pool, Scope{WorkspaceID: ws, ProjectID: project, BranchID: branch}, actor, false); e != nil {
			writeError(w, e)
			return
		}
		rows, e := s.Repo.Pool.Query(r.Context(), `SELECT `+planColumns+` FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.workspace_id=$1 AND p.project_id=$2 AND p.branch_id=$3 ORDER BY p.created_at DESC LIMIT 100`, ws, project, branch)
		if e != nil {
			writeError(w, e)
			return
		}
		defer rows.Close()
		plans := []ProductionPlan{}
		for rows.Next() {
			p, err := scanProductionPlan(rows)
			if err != nil {
				writeError(w, err)
				return
			}
			if p.DomainProfile != nil && (p.DomainProfile.Kind == "drama-agents-v1" || p.DomainProfile.Kind == CollaborationProfile) && p.Scope.ActorID != actor {
				continue
			}
			plans = append(plans, p)
		}
		if e = rows.Err(); e != nil {
			writeError(w, e)
			return
		}
		rows.Close()
		visible := make([]ProductionPlan, 0, len(plans))
		restricted := 0
		for _, p := range plans {
			if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
				if err := s.authorizeProfessionalPlanHTTP(r, p.ID); err != nil {
					var denied *RuntimeError
					if errors.As(err, &denied) && denied.Code == "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED" {
						restricted++
						continue
					}
					writeError(w, err)
					return
				}
			}
			visible = append(visible, p)
		}
		writeJSON(w, 200, map[string]any{"plans": visible, "restrictedProfessionalPlans": restricted})
	})
	r.Post("/plans", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			RequestID string         `json:"requestId"`
			ProjectID string         `json:"projectId"`
			BranchID  string         `json:"branchId"`
			ObjectIDs []string       `json:"objectIds"`
			Spec      ProductionSpec `json:"spec"`
		}
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		ws, actor, e := s.access(r, in.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		branch, e := s.Repo.ResolveBranch(r.Context(), ws, in.ProjectID, in.BranchID)
		if e != nil {
			writeError(w, e)
			return
		}
		p, e := s.Repo.CreateProduction(r.Context(), in.RequestID, Scope{WorkspaceID: ws, ProjectID: in.ProjectID, BranchID: branch, ActorID: actor, ObjectIDs: in.ObjectIDs}, in.Spec)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, p)
	})
	authorize := func(w http.ResponseWriter, r *http.Request) (ProductionPlan, string, bool) {
		p, e := s.Repo.Production(r.Context(), chi.URLParam(r, "planID"))
		if e != nil {
			writeError(w, e)
			return p, "", false
		}
		ws, actor, e := s.access(r, p.Scope.ProjectID)
		if e == nil && ws != p.Scope.WorkspaceID {
			e = pgx.ErrNoRows
		}
		if e != nil {
			writeError(w, e)
			return p, "", false
		}
		if p.DomainProfile != nil && (p.DomainProfile.Kind == "drama-agents-v1" || p.DomainProfile.Kind == CollaborationProfile) && p.Scope.ActorID != actor {
			writeError(w, pgx.ErrNoRows)
			return p, "", false
		}
		if e = productionAuthority(r.Context(), s.Repo.Pool, p.Scope, actor, false); e != nil {
			writeError(w, e)
			return p, "", false
		}
		if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
			if e = s.authorizeProfessionalPlanHTTP(r, p.ID); e != nil {
				writeError(w, e)
				return p, "", false
			}
		}
		return p, actor, true
	}
	r.Get("/plans/{planID}", func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := authorize(w, r)
		if ok {
			writeJSON(w, 200, p)
		}
	})
	r.Post("/plans/{planID}/inputs", func(w http.ResponseWriter, r *http.Request) {
		p, actor, ok := authorize(w, r)
		if !ok {
			return
		}
		var in ProductionInput
		if e := decodeJSON(w, r, &in); e != nil {
			writeError(w, e)
			return
		}
		in.PlanID = p.ID
		in.ActorID = actor
		saved, e := s.Repo.AcceptProductionInput(r.Context(), in)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, saved)
	})
}
func (s *Service) ProductionDispatchOnce(ctx context.Context) error {
	if s.Temporal == nil {
		return nil
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id int64
	var plan, workflowID string
	e = tx.QueryRow(ctx, `SELECT id,plan_id,workflow_id FROM production_outbox WHERE delivered_at IS NULL ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &plan, &workflowID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, e = s.Temporal.ExecuteWorkflow(call, client.StartWorkflowOptions{ID: workflowID, TaskQueue: "orafo-creative"}, "orafo.production.v1", map[string]any{"planId": plan})
	var already *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(e, &already) {
		e = nil
	}
	if e != nil {
		if _, save := tx.Exec(ctx, `UPDATE production_outbox SET attempts=attempts+1,last_error=$2 WHERE id=$1`, id, fmt.Sprintf("delivery unavailable: %T", e)); save != nil {
			return save
		}
		if save := tx.Commit(ctx); save != nil {
			return save
		}
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE production_outbox SET delivered_at=now(),attempts=attempts+1,last_error='' WHERE id=$1`, id); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Service) ProductionDispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.ProductionDispatchOnce(ctx)
		}
	}
}
