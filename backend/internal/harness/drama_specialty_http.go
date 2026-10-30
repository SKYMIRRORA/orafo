package harness

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

type DramaSpecialtySources struct {
	ProjectID      string                           `json:"projectId"`
	BranchID       string                           `json:"branchId"`
	TargetObjectID string                           `json:"targetObjectId"`
	TaskType       string                           `json:"taskType"`
	ProfileRef     creativeteam.SpecialtyProfileRef `json:"profileRef"`
	SourceKind     string                           `json:"sourceKind"`
	Available      bool                             `json:"available"`
	BlockingCodes  []string                         `json:"blockingCodes"`
	Coverage       struct {
		Complete bool `json:"complete"`
		Limit    int  `json:"limit"`
		Returned int  `json:"returned"`
	} `json:"coverage"`
	Canon      *DramaSpecialtyCanonChoices      `json:"canon,omitempty"`
	Delivery   *DramaSpecialtyDeliveryChoices   `json:"delivery,omitempty"`
	Evaluation *DramaSpecialtyEvaluationChoices `json:"evaluation,omitempty"`
}
type DramaSpecialtyCanonChoices struct {
	Blocks []DramaSpecialtyBlockChoice `json:"blocks"`
	Facts  []DramaSpecialtyFactChoice  `json:"facts"`
}
type DramaSpecialtyBlockChoice struct {
	BlockID string `json:"blockId"`
	Label   string `json:"label"`
}
type DramaSpecialtyFactChoice struct {
	ID    string `json:"id"`
	Claim string `json:"claim"`
}
type DramaSpecialtyDeliveryChoices struct {
	Revisions        []DramaSpecialtyDeliveryChoice `json:"revisions"`
	ReopenedProjects []DramaSpecialtyReopenChoice   `json:"reopenedProjects"`
}
type DramaSpecialtyDeliveryChoice struct {
	ID      string `json:"id"`
	Ordinal int    `json:"ordinal"`
}
type DramaSpecialtyReopenChoice struct {
	ProjectID      string `json:"projectId"`
	Name           string `json:"name"`
	ImportRecordID string `json:"importRecordId"`
	SourceRevision int64  `json:"sourceRevision"`
}
type DramaSpecialtyEvaluationChoices struct {
	Items []DramaSpecialtyEvaluationChoice `json:"items"`
}
type DramaSpecialtyEvaluationChoice struct {
	EvaluationID  string           `json:"evaluationId"`
	TaskID        string           `json:"taskId"`
	Generation    int              `json:"generation"`
	RunID         string           `json:"runId"`
	TaskType      string           `json:"taskType"`
	DefinitionRef creativeteam.Ref `json:"definitionRef"`
	SourceDigest  string           `json:"sourceDigest"`
	Score         int              `json:"score"`
	Verdict       string           `json:"verdict"`
}

func (s *Service) dramaSpecialtyRoutes(r chi.Router) {
	r.Get("/specialty-sources", s.dramaSpecialtySourcesHTTP)
}
func (s *Service) dramaSpecialtySourcesHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q, err := knowledgeQuery(r, []string{"projectId", "branchId", "targetObjectId", "taskType"}, nil)
	if err != nil {
		writeDramaError(w, err)
		return
	}
	if !isSpecialtyTask(q.Get("taskType")) {
		writeDramaError(w, invocationError("DRAMA_SPECIALTY_INVALID", "专项任务未登记"))
		return
	}
	if err = s.requireProfessionalDeveloperHTTP(r); err != nil {
		writeDramaError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, q.Get("projectId"), q.Get("branchId"))
	if err != nil {
		writeDramaError(w, err)
		return
	}
	out, err := s.Repo.DramaSpecialtySources(r.Context(), scope, q.Get("targetObjectId"), q.Get("taskType"))
	if err != nil {
		writeDramaError(w, err)
		return
	}
	// Check the actual current HTTP developer identity again before source
	// metadata leaves the server, including a scope change during DB waits.
	if err = s.requireProfessionalDeveloperHTTP(r); err != nil {
		writeDramaError(w, err)
		return
	}
	fresh, err := s.dramaHTTPScope(r, scope.ProjectID, scope.BranchID)
	if err != nil || invocationIdentity(fresh) != invocationIdentity(scope) {
		if err == nil {
			err = invocationError("DRAMA_SCOPE_DENIED", "专项来源范围已变化")
		}
		writeDramaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func specialtySourceBlocked(err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var runtime *RuntimeError
	if errors.As(err, &runtime) {
		return runtime.Code == "DRAMA_SPECIALTY_SOURCE_REQUIRED" || runtime.Code == "DRAMA_SPECIALTY_SOURCE_INVALID"
	}
	var de *domain.Error
	if errors.As(err, &de) {
		return de.Code == "specialty_source_required" || de.Code == "specialty_source_invalid" || de.Code == "conflict" || de.Code == "delivery_use_unavailable"
	}
	return false
}

func (r *Repository) DramaSpecialtySources(ctx context.Context, scope Scope, target, taskType string) (DramaSpecialtySources, error) {
	out := DramaSpecialtySources{ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: taskType, BlockingCodes: []string{}}
	out.Coverage.Complete, out.Coverage.Limit = true, 64
	task, ok := drama.SpecialtyTask(taskType)
	if !ok {
		return out, invocationError("DRAMA_SPECIALTY_INVALID", "专项任务未登记")
	}
	profile, err := creativeteam.SpecialtyRuntimeProfile(task.ProfileID)
	if err != nil {
		return out, err
	}
	out.ProfileRef, out.SourceKind = profile.Ref, task.SourceAdapter
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return out, err
	}
	var validTarget bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4)`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&validTarget); err != nil {
		return out, err
	}
	if !validTarget {
		return out, invocationError("DRAMA_SCOPE_DENIED", "专项目标不属于当前工程分支")
	}
	if _, err = data.ResolveSpecialtyCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, task.RoleID, taskType); err != nil {
		if !specialtySourceBlocked(err) {
			return out, err
		}
		out.BlockingCodes = append(out.BlockingCodes, "SPECIALTY_DEFINITION_NOT_ENABLED")
	}
	switch task.SourceAdapter {
	case "canon.v1":
		out.Canon = &DramaSpecialtyCanonChoices{Blocks: []DramaSpecialtyBlockChoice{}, Facts: []DramaSpecialtyFactChoice{}}
		v, e := readDramaSpecialtyCanonTx(ctx, tx, scope, target)
		if e != nil {
			if !specialtySourceBlocked(e) {
				return out, e
			}
			out.BlockingCodes = append(out.BlockingCodes, "CANON_STORY_STATE_REQUIRED")
			break
		}
		for _, block := range v.Document.Blocks {
			label := []rune(block.Text)
			if len(label) > 48 {
				label = label[:48]
			}
			out.Canon.Blocks = append(out.Canon.Blocks, DramaSpecialtyBlockChoice{block.ID, string(label)})
		}
		for _, fact := range v.Document.StoryState.Facts {
			out.Canon.Facts = append(out.Canon.Facts, DramaSpecialtyFactChoice{fact.ID, fact.Claim})
		}
		out.Coverage.Returned = len(out.Canon.Blocks) + len(out.Canon.Facts)
		out.Coverage.Limit = 20000
	case "delivery.v1":
		out.Delivery = &DramaSpecialtyDeliveryChoices{Revisions: []DramaSpecialtyDeliveryChoice{}, ReopenedProjects: []DramaSpecialtyReopenChoice{}}
		rows, e := tx.Query(ctx, `SELECT d.id::text,d.ordinal FROM delivery_revisions d JOIN review_rounds r ON r.id=d.round_id WHERE d.workspace_id::text=$1 AND d.project_id::text=$2 AND d.branch_id::text=$3 AND r.purpose='project' ORDER BY d.ordinal DESC LIMIT 65`, scope.WorkspaceID, scope.ProjectID, scope.BranchID)
		if e != nil {
			return out, e
		}
		all := []DramaSpecialtyDeliveryChoice{}
		for rows.Next() {
			var v DramaSpecialtyDeliveryChoice
			if e = rows.Scan(&v.ID, &v.Ordinal); e != nil {
				rows.Close()
				return out, e
			}
			all = append(all, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		if len(all) > 64 {
			out.Coverage.Complete = false
			all = all[:64]
		}
		for _, candidate := range all {
			_, e = data.SpecialtyDeliveryEvidenceTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}, scope.ProjectID, scope.BranchID, candidate.ID, "")
			if e != nil {
				if !specialtySourceBlocked(e) {
					return out, e
				}
				continue
			}
			out.Delivery.Revisions = append(out.Delivery.Revisions, candidate)
		}
		if taskType == "delivery.reopen.review" {
			rows, e = tx.Query(ctx, `SELECT p.id::text,p.name,i.id::text,i.source_revision FROM project_imports i JOIN projects p ON p.id=i.project_id WHERE i.workspace_id::text=$1 AND i.source_project_id::text=$2 AND p.workspace_id=i.workspace_id AND p.status<>'archived' ORDER BY i.created_at DESC LIMIT 65`, scope.WorkspaceID, scope.ProjectID)
			if e != nil {
				return out, e
			}
			for rows.Next() {
				var v DramaSpecialtyReopenChoice
				if e = rows.Scan(&v.ProjectID, &v.Name, &v.ImportRecordID, &v.SourceRevision); e != nil {
					rows.Close()
					return out, e
				}
				out.Delivery.ReopenedProjects = append(out.Delivery.ReopenedProjects, v)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return out, e
			}
			if len(out.Delivery.ReopenedProjects) > 64 {
				out.Coverage.Complete = false
				out.Delivery.ReopenedProjects = out.Delivery.ReopenedProjects[:64]
			}
		}
		out.Coverage.Returned = len(out.Delivery.Revisions) + len(out.Delivery.ReopenedProjects)
		if len(out.Delivery.Revisions) == 0 || taskType == "delivery.reopen.review" && len(out.Delivery.ReopenedProjects) == 0 {
			out.BlockingCodes = append(out.BlockingCodes, "FORMAL_DELIVERY_SOURCE_REQUIRED")
		}
	case "evaluation.v1":
		out.Evaluation = &DramaSpecialtyEvaluationChoices{Items: []DramaSpecialtyEvaluationChoice{}}
		rows, e := tx.Query(ctx, `SELECT id::text FROM creative_team_evaluations WHERE workspace_id::text=$1 AND user_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 ORDER BY created_at DESC,id DESC LIMIT 65`, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID)
		if e != nil {
			return out, e
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return out, e
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		if len(ids) > 64 {
			out.Coverage.Complete = false
			ids = ids[:64]
		}
		for _, id := range ids {
			records, e := data.SpecialtyEvaluationEvidenceTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}, scope.ProjectID, scope.BranchID, []string{id}, false)
			if e != nil {
				if !specialtySourceBlocked(e) {
					return out, e
				}
				continue
			}
			v := records[0]
			out.Evaluation.Items = append(out.Evaluation.Items, DramaSpecialtyEvaluationChoice{v.EvaluationID, v.TaskID, v.Generation, v.RunID, v.TaskType, v.DefinitionRef, v.SourceDigest, v.Score, v.Verdict})
		}
		out.Coverage.Returned = len(out.Evaluation.Items)
		pair := taskType != "evaluation.version.compare"
		for i, left := range out.Evaluation.Items {
			for _, right := range out.Evaluation.Items[i+1:] {
				if left.TaskType == right.TaskType && left.SourceDigest == right.SourceDigest && left.DefinitionRef.ID == right.DefinitionRef.ID && left.DefinitionRef.Revision != right.DefinitionRef.Revision {
					pair = true
				}
			}
		}
		if len(out.Evaluation.Items) == 0 || !pair {
			out.BlockingCodes = append(out.BlockingCodes, "ORIGINAL_EVALUATION_EVIDENCE_REQUIRED")
		}
	}
	out.Available = len(out.BlockingCodes) == 0
	return out, tx.Commit(ctx)
}
