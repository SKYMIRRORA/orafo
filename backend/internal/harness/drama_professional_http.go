package harness

import (
	"encoding/json"
	"errors"
	"net/http"
	"orafo/internal/domain"
)

func (s *Service) authorizeProfessionalHTTP(r *http.Request, taskType string) error {
	if !isPrivateCreativeTextTask(taskType) {
		return nil
	}
	if taskType == professionalWriterTask || taskType == professionalReviewerTask {
		return nil
	}
	return s.requireProfessionalDeveloperHTTP(r)
}

func (s *Service) requireProfessionalDeveloperHTTP(r *http.Request) error {
	denied := func() error {
		return invocationError("DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED", "这个专业计划沿原开发者权限保留，当前普通写作入口未加载其正文")
	}
	if s.dramaDeveloperAuthorize == nil {
		// Product gate (no authorize hook), not a missing session card.
		return denied()
	}
	err := s.dramaDeveloperAuthorize(r)
	if err == nil {
		return nil
	}
	var runtimeError *RuntimeError
	var domainError *domain.Error
	// DR-03: preserve finer auth codes from the authorize hook instead of collapsing them.
	if errors.As(err, &runtimeError) {
		switch runtimeError.Code {
		case "MISSING_AUTH", "EXPIRED_CARD", "NO_PERMISSION", "UNAUTHORIZED":
			return err
		case "AUTH_REVOKED":
			// Keep legacy mapping for revoked read tokens / ordinary sessions.
			return denied()
		case "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED":
			return err
		}
	}
	if errors.As(err, &domainError) {
		switch domainError.Code {
		case "unauthenticated":
			return invocationError("MISSING_AUTH", domainError.Message)
		case "forbidden":
			// Generic forbidden from authorize stays the product developer gate.
			return denied()
		}
	}
	return err
}

func (s *Service) authorizeProfessionalPlanHTTP(r *http.Request, planID string) error {
	var professional bool
	err := s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM production_tasks t JOIN drama_agent_task_bindings b ON b.task_id=t.id WHERE t.plan_id=$1 AND `+privateDramaTaskSQL("b")+` AND NOT(b.task_type IN('professional.episode_writer','professional.script_reviewer') AND COALESCE(b.binding->>'ordinaryWritingWorkflow','0')='1'))`, planID).Scan(&professional)
	if err != nil {
		return err
	}
	if professional {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}

func (s *Service) authorizeProfessionalPrepareHTTP(r *http.Request, scope Scope, command string) error {
	var raw []byte
	err := s.Repo.Pool.QueryRow(r.Context(), `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5`, command, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&raw)
	if err != nil {
		return err
	}
	var prepared DramaPrepared
	if err = json.Unmarshal(raw, &prepared); err != nil {
		return err
	}
	if prepared.Request.PlanID != "" {
		if err = s.authorizeProfessionalPlanHTTP(r, prepared.Request.PlanID); err != nil {
			return err
		}
	}
	if isPrivateCreativeTextTask(prepared.Request.TaskType) && prepared.OrdinaryWritingWorkflow != 1 {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return s.authorizeProfessionalHTTP(r, prepared.Request.TaskType)
}

func (s *Service) authorizeProfessionalRequestHTTP(r *http.Request, scope Scope, in DramaPrepareRequest) error {
	if in.PlanID != "" {
		if err := s.authorizeProfessionalPlanHTTP(r, in.PlanID); err != nil {
			return err
		}
	}
	if !isPrivateCreativeTextTask(in.TaskType) {
		return nil
	}
	if in.TaskType != professionalWriterTask && in.TaskType != professionalReviewerTask {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	if in.TaskType == professionalReviewerTask && in.CandidateArtifactID == "" {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	var structured bool
	if err := s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM creative_entities e JOIN script_documents d ON d.entity_id=e.id AND d.workspace_id=e.workspace_id AND d.project_id=e.project_id AND d.branch_id=e.branch_id WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4 AND e.type='script')`, in.TargetObjectID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&structured); err != nil {
		return err
	}
	if !structured {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}
