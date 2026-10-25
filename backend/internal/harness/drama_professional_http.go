package harness

import "net/http"

func (s *Service) authorizeProfessionalHTTP(r *http.Request, taskType string) error {
	if !isProfessionalTask(taskType) {
		return nil
	}
	return s.requireProfessionalDeveloperHTTP(r)
}

func (s *Service) requireProfessionalDeveloperHTTP(r *http.Request) error {
	if s.dramaDeveloperAuthorize == nil {
		return invocationError("AUTH_REVOKED", "专业岗位运行仅向当前登录的开发者开放")
	}
	return s.dramaDeveloperAuthorize(r)
}

func (s *Service) authorizeProfessionalPlanHTTP(r *http.Request, planID string) error {
	var professional bool
	err := s.Repo.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM production_tasks t JOIN drama_agent_task_bindings b ON b.task_id=t.id WHERE t.plan_id=$1 AND b.task_type LIKE 'professional.%')`, planID).Scan(&professional)
	if err != nil {
		return err
	}
	if professional {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}

func (s *Service) authorizeProfessionalPrepareHTTP(r *http.Request, scope Scope, command string) error {
	var taskType string
	err := s.Repo.Pool.QueryRow(r.Context(), `SELECT request->>'taskType' FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5`, command, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&taskType)
	if err != nil {
		return err
	}
	return s.authorizeProfessionalHTTP(r, taskType)
}
