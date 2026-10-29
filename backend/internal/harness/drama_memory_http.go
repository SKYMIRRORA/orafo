package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type DramaMemoryPreviewRequest struct {
	TeamRecipeSelection *creativeteam.RuntimeSelection `json:"teamRecipeSelection,omitempty"`
	ID                  string                         `json:"id"`
	ProjectID           string                         `json:"projectId"`
	BranchID            string                         `json:"branchId"`
	TargetObjectID      string                         `json:"targetObjectId"`
	TaskType            string                         `json:"taskType"`
	Goal                string                         `json:"goal"`
}

type DramaMemoryPreview struct {
	ProjectID      string                `json:"projectId"`
	BranchID       string                `json:"branchId"`
	TargetObjectID string                `json:"targetObjectId"`
	TaskType       string                `json:"taskType"`
	QueryDigest    string                `json:"queryDigest"`
	Usable         bool                  `json:"usable"`
	Selection      *DramaMemorySelection `json:"selection,omitempty"`
	Retrieval      MemoryRetrievalV1     `json:"retrieval"`
	BlockingCodes  []string              `json:"blockingCodes"`
}

type DramaMemoryAttemptUsage struct {
	OperationID    string                `json:"operationId"`
	Step           int                   `json:"step"`
	AttemptStatus  string                `json:"attemptStatus"`
	UsageCertainty string                `json:"usageCertainty"`
	Pins           []DramaMemoryUsagePin `json:"pins"`
	MemoryIDs      []string              `json:"memoryIds"`
}

type DramaMemoryUsagePin struct {
	ID        string `json:"id"`
	Digest    string `json:"digest"`
	Inherited bool   `json:"inherited"`
}

type DramaMemoryUsage struct {
	PlanID               string                    `json:"planId"`
	TaskID               string                    `json:"taskId"`
	Generation           int                       `json:"generation"`
	RunID                string                    `json:"runId"`
	MemorySelections     []DramaMemorySelection    `json:"memorySelections"`
	MemoryInvalidated    bool                      `json:"memoryInvalidated"`
	MemoryPayloadDeleted bool                      `json:"memoryPayloadDeleted"`
	Usages               []DramaMemoryAttemptUsage `json:"usages"`
}

func (r *Repository) dramaMemoryCurrentTeam(ctx context.Context, scope Scope, target, taskType string, selection ...*creativeteam.RuntimeSelection) (*creativeteam.RuntimeBinding, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	policy, err := resolveDramaPreparePolicyTx(ctx, tx, scope, target, taskType, selection...)
	if err != nil {
		return nil, err
	}
	var selected *creativeteam.RuntimeSelection
	if len(selection) > 0 {
		selected = selection[0]
	}
	team, err := data.ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, policy.RoleID, taskType, selected)
	if err != nil {
		return nil, err
	}
	return &team, tx.Commit(ctx)
}

func (r *Repository) DramaMemoryPreview(ctx context.Context, scope Scope, in DramaMemoryPreviewRequest) (DramaMemoryPreview, error) {
	var out DramaMemoryPreview
	if !domain.ValidProjectRecipeID(in.ID) || in.ProjectID != scope.ProjectID || in.BranchID != scope.BranchID || strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 8000 {
		return out, memoryInvalid("项目记忆预览须保留原ID、明确范围和本次要求")
	}
	team, err := r.dramaMemoryCurrentTeam(ctx, scope, in.TargetObjectID, in.TaskType, in.TeamRecipeSelection)
	if err != nil {
		return out, err
	}
	entries, characters, err := dramaMemoryCaps(team)
	if err != nil {
		return out, err
	}
	q := MemoryRetrievalRequestV1{SchemaVersion: 1, ID: in.ID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, EntityIDs: []string{in.TargetObjectID}, StoryPoint: nil, Query: automaticMemoryGoalQuery(in.Goal), Predicates: []string{}, Kinds: []string{"preference", "lesson"}, MaxEntries: entries, MaxCharacters: characters, RunID: "", Step: 0}
	_, err = r.RetrieveMemories(ctx, scope, q)
	if err != nil {
		return out, err
	}
	return r.DramaMemoryPreviewRecord(ctx, scope, in.TargetObjectID, in.TaskType, in.ID, imageHash([]byte(q.Query)), in.TeamRecipeSelection)
}

// Retrievals are role-agnostic original batches. Recovery checks the original
// query digest; the task parameter checks current capability, never grants the
// batch a new role or changes the original query under the same identity.
func (r *Repository) DramaMemoryPreviewRecord(ctx context.Context, scope Scope, target, taskType, id, queryDigest string, selection ...*creativeteam.RuntimeSelection) (DramaMemoryPreview, error) {
	out := DramaMemoryPreview{ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: taskType, BlockingCodes: []string{}}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidSHA256(queryDigest) {
		return out, memoryInvalid("原预览恢复须有原检索ID与查询摘要")
	}
	team, err := r.dramaMemoryCurrentTeam(ctx, scope, target, taskType, selection...)
	if err != nil {
		return out, err
	}
	record, err := r.MemoryRetrieval(ctx, scope, id)
	if err != nil {
		return out, err
	}
	if record.Request == nil || imageHash([]byte(record.Request.Query)) != queryDigest || !reflectMemoryTarget(record, scope, target) {
		return out, memoryUnavailable("原预览查询或目标不同，未借用当前要求或其他批次")
	}
	out.Retrieval, out.QueryDigest = record, queryDigest
	entries, characters, err := dramaMemoryCaps(team)
	if err != nil {
		out.BlockingCodes = append(out.BlockingCodes, "MEMORY_POLICY_DISABLED")
		return out, nil
	}
	if err = validateDramaMemoryBatch(scope, target, "", nil, record, entries, characters, false); err != nil {
		out.BlockingCodes = append(out.BlockingCodes, "MEMORY_BATCH_UNSUPPORTED_OR_UNAVAILABLE")
		return out, nil
	}
	if _, err = r.ValidateMemoryRetrieval(ctx, scope, MemoryRetrievalPinV1{ID: record.ID, Digest: record.Digest}); err != nil {
		return DramaMemoryPreview{}, err
	}
	memorySelection := dramaMemorySelection(record, false)
	out.Selection, out.Usable = &memorySelection, true
	return out, nil
}

func reflectMemoryTarget(v MemoryRetrievalV1, scope Scope, target string) bool {
	return v.Scope.WorkspaceID == scope.WorkspaceID && v.Scope.ProjectID == scope.ProjectID && v.Scope.ActorID == scope.ActorID && v.Scope.BranchID == scope.BranchID && len(v.Scope.EntityIDs) == 1 && v.Scope.EntityIDs[0] == target
}

func (s *Service) dramaMemoryRoutes(r chi.Router) {
	r.Post("/memory-preview", s.dramaMemoryPreviewHTTP)
	r.Get("/memory-previews/{retrievalID}", s.dramaMemoryPreviewGetHTTP)
	r.Get("/plans/{planID}/tasks/{taskID}/generations/{generation}/memory-usage", s.dramaMemoryUsageHTTP)
}

func (s *Service) dramaMemoryPreviewHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in DramaMemoryPreviewRequest
	if err := decodeDramaHTTP(w, r, &in); err != nil {
		writeDramaError(w, err)
		return
	}
	if err := s.authorizeProfessionalHTTP(r, in.TaskType); err != nil {
		memoryHTTPError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, in.ProjectID, in.BranchID)
	if err != nil {
		writeDramaError(w, err)
		return
	}
	out, err := s.Repo.DramaMemoryPreview(r.Context(), scope, in)
	if err != nil {
		memoryHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) dramaMemoryPreviewGetHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q, parseErr := url.ParseQuery(r.URL.RawQuery)
	if parseErr != nil {
		memoryHTTPError(w, memoryInvalid("原预览查询编码无效"))
		return
	}
	allowed := map[string]bool{"projectId": true, "branchId": true, "targetObjectId": true, "taskType": true, "queryDigest": true, "teamRecipeSelection": true}
	if len(q) != 5 && !(len(q) == 6 && q.Get("teamRecipeSelection") != "") {
		memoryHTTPError(w, memoryInvalid("原记忆预览恢复须提供完整范围及原查询摘要"))
		return
	}
	for k, v := range q {
		if !allowed[k] || len(v) != 1 || v[0] == "" {
			memoryHTTPError(w, memoryInvalid("查询字段未知、重复或为空"))
			return
		}
	}
	if err := s.authorizeProfessionalHTTP(r, q.Get("taskType")); err != nil {
		memoryHTTPError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, q.Get("projectId"), q.Get("branchId"))
	if err != nil {
		writeDramaError(w, err)
		return
	}
	selected, parseErr := creativeteam.ParseRuntimeSelection(q.Get("teamRecipeSelection"))
	if parseErr != nil {
		memoryHTTPError(w, memoryInvalid(parseErr.Error()))
		return
	}
	out, err := s.Repo.DramaMemoryPreviewRecord(r.Context(), scope, q.Get("targetObjectId"), q.Get("taskType"), chi.URLParam(r, "retrievalID"), q.Get("queryDigest"), selected)
	if err != nil {
		memoryHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) dramaMemoryUsageHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, scope, err := s.dramaHTTPPlan(r)
	if err != nil {
		writeDramaError(w, err)
		return
	}
	q := r.URL.Query()
	if len(q) != 2 || len(q["projectId"]) != 1 || len(q["branchId"]) != 1 || q.Get("projectId") != scope.ProjectID || q.Get("branchId") != scope.BranchID {
		memoryHTTPError(w, memoryInvalid("使用回执须保留原工程分支"))
		return
	}
	generation, err := strconv.Atoi(chi.URLParam(r, "generation"))
	if err != nil || generation < 1 {
		memoryHTTPError(w, memoryInvalid("原代次无效"))
		return
	}
	out, err := s.Repo.DramaMemoryUsage(r.Context(), scope, p.ID, chi.URLParam(r, "taskID"), generation)
	if err != nil {
		memoryHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (r *Repository) DramaMemoryUsage(ctx context.Context, scope Scope, plan, task string, generation int) (DramaMemoryUsage, error) {
	out := DramaMemoryUsage{PlanID: plan, TaskID: task, Generation: generation, MemorySelections: []DramaMemorySelection{}, Usages: []DramaMemoryAttemptUsage{}}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	p, err := lockProduction(ctx, tx, plan)
	if err != nil {
		return out, err
	}
	if err = dramaPlanOwner(p, scope); err != nil {
		return out, err
	}
	if err = productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return out, err
	}
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT g.run_id,b.binding FROM production_task_runs g JOIN production_tasks t ON t.id=g.task_id JOIN drama_agent_task_bindings b ON b.task_id=g.task_id AND b.generation=g.generation WHERE g.task_id=$1 AND g.generation=$2 AND t.plan_id=$3`, task, generation, plan).Scan(&out.RunID, &raw); err != nil {
		return out, err
	}
	var b DramaTaskBinding
	if json.Unmarshal(raw, &b) != nil {
		return out, memoryUnavailable("原记忆使用绑定无法核对")
	}
	out.MemorySelections = append(out.MemorySelections, b.MemorySelections...)
	out.MemoryInvalidated, out.MemoryPayloadDeleted = b.MemoryInvalidated, b.MemoryPayloadDeleted
	rows, err := tx.Query(ctx, `SELECT operation_id,step,status,COALESCE(result->>'usageCertainty',error->>'certainty',''),render->'memoryRetrieval',render->'memoryHistoryRetrievals',render->'memoryIds' FROM runtime_attempts WHERE run_id=$1 ORDER BY step`, out.RunID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		v := DramaMemoryAttemptUsage{Pins: []DramaMemoryUsagePin{}, MemoryIDs: []string{}}
		var first, history, ids []byte
		if err = rows.Scan(&v.OperationID, &v.Step, &v.AttemptStatus, &v.UsageCertainty, &first, &history, &ids); err != nil {
			rows.Close()
			return out, err
		}
		if len(first) > 0 && string(first) != "null" {
			var pin MemoryRetrievalPinV1
			if json.Unmarshal(first, &pin) != nil {
				rows.Close()
				return out, memoryUnavailable("原步骤记忆身份无法核对")
			}
			v.Pins = append(v.Pins, dramaMemoryUsagePin(pin, b.MemorySelections))
		}
		if len(history) > 0 && string(history) != "null" {
			var pins []MemoryRetrievalPinV1
			if json.Unmarshal(history, &pins) != nil {
				rows.Close()
				return out, memoryUnavailable("原历史记忆身份无法核对")
			}
			for _, pin := range pins {
				v.Pins = append(v.Pins, dramaMemoryUsagePin(pin, b.MemorySelections))
			}
		}
		if len(ids) > 0 && string(ids) != "null" {
			if json.Unmarshal(ids, &v.MemoryIDs) != nil {
				rows.Close()
				return out, memoryUnavailable("原步骤记忆集合无法核对")
			}
		}
		out.Usages = append(out.Usages, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func dramaMemoryUsagePin(pin MemoryRetrievalPinV1, selections []DramaMemorySelection) DramaMemoryUsagePin {
	out := DramaMemoryUsagePin{ID: pin.ID, Digest: pin.Digest}
	for _, s := range selections {
		if s.Pin == pin {
			out.Inherited = s.Inherited
			break
		}
	}
	return out
}
