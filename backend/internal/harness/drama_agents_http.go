package harness

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

type dramaPrepareHTTP struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	DramaPrepareRequest
}
type dramaAdmitHTTP struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	DramaAdmitRequest
}
type dramaControlHTTP struct {
	MessageID             string           `json:"messageId"`
	Kind                  string           `json:"kind"`
	TaskIDs               []string         `json:"taskIds"`
	ExpectedPlanRevision  int64            `json:"expectedPlanRevision"`
	ExpectedTaskRevisions map[string]int64 `json:"expectedTaskRevisions"`
	Text                  string           `json:"text,omitempty"`
}

func decodeDramaHTTP(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return invocationError("DRAMA_REQUEST_TOO_LARGE", "岗位请求超过256KiB或未完整读入")
	}
	if err := drama.StrictDecode(raw, dst); err != nil {
		return err
	}
	return nil
}

func writeDramaError(w http.ResponseWriter, err error) {
	var scopeError *domain.Error
	if errors.As(err, &scopeError) && scopeError.Code == "not_found" {
		writeError(w, pgx.ErrNoRows)
		return
	}
	if errors.As(err, &scopeError) && strings.HasPrefix(scopeError.Code, "DRAMA_WRITING_PLAN_") {
		err = &RuntimeError{Code: scopeError.Code, Message: scopeError.Message}
	}
	var de *drama.Error
	if errors.As(err, &de) {
		err = &RuntimeError{de.Code, de.Message}
	}
	var re *RuntimeError
	if errors.As(err, &re) {
		if re.Code == "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{"code": re.Code, "message": re.Message}})
			return
		}
		if re.Code == "DRAMA_SCOPE_DENIED" {
			writeError(w, pgx.ErrNoRows)
			return
		}
		if strings.Contains(re.Code, "TOO_LARGE") {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": map[string]any{"code": re.Code, "message": re.Message}})
			return
		}
		if strings.Contains(re.Code, "CAPABILITY_UNAVAILABLE") || re.Code == "DRAMA_OPERATION_UNAVAILABLE" {
			writeJSON(w, http.StatusFailedDependency, map[string]any{"error": map[string]any{"code": re.Code, "message": re.Message}})
			return
		}
	}
	writeError(w, err)
}

func (s *Service) dramaHTTPScope(r *http.Request, project, branch string) (Scope, error) {
	workspace, actor, err := s.access(r, project)
	if err != nil {
		return Scope{}, err
	}
	resolved, err := s.Repo.ResolveBranch(r.Context(), workspace, project, branch)
	if err != nil {
		return Scope{}, err
	}
	scope := Scope{WorkspaceID: workspace, ProjectID: project, BranchID: resolved, ActorID: actor}
	if err := productionAuthority(r.Context(), s.Repo.Pool, scope, actor, true); err != nil {
		return Scope{}, err
	}
	return scope, nil
}

func (s *Service) dramaHTTPPlan(r *http.Request) (ProductionPlan, Scope, error) {
	p, err := s.Repo.Production(r.Context(), chi.URLParam(r, "planID"))
	if err != nil {
		return p, Scope{}, err
	}
	scope, err := s.dramaHTTPScope(r, p.Scope.ProjectID, p.Scope.BranchID)
	if err != nil {
		return p, scope, err
	}
	if err := dramaPlanOwner(p, scope); err != nil {
		return p, scope, pgx.ErrNoRows
	}
	// An old generation can still contain professional context after a newer
	// generation changes task type. Current-task checks alone do not protect
	// original generation/usage and handoff history.
	if err = s.authorizeProfessionalPlanHTTP(r, p.ID); err != nil {
		return p, scope, err
	}
	for _, task := range p.Tasks {
		var taskType string
		if err = s.Repo.Pool.QueryRow(r.Context(), `SELECT task_type FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task.ID, task.Generation).Scan(&taskType); err != nil {
			return p, scope, err
		}
		if err = s.authorizeProfessionalHTTP(r, taskType); err != nil {
			return p, scope, err
		}
	}
	return p, scope, nil
}

func (s *Service) dramaHTTPConfiguration() (string, error) {
	if s.Gateway == nil {
		return "", invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "文字服务尚未配置")
	}
	_, configuration, err := s.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		return "", invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "原文字服务不可用，未改用其他服务")
	}
	return configuration, nil
}

func (s *Service) dramaAgentRoutes(r chi.Router) {
	r.Route("/drama-agents/v1", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, _, err := s.identity(r); err != nil {
					writeDramaError(w, err)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/catalog", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, drama.ExternalCatalog()) })
		r.Get("/prepare-policy", s.dramaPreparePolicyHTTP)
		s.dramaSpecialtyRoutes(r)
		s.dramaCandidateRoutes(r)
		s.dramaDirectorRoutes(r)
		s.dramaMemoryRoutes(r)
		s.dramaMemoryCommandRoutes(r)
		s.dramaKnowledgeRoutes(r)
		s.dramaTaskPlanRoutes(r)
		s.dramaCompletionRoutes(r)
		r.Post("/plans/prepare", func(w http.ResponseWriter, r *http.Request) {
			var input dramaPrepareHTTP
			if err := decodeDramaHTTP(w, r, &input); err != nil {
				writeDramaError(w, err)
				return
			}
			scope, err := s.dramaHTTPScope(r, input.ProjectID, input.BranchID)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			if err := s.authorizeProfessionalRequestHTTP(r, scope, input.DramaPrepareRequest); err != nil {
				writeDramaError(w, err)
				return
			}
			configuration, err := s.dramaHTTPConfiguration()
			if err != nil {
				writeDramaError(w, err)
				return
			}
			prepared, err := s.Repo.PrepareDrama(r.Context(), scope, input.DramaPrepareRequest, configuration)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			// Replaying an old command returns its original versioned snapshot.
			// A newly eligible same-name task must not expose legacy preparation.
			if isPrivateCreativeTextTask(prepared.Request.TaskType) && prepared.OrdinaryWritingWorkflow != 1 {
				if err = s.requireProfessionalDeveloperHTTP(r); err != nil {
					writeDramaError(w, err)
					return
				}
			}
			writeJSON(w, http.StatusOK, dramaPreparedPublic(prepared))
		})
		r.Post("/plans", func(w http.ResponseWriter, r *http.Request) {
			var input dramaAdmitHTTP
			if err := decodeDramaHTTP(w, r, &input); err != nil {
				writeDramaError(w, err)
				return
			}
			scope, err := s.dramaHTTPScope(r, input.ProjectID, input.BranchID)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			configuration, err := s.dramaHTTPConfiguration()
			if err != nil {
				writeDramaError(w, err)
				return
			}
			if err = s.authorizeProfessionalPrepareHTTP(r, scope, input.PrepareCommandID); err != nil {
				writeDramaError(w, err)
				return
			}
			receipt, err := s.Repo.AdmitDrama(r.Context(), scope, input.DramaAdmitRequest, configuration)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			writeJSON(w, http.StatusAccepted, receipt)
		})
		r.Get("/prepares/{commandID}", func(w http.ResponseWriter, r *http.Request) {
			scope, err := s.dramaHTTPScope(r, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
			if err != nil {
				writeDramaError(w, err)
				return
			}
			var raw []byte
			err = s.Repo.Pool.QueryRow(r.Context(), `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5`, chi.URLParam(r, "commandID"), scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&raw)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			var original DramaPrepared
			if err = json.Unmarshal(raw, &original); err != nil {
				writeDramaError(w, err)
				return
			}
			if err = s.authorizeProfessionalPrepareHTTP(r, scope, original.CommandID); err != nil {
				writeDramaError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, dramaPreparedPublic(original))
		})
		r.Get("/plans/{planID}", func(w http.ResponseWriter, r *http.Request) {
			plan, _, err := s.dramaHTTPPlan(r)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, plan)
		})
		r.Post("/plans/{planID}/handoffs", func(w http.ResponseWriter, r *http.Request) {
			_, scope, err := s.dramaHTTPPlan(r)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			var input DramaHandoffCommand
			if err := decodeDramaHTTP(w, r, &input); err != nil {
				writeDramaError(w, err)
				return
			}
			// Pin the path plan, not merely a matching author's other plan.
			task, err := s.Repo.ProductionTask(r.Context(), input.RecipientTaskID)
			if err != nil || task.PlanID != chi.URLParam(r, "planID") {
				writeDramaError(w, pgx.ErrNoRows)
				return
			}
			receipt, err := s.Repo.DramaHandoff(r.Context(), scope, input)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, receipt)
		})
		r.Post("/plans/{planID}/reworks/prepare", func(w http.ResponseWriter, r *http.Request) {
			_, scope, err := s.dramaHTTPPlan(r)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			var input DramaReworkCommand
			if err := decodeDramaHTTP(w, r, &input); err != nil {
				writeDramaError(w, err)
				return
			}
			task, err := s.Repo.ProductionTask(r.Context(), input.TargetTaskID)
			if err != nil || task.PlanID != chi.URLParam(r, "planID") {
				writeDramaError(w, pgx.ErrNoRows)
				return
			}
			receipt, err := s.Repo.PrepareDramaRework(r.Context(), scope, input)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, receipt)
		})
		r.Post("/plans/{planID}/inputs", func(w http.ResponseWriter, r *http.Request) {
			plan, scope, err := s.dramaHTTPPlan(r)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			var input dramaControlHTTP
			if err := decodeDramaHTTP(w, r, &input); err != nil {
				writeDramaError(w, err)
				return
			}
			if input.Kind != "pause" && input.Kind != "resume" && input.Kind != "cancel" && input.Kind != "accept" {
				writeDramaError(w, invocationError("DRAMA_CONTROL_UNSUPPORTED", "首批仅允许暂停、继续、取消和任务合同接收"))
				return
			}
			command := ProductionInput{MessageID: input.MessageID, PlanID: plan.ID, ActorID: scope.ActorID, Kind: input.Kind, TaskIDs: input.TaskIDs, ExpectedPlanRevision: input.ExpectedPlanRevision, ExpectedTaskRevisions: input.ExpectedTaskRevisions, Text: input.Text}
			tx, err := s.Repo.Pool.Begin(r.Context())
			if err != nil {
				writeDramaError(w, err)
				return
			}
			defer tx.Rollback(r.Context())
			_, err = s.Repo.acceptProductionInputTx(r.Context(), tx, command, true)
			if err == nil {
				err = tx.Commit(r.Context())
			}
			if err != nil {
				writeDramaError(w, err)
				return
			}
			saved, err := s.Repo.Production(r.Context(), plan.ID)
			if err != nil {
				writeDramaError(w, err)
				return
			}
			writeJSON(w, http.StatusAccepted, saved)
		})
	})
}

// A private parent coordination Run has no task binding. Resolve its original
// plan association from authoritative Production rows instead of trusting a
// model-visible marker or exposing the parent's private goal to teammates.
func (s *Service) dramaRunAccess(r *http.Request, run Run) error {
	if s.Repo == nil || s.Repo.Pool == nil {
		return invocationError("DRAMA_CAPABILITY_UNAVAILABLE", "运行权限存储暂不可用")
	}
	private := isDramaAgentRun(run) || isCollaborationRun(run)
	if !private {
		if err := s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM production_plans p WHERE p.run_id=$1 AND p.spec->'domainProfile'->>'kind' IN ('drama-agents-v1',$2))`, run.ID, CollaborationProfile).Scan(&private); err != nil {
			return err
		}
	}
	if !private {
		return nil
	}
	workspace, actor, err := s.identity(r)
	if err != nil {
		return err
	}
	if workspace != run.Scope.WorkspaceID || actor != run.Scope.ActorID {
		return pgx.ErrNoRows
	}
	var professional bool
	if run.ProductionTaskID != "" {
		if err = s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM production_tasks t JOIN drama_agent_task_bindings b ON b.task_id=t.id WHERE t.plan_id=(SELECT plan_id FROM production_tasks WHERE id=$1) AND `+privateDramaTaskSQL("b")+` AND NOT(b.task_type IN('professional.episode_writer','professional.script_reviewer') AND COALESCE(b.binding->>'ordinaryWritingWorkflow','0')='1'))`, run.ProductionTaskID).Scan(&professional); err != nil {
			return err
		}
	} else {
		if err = s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM production_plans p JOIN production_tasks t ON t.plan_id=p.id JOIN drama_agent_task_bindings b ON b.task_id=t.id WHERE p.run_id=$1 AND `+privateDramaTaskSQL("b")+` AND NOT(b.task_type IN('professional.episode_writer','professional.script_reviewer') AND COALESCE(b.binding->>'ordinaryWritingWorkflow','0')='1'))`, run.ID).Scan(&professional); err != nil {
			return err
		}
	}
	if professional {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}
